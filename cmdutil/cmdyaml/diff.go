// Copyright 2026 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

package cmdyaml

import (
	"bytes"
	"fmt"

	"gopkg.in/yaml.v3"
)

// Diff returns a formatted YAML mapping containing only the fields in updated
// that differ from base. Nested YAML mappings are diffed recursively;
// sequences, scalars, and mismatched types are included in full when unequal.
// Keys present in base but absent from updated, as when an omitempty field is
// cleared, are emitted as the zero value of their type in base, since a null
// does not reset a non-pointer field. Removing a map entry cannot be expressed
// and sets it to its zero value.
//
// base and updated may be Go structs/maps, []byte, or *yaml.Node. If there
// are no differences, Diff returns nil, nil.
func Diff(base, updated any) ([]byte, error) {
	bm, err := toYAMLMapping(base)
	if err != nil {
		return nil, fmt.Errorf("cmdyaml.Diff base: %w", err)
	}
	um, err := toYAMLMapping(updated)
	if err != nil {
		return nil, fmt.Errorf("cmdyaml.Diff updated: %w", err)
	}
	diff := diffNodes(bm, um)
	if diff == nil {
		return nil, nil
	}
	return yaml.Marshal(diff)
}

func emptyMappingNode() *yaml.Node {
	return &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
}

func toYAMLMapping(v any) (*yaml.Node, error) {
	if v == nil {
		return emptyMappingNode(), nil
	}
	var n *yaml.Node
	switch tv := v.(type) {
	case []byte:
		if len(bytes.TrimSpace(tv)) == 0 {
			return emptyMappingNode(), nil
		}
		var doc yaml.Node
		if err := yaml.Unmarshal(tv, &doc); err != nil {
			return nil, err
		}
		if doc.Kind == 0 {
			return emptyMappingNode(), nil
		}
		n = &doc
	case *yaml.Node:
		if tv == nil || tv.Kind == 0 {
			return emptyMappingNode(), nil
		}
		n = tv
	default:
		var encoded yaml.Node
		if err := encoded.Encode(v); err != nil {
			return nil, err
		}
		n = &encoded
	}
	if n.Kind == yaml.DocumentNode {
		if len(n.Content) == 0 {
			return emptyMappingNode(), nil
		}
		n = n.Content[0]
	}
	n = derefNode(n)
	if n.Kind != yaml.MappingNode {
		return nil, fmt.Errorf("%T does not marshal to a YAML mapping", v)
	}
	return n, nil
}

func derefNode(n *yaml.Node) *yaml.Node {
	for n != nil && n.Kind == yaml.AliasNode && n.Alias != nil {
		n = n.Alias
	}
	return n
}

type diffNodeKey struct {
	tag   string
	value string
}

func diffNodes(base, cur *yaml.Node) *yaml.Node {
	base = derefNode(base)
	cur = derefNode(cur)
	if base.Kind != yaml.MappingNode || cur.Kind != yaml.MappingNode {
		if equalNodes(base, cur) {
			return nil
		}
		return cur
	}
	out := emptyMappingNode()
	baseVals := mappingValues(base)
	seen := make(map[diffNodeKey]bool, len(cur.Content)/2)
	for i := 0; i+1 < len(cur.Content); i += 2 {
		key, val := cur.Content[i], cur.Content[i+1]
		nk := diffNodeKey{tag: key.ShortTag(), value: key.Value}
		seen[nk] = true
		b, ok := baseVals[nk]
		if !ok {
			out.Content = append(out.Content, key, val)
			continue
		}
		if d := diffNodes(b, val); d != nil {
			out.Content = append(out.Content, key, d)
		}
	}
	for i := 0; i+1 < len(base.Content); i += 2 {
		key := base.Content[i]
		nk := diffNodeKey{tag: key.ShortTag(), value: key.Value}
		if !seen[nk] {
			out.Content = append(out.Content, key, zeroNode(base.Content[i+1]))
		}
	}
	if len(out.Content) == 0 {
		return nil
	}
	return out
}

func mappingValues(n *yaml.Node) map[diffNodeKey]*yaml.Node {
	m := make(map[diffNodeKey]*yaml.Node, len(n.Content)/2)
	for i := 0; i+1 < len(n.Content); i += 2 {
		k := n.Content[i]
		m[diffNodeKey{tag: k.ShortTag(), value: k.Value}] = n.Content[i+1]
	}
	return m
}

func equalNodes(a, b *yaml.Node) bool {
	a = derefNode(a)
	b = derefNode(b)
	if a.Kind != b.Kind {
		return false
	}
	if a.Kind == yaml.ScalarNode {
		return a.ShortTag() == b.ShortTag() && a.Value == b.Value
	}
	if len(a.Content) != len(b.Content) {
		return false
	}
	for i := range a.Content {
		if !equalNodes(a.Content[i], b.Content[i]) {
			return false
		}
	}
	return true
}

// zeroNode returns the value that stands in for n when its field is no longer
// marshaled, ie. when it has been set to its zero value and is omitempty.
func zeroNode(n *yaml.Node) *yaml.Node {
	n = derefNode(n)
	scalar := func(tag, value string) *yaml.Node {
		return &yaml.Node{Kind: yaml.ScalarNode, Tag: tag, Value: value}
	}
	switch n.Kind {
	case yaml.MappingNode:
		out := emptyMappingNode()
		for i := 0; i+1 < len(n.Content); i += 2 {
			out.Content = append(out.Content, n.Content[i], zeroNode(n.Content[i+1]))
		}
		return out
	case yaml.SequenceNode:
		return &yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq"}
	case yaml.ScalarNode:
		switch n.ShortTag() {
		case "!!int":
			return scalar("!!int", "0")
		case "!!float":
			return scalar("!!float", "0")
		case "!!bool":
			return scalar("!!bool", "false")
		case "!!str":
			return scalar("!!str", "")
		case "!!timestamp":
			return scalar("!!timestamp", "0001-01-01T00:00:00Z")
		}
	}
	return scalar("!!null", "null")
}
