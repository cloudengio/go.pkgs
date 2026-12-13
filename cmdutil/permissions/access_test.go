// Copyright 2026 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

package permissions_test

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"cloudeng.io/cmdutil/permissions"
)

func newAccess(t *testing.T, spec string) *permissions.Access {
	t.Helper()
	cfg, err := permissions.ParseYAML([]byte(spec))
	if err != nil {
		t.Fatal(err)
	}
	pol, err := cfg.Compile(t.Context(), permissions.DefaultRegistry(), permissions.AccessFuncs(),
		permissions.UnsupportedFuncs(permissions.GroupAction, permissions.GroupSignal))
	if err != nil {
		t.Fatal(err)
	}
	dec, err := pol.CheckAction(t.Context(), []string{"app"}, nil)
	if err != nil || !dec.Allowed() {
		t.Fatalf("not allowed: %v %v", err, dec.Reason())
	}
	return permissions.NewAccess(dec.Allow(), dec.Deny())
}

func TestAccessFiles(t *testing.T) {
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	secret := filepath.Join(dir, "secret")
	link := filepath.Join(dir, "link")
	outside := t.TempDir()
	if err := os.WriteFile(filepath.Join(outside, "f"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, link); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(secret, filepath.Join(dir, "tosecret")); err != nil {
		t.Fatal(err)
	}
	a := newAccess(t, fmt.Sprintf(`
allow:
  - name: app
    match: '^app$'
    permissions:
      - "read_glob('%[1]v/**')"
      - "!read_glob('%[2]v')"
      - "write_glob('%[1]v/out/*')"
      - "net_connect('tcp://example.com:443', '127.0.0.1:*')"
      - "!net_connect('127.0.0.1:22')"
`, dir, secret))

	for _, tc := range []struct {
		op, path string
		ok       bool
	}{
		{permissions.KindFileRead, filepath.Join(dir, "a", "b"), true},
		{permissions.KindFileRead, secret, false},
		{permissions.KindFileRead, filepath.Join(dir, "tosecret"), false}, // link to a denied path.
		{permissions.KindFileRead, filepath.Join(dir, "a", "..", "secret"), false},
		{permissions.KindFileRead, filepath.Join(link, "f"), false}, // link to outside the grant.
		{permissions.KindFileRead, "/etc/hosts", false},
		{permissions.KindFileWrite, filepath.Join(dir, "out", "new"), true},
		{permissions.KindFileWrite, filepath.Join(dir, "other"), false},
		{permissions.KindFileExec, filepath.Join(dir, "a"), false},
	} {
		err := a.CheckFile(permissions.FileRequest{Op: tc.op, Path: tc.path})
		if (err == nil) != tc.ok {
			t.Errorf("%v %v: got %v, want allowed=%v", tc.op, tc.path, err, tc.ok)
		}
		if err != nil && (!errors.Is(err, permissions.ErrAccessDenied) || !errors.Is(err, fs.ErrPermission)) {
			t.Errorf("%v: %v does not wrap the denial errors", tc.path, err)
		}
	}

	for _, tc := range []struct {
		req permissions.NetRequest
		ok  bool
	}{
		{permissions.NetRequest{Network: "tcp", Host: "example.com", Port: 443}, true},
		{permissions.NetRequest{Network: "tcp", Host: "example.com", Port: 80}, false},
		{permissions.NetRequest{Network: "udp", Host: "example.com", Port: 443}, false},
		{permissions.NetRequest{Host: "127.0.0.1", Port: 8080}, true},
		{permissions.NetRequest{Host: "127.0.0.1", Port: 22}, false},
		{permissions.NetRequest{Host: "evil.org", Port: 443}, false},
	} {
		if err := a.CheckNet(tc.req); (err == nil) != tc.ok {
			t.Errorf("%+v: got %v, want allowed=%v", tc.req, err, tc.ok)
		}
	}
}

func TestAccessFuncsErrors(t *testing.T) {
	for _, spec := range []string{
		"read_regex()",
		"read_regex('(')",
		"net_connect('nonsense')",
		"net_connect()",
	} {
		cfg, err := permissions.ParseYAML([]byte("allow:\n  - name: a\n    match: 'x'\n    permissions:\n      - \"" + spec + "\"\n"))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := cfg.Compile(t.Context(), permissions.DefaultRegistry(), permissions.AccessFuncs(),
			permissions.UnsupportedFuncs(permissions.GroupAction, permissions.GroupSignal)); err == nil {
			t.Errorf("%q: expected an error", spec)
		}
	}
}

func TestAccessNothingGranted(t *testing.T) {
	a := permissions.NewAccess(nil, nil)
	if err := a.CheckFile(permissions.FileRequest{Op: permissions.KindFileRead, Path: "/etc/hosts"}); !errors.Is(err, permissions.ErrAccessDenied) {
		t.Errorf("got %v", err)
	}
	if err := a.CheckNet(permissions.NetRequest{Host: "a", Port: 1}); !errors.Is(err, permissions.ErrAccessDenied) {
		t.Errorf("got %v", err)
	}
}

func TestAccessCheckPath(t *testing.T) {
	a := newAccess(t, `
allow:
  - name: app
    match: '^app$'
    permissions:
      - "read_glob('/var/**')"
      - "!read_glob('/var/secret')"
`)
	for p, ok := range map[string]bool{
		"/var/a": true, "var/a": true, "/var/x/../a": true, "/var/secret": false, "var/x/../secret": false, "/etc/a": false,
	} {
		err := a.CheckPath(permissions.FileRequest{Op: permissions.KindFileRead, Path: p})
		if (err == nil) != ok {
			t.Errorf("%v: got %v, want allowed=%v", p, err, ok)
		}
	}
}
