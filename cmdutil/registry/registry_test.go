// Copyright 2025 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

package registry_test

import (
	"context"
	"slices"
	"testing"

	"cloudeng.io/cmdutil/registry"
)

type Option func(o *int)

func TestGetOpts(t *testing.T) {
	opts := registry.ConvertAnyArgs[int](1, "a", 2, "b", 3.0)
	if got, want := len(opts), 2; got != want {
		t.Errorf("got %v, want %v", got, want)
	}
	if got, want := opts[0], 1; got != want {
		t.Errorf("got %v, want %v", got, want)
	}
	if got, want := opts[1], 2; got != want {
		t.Errorf("got %v, want %v", got, want)
	}

	strs := registry.ConvertAnyArgs[string](1, "a", 2, "b", 3.0)
	if got, want := len(strs), 2; got != want {
		t.Errorf("got %v, want %v", got, want)
	}
	if got, want := strs[0], "a"; got != want {
		t.Errorf("got %v, want %v", got, want)
	}
	if got, want := strs[1], "b"; got != want {
		t.Errorf("got %v, want %v", got, want)
	}

	ofn := func(o *int) { *o = 2 }
	options := registry.ConvertAnyArgs[Option](1, "a", 2, Option(ofn), 3.0)
	if got, want := len(options), 1; got != want {
		t.Errorf("got %v, want %v", got, want)
	}
	if got := options[0]; got == nil {
		t.Errorf("got %v, want %v", got, nil)
	}
	var a, b int
	options[0](&a)
	options[0](&b)
	if got, want := a, b; got != want {
		t.Errorf("got %v, want %v", got, want)
	}

	none := registry.ConvertAnyArgs[bool](1, "a", 2, "b", 3.0)
	if got, want := len(none), 0; got != want {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestKeys(t *testing.T) {
	r := &registry.T[any]{}
	if len(r.Keys()) != 0 {
		t.Errorf("expected empty slice for new registry, got %v", r.Keys())
	}
	r.Register("c", nil)
	r.Register("a", nil)
	r.Register("b", nil)

	keys := r.Keys()
	expected := []string{"a", "b", "c"}
	// The 'slices' package may need to be imported in the test file.
	if !slices.Equal(keys, expected) {
		t.Errorf("got %v, want %v", keys, expected)
	}
}

func TestRegisterDuplicateOverrides(t *testing.T) {
	r := &registry.T[string]{}
	first := func(context.Context, ...any) (string, error) { return "first", nil }
	second := func(context.Context, ...any) (string, error) { return "second", nil }
	r.Register("dup", first)
	r.Register("dup", second)

	fn := r.Get("dup")
	if fn == nil {
		t.Fatal("expected factory to remain registered")
	}
	got, err := fn(t.Context())
	if err != nil || got != "second" {
		t.Fatalf("got %q, %v; want %q, nil", got, err, "second")
	}
	if keys := r.Keys(); !slices.Equal(keys, []string{"dup"}) {
		t.Fatalf("Keys() = %v, want [dup]", keys)
	}
}

func TestRegisterOverrideOnClone(t *testing.T) {
	r := &registry.T[string]{}
	r.Register("a", func(context.Context, ...any) (string, error) { return "orig", nil })
	clone := r.Clone()
	clone.Register("a", func(context.Context, ...any) (string, error) { return "clone", nil })
	for reg, want := range map[*registry.T[string]]string{r: "orig", clone: "clone"} {
		if got, err := reg.Get("a")(t.Context()); err != nil || got != want {
			t.Errorf("got %q, %v; want %q", got, err, want)
		}
	}
}

func TestGetCloneAndScheme(t *testing.T) {
	r := &registry.T[int]{}
	if r.Get("missing") != nil {
		t.Error("expected nil for unregistered key")
	}
	r.Register("a", func(context.Context, ...any) (int, error) { return 1, nil })

	clone := r.Clone()
	clone.Register("b", func(context.Context, ...any) (int, error) { return 2, nil })
	if r.Get("b") != nil {
		t.Error("registering on clone mutated original")
	}
	if v, err := clone.Get("a")(t.Context()); err != nil || v != 1 {
		t.Errorf("clone.Get(a) = %v, %v", v, err)
	}

	for _, tc := range []struct {
		path, want string
	}{
		{"s3://bucket/key", "s3"},
		{"S3://bucket/key", "s3"},
		{"/local/path", "file"},
		{"relative/path", "file"},
		{`c:\win\path`, "c"},
	} {
		if got := registry.Scheme(tc.path); got != tc.want {
			t.Errorf("Scheme(%q) = %q, want %q", tc.path, got, tc.want)
		}
	}
}
