// Copyright 2026 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

package cmdjson_test

import (
	"encoding/json"
	"reflect"
	"testing"

	"cloudeng.io/cmdutil/cmdjson"
)

type diffSub struct {
	Host string `json:"host"`
	Port int    `json:"port"`
}

type diffConfig struct {
	Name    string   `json:"name"`
	Tags    []string `json:"tags"`
	Sub     diffSub  `json:"sub"`
	Enabled bool     `json:"enabled"`
}

func TestDiff(t *testing.T) {
	base := diffConfig{
		Name: "app",
		Tags: []string{"a", "b"},
		Sub:  diffSub{Host: "localhost", Port: 8080},
	}

	// Identical structs produce nil.
	out, err := cmdjson.Diff(base, base)
	if err != nil {
		t.Fatalf("Diff identical: %v", err)
	}
	if out != nil {
		t.Fatalf("expected nil for identical structs, got %s", out)
	}

	// Modified nested field and slice.
	updated := base
	updated.Sub.Port = 9090
	updated.Tags = []string{"a", "c"}
	out, err = cmdjson.Diff(base, updated)
	if err != nil {
		t.Fatalf("Diff modified: %v", err)
	}

	var got map[string]any
	if err := json.Unmarshal(out, &got); err != nil {
		t.Fatalf("Unmarshal diff: %v", err)
	}
	want := map[string]any{
		"tags": []any{"a", "c"},
		"sub":  map[string]any{"port": float64(9090)},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %#v, want %#v", got, want)
	}

	// Applying the sparse diff onto a copy of base reproduces updated, while
	// preserving any unrelated changes made to base later.
	newBase := base
	newBase.Name = "renamed-in-yaml"
	newBase.Sub.Host = "prod.example.com"
	if err := json.Unmarshal(out, &newBase); err != nil {
		t.Fatalf("apply diff: %v", err)
	}
	if newBase.Name != "renamed-in-yaml" || newBase.Sub.Host != "prod.example.com" {
		t.Errorf("sparse diff clobbered unrelated fields: %+v", newBase)
	}
	if newBase.Sub.Port != 9090 || !reflect.DeepEqual(newBase.Tags, []string{"a", "c"}) {
		t.Errorf("sparse diff did not apply overrides: %+v", newBase)
	}
}

func TestDiffRawBytesAndRemovedKeys(t *testing.T) {
	base := []byte(`{"a":1,"b":2,"nested":{"x":10,"y":20}}`)
	updated := []byte(`{"a":1,"nested":{"x":10,"y":30}}`)

	out, err := cmdjson.Diff(base, updated)
	if err != nil {
		t.Fatalf("Diff: %v", err)
	}
	var got map[string]any
	if err := json.Unmarshal(out, &got); err != nil {
		t.Fatalf("Unmarshal: %v", err)
	}
	want := map[string]any{
		"b":      float64(0),
		"nested": map[string]any{"y": float64(30)},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %#v, want %#v", got, want)
	}
}
