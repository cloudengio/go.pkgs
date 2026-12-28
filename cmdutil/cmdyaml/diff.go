// Copyright 2026 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

package cmdyaml

import (
	"bytes"
	"fmt"
	"reflect"
	"strings"

	"gopkg.in/yaml.v3"
)

// Diff returns a formatted YAML mapping containing only the fields in updated
// that differ from base. Nested YAML mappings are diffed recursively;
// sequences, scalars, and mismatched types are included in full when unequal.
// Comments in the inputs are not carried over.
//
// Keys present in base but absent from updated, as when an omitempty field is
// cleared, are emitted as the zero value of the field's Go type if base is a Go
// value, since a null does not reset a non-pointer field and an empty string
// is not a valid zero for types such as time.Duration. A cleared pointer is
// emitted as null, as is a cleared map, since loading a null (but not an empty
// mapping, which is merged) resets a map. If base is []byte or a *yaml.Node
// there is no Go type to consult, and the zero value is inferred from the YAML:
// an empty string for a string, so that clearing a field of a type that does
// not accept one is not supported, and a cleared map is emitted as an empty
// mapping that does not clear it. Loading a diff cannot clear a struct whose
// zero value is null, such as Regexp, nor remove a single map entry, which is
// set to its zero value.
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
	diff := diffNodes(bm, um, baseType(base))
	if diff == nil {
		return nil, nil
	}
	return yaml.Marshal(diff)
}

// baseType returns the Go type of base, or nil if base is not a Go value.
func baseType(base any) reflect.Type {
	switch base.(type) {
	case nil, []byte, *yaml.Node:
		return nil
	}
	return reflect.TypeOf(base)
}

// memberType returns the type of the member of t named name, for a struct by
// its yaml tag and for a map its element type, or nil if there is none.
func memberType(t reflect.Type, name string) reflect.Type {
	for t != nil && t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	if t == nil {
		return nil
	}
	switch t.Kind() {
	case reflect.Map:
		return t.Elem()
	case reflect.Struct:
		for i := range t.NumField() {
			f := t.Field(i)
			if !f.IsExported() {
				continue
			}
			tag, opts, _ := strings.Cut(f.Tag.Get("yaml"), ",")
			if tag == "-" {
				continue
			}
			if strings.Contains(","+opts+",", ",inline,") {
				if mt := memberType(f.Type, name); mt != nil {
					return mt
				}
				continue
			}
			if tag == "" {
				tag = strings.ToLower(f.Name)
			}
			if tag == name {
				return f.Type
			}
		}
	}
	return nil
}

func isMap(t reflect.Type) bool {
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	return t.Kind() == reflect.Map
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

func diffNodes(base, cur *yaml.Node, typ reflect.Type) *yaml.Node {
	base = derefNode(base)
	cur = derefNode(cur)
	if base.Kind != yaml.MappingNode || cur.Kind != yaml.MappingNode {
		if equalNodes(base, cur) {
			return nil
		}
		return stripComments(cur)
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
			out.Content = append(out.Content, stripComments(key), stripComments(val))
			continue
		}
		if d := diffNodes(b, val, memberType(typ, key.Value)); d != nil {
			out.Content = append(out.Content, stripComments(key), d)
		}
	}
	for i := 0; i+1 < len(base.Content); i += 2 {
		key := base.Content[i]
		nk := diffNodeKey{tag: key.ShortTag(), value: key.Value}
		if !seen[nk] {
			out.Content = append(out.Content, stripComments(key), zeroValue(base.Content[i+1], memberType(typ, key.Value)))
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
	if a.Kind == yaml.MappingNode {
		bv := mappingValues(b)
		for i := 0; i+1 < len(a.Content); i += 2 {
			k := a.Content[i]
			v, ok := bv[diffNodeKey{tag: k.ShortTag(), value: k.Value}]
			if !ok || !equalNodes(a.Content[i+1], v) {
				return false
			}
		}
		return true
	}
	for i := range a.Content {
		if !equalNodes(a.Content[i], b.Content[i]) {
			return false
		}
	}
	return true
}

// stripComments returns a copy of n without comments.
func stripComments(n *yaml.Node) *yaml.Node {
	c := *n
	c.HeadComment, c.LineComment, c.FootComment = "", "", ""
	c.Content = make([]*yaml.Node, len(n.Content))
	for i, ch := range n.Content {
		c.Content[i] = stripComments(ch)
	}
	if len(n.Content) == 0 {
		c.Content = nil
	}
	return &c
}

// zeroValue returns the value that stands in for n when its field is no
// longer marshaled: the encoding of the zero value of typ if it is known,
// otherwise a zero inferred from n.
func zeroValue(n *yaml.Node, typ reflect.Type) *yaml.Node {
	if typ != nil {
		if isMap(typ) {
			return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!null", Value: "null"}
		}
		var z yaml.Node
		if err := z.Encode(reflect.Zero(typ).Interface()); err == nil {
			return &z
		}
	}
	return zeroNode(n)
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
