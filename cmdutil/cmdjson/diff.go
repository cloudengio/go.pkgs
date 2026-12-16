// Copyright 2026 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

package cmdjson

import (
	"bytes"
	"encoding/json"
	"fmt"
	"reflect"
)

// Diff returns a formatted JSON object containing only the fields in updated
// that differ from base. Nested JSON objects are diffed recursively; slices,
// scalars, and mismatched types are included in full when unequal. Keys
// present in base but absent from updated, as when an omitempty field is
// cleared, are emitted as the zero value of their type in base, since a null
// does not reset a non-pointer field. Removing a map entry cannot be expressed
// and sets it to its zero value.
//
// base and updated may be Go structs/maps, []byte, or json.RawMessage. If
// there are no differences, Diff returns nil, nil.
func Diff(base, updated any) ([]byte, error) {
	bm, err := toJSONMap(base)
	if err != nil {
		return nil, fmt.Errorf("cmdjson.Diff base: %w", err)
	}
	um, err := toJSONMap(updated)
	if err != nil {
		return nil, fmt.Errorf("cmdjson.Diff updated: %w", err)
	}
	diff := diffMaps(bm, um)
	if len(diff) == 0 {
		return nil, nil
	}
	return json.MarshalIndent(diff, "", "  ")
}

func toJSONMap(v any) (map[string]any, error) {
	if v == nil {
		return map[string]any{}, nil
	}
	var raw []byte
	switch tv := v.(type) {
	case []byte:
		raw = tv
	case json.RawMessage:
		raw = tv
	default:
		var err error
		raw, err = json.Marshal(v)
		if err != nil {
			return nil, err
		}
	}
	if len(bytes.TrimSpace(raw)) == 0 {
		return map[string]any{}, nil
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var m map[string]any
	if err := dec.Decode(&m); err != nil {
		return nil, err
	}
	if m == nil {
		return map[string]any{}, nil
	}
	return m, nil
}

func diffMaps(base, updated map[string]any) map[string]any {
	out := make(map[string]any)
	for k, uv := range updated {
		bv, exists := base[k]
		if !exists {
			out[k] = uv
			continue
		}
		bm, bok := bv.(map[string]any)
		um, uok := uv.(map[string]any)
		if bok && uok {
			if sub := diffMaps(bm, um); len(sub) > 0 {
				out[k] = sub
			}
			continue
		}
		if !jsonValuesEqual(bv, uv) {
			out[k] = uv
		}
	}
	for k := range base {
		if _, exists := updated[k]; !exists {
			out[k] = zeroLike(base[k])
		}
	}
	return out
}

// zeroLike returns the zero value of the JSON type of v.
func zeroLike(v any) any {
	switch v.(type) {
	case string:
		return ""
	case bool:
		return false
	case json.Number:
		return json.Number("0")
	case []any:
		return []any{}
	case map[string]any:
		return map[string]any{}
	}
	return nil
}

func jsonValuesEqual(a, b any) bool {
	if na, ok := a.(json.Number); ok {
		nb, ok := b.(json.Number)
		return ok && na.String() == nb.String()
	}
	sa, aok := a.([]any)
	sb, bok := b.([]any)
	if aok && bok {
		if len(sa) != len(sb) {
			return false
		}
		for i := range sa {
			if !jsonValuesEqual(sa[i], sb[i]) {
				return false
			}
		}
		return true
	}
	ma, aok := a.(map[string]any)
	mb, bok := b.(map[string]any)
	if aok && bok {
		if len(ma) != len(mb) {
			return false
		}
		for k, va := range ma {
			vb, exists := mb[k]
			if !exists || !jsonValuesEqual(va, vb) {
				return false
			}
		}
		return true
	}
	return reflect.DeepEqual(a, b)
}
