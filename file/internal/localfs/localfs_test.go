// Copyright 2026 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

package localfs_test

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	ilocalfs "cloudeng.io/file/internal/localfs"
)

func TestReplaceFile(t *testing.T) {
	dir := t.TempDir()
	name := filepath.Join(dir, "a", "b", "f")
	for _, data := range []string{"one", "two"} {
		if err := ilocalfs.ReplaceFile(name, []byte(data), 0600, 0700); err != nil {
			t.Fatal(err)
		}
		got, err := ilocalfs.ReadFile(t.Context(), name, false)
		if err != nil || string(got) != data {
			t.Fatalf("ReadFile: %q, %v, want %q", got, err, data)
		}
	}
	if runtime.GOOS != "windows" {
		if fi, err := os.Stat(name); err != nil || fi.Mode().Perm() != 0600 {
			t.Errorf("mode: %v, %v", fi.Mode().Perm(), err)
		}
	}
	entries, err := os.ReadDir(filepath.Dir(name))
	if err != nil || len(entries) != 1 {
		t.Errorf("temporary files left behind: %v, %v", entries, err)
	}
	// A failed rename leaves no temporary file behind.
	if err := os.Mkdir(filepath.Join(dir, "d"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "d", "x"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	if err := ilocalfs.ReplaceFile(filepath.Join(dir, "d"), []byte("x"), 0600, 0700); err == nil {
		t.Error("replacing a non-empty directory succeeded")
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 2 {
		t.Errorf("unexpected entries: %v", entries)
	}
}

func TestLock(t *testing.T) {
	name := filepath.Join(t.TempDir(), "lock")
	unlock, err := ilocalfs.Lock(t.Context(), name)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Millisecond)
	defer cancel()
	if _, err := ilocalfs.Lock(ctx, name); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("Lock of held lock: %v", err)
	}
	if err := unlock(); err != nil {
		t.Fatal(err)
	}
	unlock, err = ilocalfs.Lock(t.Context(), name)
	if err != nil {
		t.Fatalf("Lock after unlock: %v", err)
	}
	_ = unlock()
}

func TestLockedReadWriteRemove(t *testing.T) {
	ctx := t.Context()
	dir := t.TempDir()
	name := filepath.Join(dir, "f")
	for _, locking := range []bool{false, true} {
		if err := ilocalfs.WriteFile(ctx, name, []byte("data"), 0600, locking); err != nil {
			t.Fatal(err)
		}
		if got, err := ilocalfs.ReadFile(ctx, name, locking); err != nil || string(got) != "data" {
			t.Fatalf("locking %v: ReadFile: %q, %v", locking, got, err)
		}
		if err := ilocalfs.Remove(ctx, name, locking); err != nil {
			t.Fatal(err)
		}
		if _, err := ilocalfs.ReadFile(ctx, name, locking); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("locking %v: ReadFile after Remove: %v", locking, err)
		}
		sub := filepath.Join(dir, "sub")
		if err := ilocalfs.WriteFile(ctx, filepath.Join(sub, "x"), nil, 0600, false); err == nil {
			t.Error("WriteFile without a directory succeeded")
		}
		if err := os.MkdirAll(filepath.Join(sub, "y"), 0700); err != nil {
			t.Fatal(err)
		}
		if err := ilocalfs.WriteFile(ctx, filepath.Join(sub, "y", "z"), nil, 0600, locking); err != nil {
			t.Fatal(err)
		}
		if err := ilocalfs.RemoveAll(ctx, sub, locking); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(sub); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("locking %v: RemoveAll left %v", locking, err)
		}
	}
}

func TestRemoveAllLocking(t *testing.T) {
	ctx := t.Context()
	root := filepath.Join(t.TempDir(), "root")
	for _, f := range []string{"a", "d1/b", "d1/d2/c", "d3/e"} {
		name := filepath.Join(root, filepath.FromSlash(f))
		if err := os.MkdirAll(filepath.Dir(name), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(name, []byte(f), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(filepath.Join(root, "d1"), filepath.Join(root, "d3", "link")); err != nil && runtime.GOOS != "windows" {
		t.Fatal(err)
	}

	// A locked file makes RemoveAll wait and leaves the file in place.
	locked := filepath.Join(root, "d1", "d2", "c")
	unlock, err := ilocalfs.Lock(ctx, locked)
	if err != nil {
		t.Fatal(err)
	}
	tctx, cancel := context.WithTimeout(ctx, 20*time.Millisecond)
	defer cancel()
	if err := ilocalfs.RemoveAll(tctx, root, true); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("RemoveAll with a locked file: %v", err)
	}
	if _, err := os.Stat(locked); err != nil {
		t.Errorf("locked file removed: %v", err)
	}
	if err := unlock(); err != nil {
		t.Fatal(err)
	}

	if err := ilocalfs.RemoveAll(ctx, root, true); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(root); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("root remains: %v", err)
	}
	// The target of the symlink was removed via its own path, not followed.
	if err := ilocalfs.RemoveAll(ctx, root, true); err != nil {
		t.Errorf("RemoveAll of a missing path: %v", err)
	}
}
