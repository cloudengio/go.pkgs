// Copyright 2026 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

package permissions_test

import (
	"slices"
	"testing"

	"cloudeng.io/cmdutil/permissions"
)

func kindsOf(perms []permissions.Permission) []string {
	kinds := make([]string, len(perms))
	for i, p := range perms {
		kinds[i] = p.Kind()
	}
	slices.Sort(kinds)
	return kinds
}

func TestReadWrite(t *testing.T) {
	cfg, err := permissions.ParseYAML([]byte(`
allow:
  - match: '^tool$'
    permissions:
      - read_write_glob('/work/**', '/tmp/*.log')
      - read_write_regex('/cache/.*')
      - read_write('/other/**')
      - '!read_write("/other/secret")'
      - '!read_write_glob("/work/secret")'
      - '~read_write_regex("/work/keys/.*")'
`))
	if err != nil {
		t.Fatal(err)
	}
	pol, err := compile(t.Context(), cfg, permissions.AccessFuncs())
	if err != nil {
		t.Fatal(err)
	}
	dec, err := pol.CheckAction(t.Context(), []string{"tool"}, nil)
	if err != nil || !dec.Allowed() {
		t.Fatalf("got %v, %v", dec, err)
	}
	want := slices.Repeat([]string{permissions.KindFileRead}, 3)
	want = append(want, slices.Repeat([]string{permissions.KindFileWrite}, 3)...)
	if got := kindsOf(dec.Allow()); !slices.Equal(got, want) {
		t.Errorf("allow: got %v, want %v", got, want)
	}
	if got := kindsOf(dec.Deny()); !slices.Equal(got, want) {
		t.Errorf("deny: got %v, want %v", got, want)
	}
}

func TestGlobShorthands(t *testing.T) {
	cfg, err := permissions.ParseYAML([]byte(`
allow:
  - match: '^tool$'
    permissions:
      - read('/a/**')
      - write('/b/**')
      - exec('/bin/*')
      - '!read("/a/secret")'
`))
	if err != nil {
		t.Fatal(err)
	}
	pol, err := compile(t.Context(), cfg, permissions.AccessFuncs())
	if err != nil {
		t.Fatal(err)
	}
	dec, err := pol.CheckAction(t.Context(), []string{"tool"}, nil)
	if err != nil || !dec.Allowed() {
		t.Fatalf("got %v, %v", dec, err)
	}
	if got, want := kindsOf(dec.Allow()), []string{permissions.KindFileExec, permissions.KindFileRead, permissions.KindFileWrite}; !slices.Equal(got, want) {
		t.Errorf("allow: got %v, want %v", got, want)
	}
	if got, want := kindsOf(dec.Deny()), []string{permissions.KindFileRead}; !slices.Equal(got, want) {
		t.Errorf("deny: got %v, want %v", got, want)
	}
	for _, name := range []string{"read", "write", "exec", "read_write"} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("%v: expected a panic", name)
				}
			}()
			permissions.Register(&permissions.Registry{}, name, newTestActionPerm)
		}()
	}
}

func TestReadWriteErrors(t *testing.T) {
	for _, expr := range []string{
		"read_write_glob()",
		"read_write_glob('relative/**')",
		"read_write_regex()",
		"read_write_regex('(')",
	} {
		cfg := &permissions.Config{Allow: []permissions.ActionSpec{{
			Match: permissions.ActionMatch{Command: "^tool$"}, Permissions: []string{expr},
		}}}
		if _, err := compile(t.Context(), cfg, permissions.AccessFuncs()); err == nil {
			t.Errorf("%v: expected an error", expr)
		}
	}
	// They cannot be overridden.
	defer func() {
		if recover() == nil {
			t.Error("expected a panic")
		}
	}()
	permissions.Register(&permissions.Registry{}, permissions.FuncReadWriteGlob, newTestActionPerm)
}

func TestReadWriteConfigMethods(t *testing.T) {
	cfg := &permissions.Config{Allow: []permissions.ActionSpec{{Match: permissions.ActionMatch{Command: "^tool$"}}}}
	cfg.AllowReadWriteGlob("/cwd", "sub/**", "/abs/**")
	cfg.DenyReadWriteGlob("/cwd", "sub/secret")
	cfg.AllowReadWriteRegex("/cwd", "x/.*")
	cfg.DenyReadWriteRegex("", "/y/.*")
	want := []string{
		"read_glob('/cwd/sub/**', '/abs/**')", "write_glob('/cwd/sub/**', '/abs/**')",
		"!read_glob('/cwd/sub/secret')", "!write_glob('/cwd/sub/secret')",
		"read_regex('/cwd/(?:x/.*)')", "write_regex('/cwd/(?:x/.*)')",
		"!read_regex('/y/.*')", "!write_regex('/y/.*')",
	}
	if got := cfg.Allow[0].Permissions; !slices.Equal(got, want) {
		t.Errorf("got\n%q\nwant\n%q", got, want)
	}
	if _, err := compile(t.Context(), cfg, permissions.AccessFuncs()); err != nil {
		t.Error(err)
	}
}
