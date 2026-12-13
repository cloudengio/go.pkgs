// Copyright 2026 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

package permfs_test

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"cloudeng.io/cmdutil/permissions"
	"cloudeng.io/file"
	"cloudeng.io/file/localfs"
	"cloudeng.io/file/permfs"
)

func access(t *testing.T, dir string) *permissions.Access {
	t.Helper()
	spec := fmt.Sprintf(`
allow:
  - name: app
    match: '^app$'
    permissions:
      - "read_glob('%[1]v/**')"
      - "!read_glob('%[1]v/secret')"
      - "write_glob('%[1]v/out/*')"
`, dir)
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
	if err != nil {
		t.Fatal(err)
	}
	return permissions.NewAccess(dec.Allow(), dec.Deny())
}

func setup(t *testing.T) string {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "out"), 0700); err != nil {
		t.Fatal(err)
	}
	for _, n := range []string{"ok", "secret"} {
		if err := os.WriteFile(filepath.Join(dir, n), []byte(n), 0600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func denied(t *testing.T, what string, err error) {
	t.Helper()
	if !errors.Is(err, permissions.ErrAccessDenied) || !errors.Is(err, fs.ErrPermission) {
		t.Errorf("%v: got %v, want a denial", what, err)
	}
}

func TestFS(t *testing.T) {
	dir := setup(t)
	f := permfs.NewFS(localfs.New(), access(t, dir))
	ctx := t.Context()

	if fh, err := f.Open(filepath.Join(dir, "ok")); err != nil {
		t.Error(err)
	} else {
		fh.Close()
	}
	if _, err := f.OpenCtx(ctx, filepath.Join(dir, "ok")); err != nil {
		t.Error(err)
	}
	if _, err := f.Stat(ctx, filepath.Join(dir, "ok")); err != nil {
		t.Error(err)
	}
	if _, err := f.Lstat(ctx, filepath.Join(dir, "ok")); err != nil {
		t.Error(err)
	}

	secret := filepath.Join(dir, "secret")
	_, err := f.Open(secret)
	denied(t, "Open", err)
	_, err = f.OpenCtx(ctx, secret)
	denied(t, "OpenCtx", err)
	_, err = f.Stat(ctx, secret)
	denied(t, "Stat", err)
	_, err = f.Lstat(ctx, secret)
	denied(t, "Lstat", err)
	_, err = f.Readlink(ctx, secret)
	denied(t, "Readlink", err)
	_, err = f.XAttr(ctx, secret, file.Info{})
	denied(t, "XAttr", err)
	if !f.IsPermissionError(err) {
		t.Error("IsPermissionError is false for a denial")
	}
	_, err = f.Open("/etc/hosts")
	denied(t, "outside", err)
	if _, err := fs.ReadFile(f, secret); err == nil {
		t.Error("fs.ReadFile bypassed the rules")
	}
}

func TestReadWriteFileFS(t *testing.T) {
	dir := setup(t)
	rw := permfs.NewReadWriteFileFS(localfs.New(), access(t, dir))
	ctx := t.Context()

	if b, err := rw.ReadFile(filepath.Join(dir, "ok")); err != nil || string(b) != "ok" {
		t.Errorf("got %q, %v", b, err)
	}
	_, err := rw.ReadFileCtx(ctx, filepath.Join(dir, "secret"))
	denied(t, "ReadFileCtx", err)

	out := filepath.Join(dir, "out", "new")
	if err := rw.WriteFile(out, []byte("x"), 0600); err != nil {
		t.Error(err)
	}
	if err := rw.WriteFileCtx(ctx, filepath.Join(dir, "out", "new2"), []byte("x"), 0600); err != nil {
		t.Error(err)
	}
	denied(t, "WriteFile", rw.WriteFile(filepath.Join(dir, "ok"), []byte("x"), 0600))
	denied(t, "WriteFileCtx", rw.WriteFileCtx(ctx, filepath.Join(dir, "other"), nil, 0600))
	if b, _ := os.ReadFile(filepath.Join(dir, "ok")); string(b) != "ok" {
		t.Errorf("a denied write modified the file: %q", b)
	}
}

// fakeFS is a ReadFileFS whose names are not local paths.
type fakeFS struct{}

func (fakeFS) ReadFile(name string) ([]byte, error) { return []byte(name), nil }
func (fakeFS) ReadFileCtx(_ context.Context, name string) ([]byte, error) {
	return []byte(name), nil
}

func TestNonLocalPaths(t *testing.T) {
	// /var is a link on macOS; a non-local name must not be resolved through it.
	cfg, err := permissions.ParseYAML([]byte("allow:\n  - name: app\n    match: '^app$'\n    permissions:\n      - \"read_glob('/var/**')\"\n"))
	if err != nil {
		t.Fatal(err)
	}
	pol, err := cfg.Compile(t.Context(), permissions.DefaultRegistry(), permissions.AccessFuncs(),
		permissions.UnsupportedFuncs(permissions.GroupAction, permissions.GroupSignal))
	if err != nil {
		t.Fatal(err)
	}
	dec, err := pol.CheckAction(t.Context(), []string{"app"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	r := permfs.NewReadFileFS(fakeFS{}, permissions.NewAccess(dec.Allow(), dec.Deny()), permfs.WithLocal(false))
	if _, err := r.ReadFile("/var/foo"); err != nil {
		t.Errorf("got %v", err)
	}
	_, err = r.ReadFile("/etc/foo")
	denied(t, "outside", err)
}
