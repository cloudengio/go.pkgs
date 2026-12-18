// Copyright 2026 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

package keys_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"sync"
	"testing"

	"cloudeng.io/cmdutil/keys"
	"cloudeng.io/file/objstore"
	"cloudeng.io/file/objstore/objstoretest"
)

var _ objstore.ObjectFS = (*keys.ObjectFS)(nil)

// itemFS is a concurrency-safe, in-memory file.ReadWriteFileFS.
type itemFS struct {
	mu    sync.Mutex
	data  map[string][]byte
	reads int
}

func newItemFS() *itemFS { return &itemFS{data: map[string][]byte{}} }

func (m *itemFS) ReadFile(name string) ([]byte, error) {
	return m.ReadFileCtx(context.Background(), name)
}

func (m *itemFS) ReadFileCtx(_ context.Context, name string) ([]byte, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.reads++
	d, ok := m.data[name]
	if !ok {
		return nil, fmt.Errorf("%q: %w", name, fs.ErrNotExist)
	}
	return bytes.Clone(d), nil
}

func (m *itemFS) WriteFile(name string, data []byte, perm fs.FileMode) error {
	return m.WriteFileCtx(context.Background(), name, data, perm)
}

func (m *itemFS) WriteFileCtx(_ context.Context, name string, data []byte, _ fs.FileMode) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.data[name] = bytes.Clone(data)
	return nil
}

// A Store over an ObjectFS meets the objstore.Store contract.
func TestObjectFSStore(t *testing.T) {
	objstoretest.Run(t, func(t *testing.T) objstore.Store {
		return objstore.FromObjectFS(keys.NewObjectFS(t.Name(), nil, newItemFS()))
	})
}

func TestObjectFS(t *testing.T) {
	ctx := t.Context()
	ifs := newItemFS()
	ofs := keys.NewObjectFS("item", nil, ifs)

	if _, err := ofs.Get(ctx, "a"); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("Get on a missing item: got %v, want fs.ErrNotExist", err)
	}
	data := []byte("secret-a")
	if err := ofs.Put(ctx, "a", 0600, data); err != nil {
		t.Fatal(err)
	}
	if string(data) != "secret-a" {
		t.Errorf("Put modified its argument: %q", data)
	}
	if err := ofs.Put(ctx, "dir/b", 0600, []byte("secret-b")); err != nil {
		t.Fatal(err)
	}
	if got, err := ofs.Get(ctx, "a"); err != nil || string(got) != "secret-a" {
		t.Errorf("Get(a) = %q, %v", got, err)
	}

	if err := ofs.Delete(ctx, "x"); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("Delete of a missing object: got %v, want fs.ErrNotExist", err)
	}
	if err := ofs.EnsurePrefix(ctx, "x/y", 0700); err != nil {
		t.Errorf("EnsurePrefix: %v", err)
	}
}

// The item is an InMemoryKeyStore in YAML, and keys with a user are
// preserved but not visible.
func TestObjectFSKeysWithUsers(t *testing.T) {
	ctx := t.Context()
	ifs := newItemFS()
	ofs := keys.NewObjectFS("item", nil, ifs)
	if err := ofs.Put(ctx, "a", 0600, []byte("secret-a")); err != nil {
		t.Fatal(err)
	}
	ims := keys.NewInMemoryKeyStore()
	if err := ims.ReadYAML(ctx, ifs, "item"); err != nil {
		t.Fatal(err)
	}
	ims.Add(keys.NewInfo("someone", "a", []byte("owned")))
	if err := ims.WriteYAML(ctx, ifs, "item", 0600); err != nil {
		t.Fatal(err)
	}
	if err := ofs.DeleteAll(ctx, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := ofs.Get(ctx, "a"); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("Get after DeleteAll: got %v, want fs.ErrNotExist", err)
	}
	ims = keys.NewInMemoryKeyStore()
	if err := ims.ReadYAML(ctx, ifs, "item"); err != nil {
		t.Fatal(err)
	}
	if ki, ok := ims.GetOwned("someone", "a"); !ok || string(ki.Token().Value()) != "owned" {
		t.Errorf("DeleteAll removed or changed a key with a user: %v %v", ki, ok)
	}
	if ims.Len() != 1 {
		t.Errorf("item has %d keys, want 1", ims.Len())
	}
}

func TestObjectFSFilesystems(t *testing.T) {
	ctx := t.Context()
	ifs := newItemFS()
	if err := keys.NewObjectFS("item", nil, ifs).Put(ctx, "a", 0600, []byte("v")); err != nil {
		t.Fatal(err)
	}

	// Reads use ro when it is supplied.
	ro := newItemFS()
	ofs := keys.NewObjectFS("item", ro, ifs)
	if _, err := ofs.Get(ctx, "a"); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("Get did not read from ro: %v", err)
	}
	if ro.reads != 1 {
		t.Errorf("ro reads: got %d, want 1", ro.reads)
	}

	// Without rw, writes fail and reads work.
	ofs = keys.NewObjectFS("item", ifs, nil)
	if got, err := ofs.Get(ctx, "a"); err != nil || string(got) != "v" {
		t.Errorf("read-only Get = %q, %v", got, err)
	}
	if err := ofs.Put(ctx, "b", 0600, []byte("v")); err == nil {
		t.Error("Put without a writable filesystem succeeded")
	}

	// Without either, everything fails.
	ofs = keys.NewObjectFS("item", nil, nil)
	if _, err := ofs.Get(ctx, "a"); err == nil || errors.Is(err, fs.ErrNotExist) {
		t.Errorf("Get without a filesystem: got %v", err)
	}

	// A corrupt item is an error, not an empty store.
	ifs.data["bad"] = []byte("{not yaml")
	if _, err := keys.NewObjectFS("bad", ifs, ifs).Get(ctx, "a"); err == nil || errors.Is(err, fs.ErrNotExist) {
		t.Errorf("Get on a corrupt item: got %v", err)
	}

	// A done context is reported.
	cctx, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := keys.NewObjectFS("item", ifs, ifs).Get(cctx, "a"); !errors.Is(err, context.Canceled) {
		t.Errorf("Get with a cancelled context: got %v", err)
	}
}

// Separate ObjectFS values over the same item do not lose each other's
// writes, since every read-modify-write of the item is serialized.
func TestObjectFSSharedItem(t *testing.T) {
	ctx := t.Context()
	ifs := newItemFS()
	const n = 20
	var wg sync.WaitGroup
	for i := range n {
		wg.Go(func() {
			ofs := keys.NewObjectFS("shared", ifs, ifs)
			if err := ofs.Put(ctx, fmt.Sprintf("k%d", i), 0600, []byte("v")); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	ims := keys.NewInMemoryKeyStore()
	if err := ims.ReadYAML(ctx, ifs, "shared"); err != nil {
		t.Fatal(err)
	}
	if ims.Len() != n {
		t.Errorf("got %d keys, want %d", ims.Len(), n)
	}
}

func TestInMemoryKeyStoreClear(t *testing.T) {
	ims := keys.NewInMemoryKeyStore()
	ims.Add(keys.NewInfo("u", "a", []byte("secret")))
	tok := ims.Keys()[0].Token()
	ims.Clear()
	if ims.Len() != 0 {
		t.Errorf("Len after Clear: %d", ims.Len())
	}
	if string(tok.Value()) != "secret" {
		t.Errorf("Clear changed a previously returned token: %q", tok.Value())
	}
}

// underUser places every path under user, to run the objstore.Store
// conformance tests, whose keys need not contain a slash, over an
// ObjectFS created with WithUserInPath.
type underUser struct {
	*keys.ObjectFS
	user string
}

func (u underUser) Get(ctx context.Context, path string) ([]byte, error) {
	return u.ObjectFS.Get(ctx, u.user+"/"+path)
}

func (u underUser) Put(ctx context.Context, path string, perm fs.FileMode, data []byte) error {
	return u.ObjectFS.Put(ctx, u.user+"/"+path, perm, data)
}

func (u underUser) Delete(ctx context.Context, path string) error {
	return u.ObjectFS.Delete(ctx, u.user+"/"+path)
}

func (u underUser) DeleteAll(ctx context.Context, prefix string) error {
	return u.ObjectFS.DeleteAll(ctx, u.user+"/"+prefix)
}

func TestObjectFSStoreUserInPath(t *testing.T) {
	objstoretest.Run(t, func(t *testing.T) objstore.Store {
		return objstore.FromObjectFS(underUser{keys.NewObjectFS(t.Name(), nil, newItemFS(), keys.WithUserInPath()), "alice"})
	})
}

// With WithUserInPath, keys with the same ID are kept for each user.
// readItem returns the InMemoryKeyStore stored in item.
func readItem(t *testing.T, ifs *itemFS, item string) *keys.InMemoryKeyStore {
	t.Helper()
	ims := keys.NewInMemoryKeyStore()
	if err := ims.ReadYAML(t.Context(), ifs, item); err != nil {
		t.Fatal(err)
	}
	return ims
}

func TestObjectFSUserInPath(t *testing.T) {
	ctx := t.Context()
	ifs := newItemFS()
	ofs := keys.NewObjectFS("item", nil, ifs, keys.WithUserInPath())
	for path, value := range map[string]string{
		"alice/github":    "a-gh",
		"bob/github":      "b-gh",
		"alice/gmail":     "a-gm",
		"alice/dir/token": "a-dir",
	} {
		if err := ofs.Put(ctx, path, 0600, []byte(value)); err != nil {
			t.Fatal(err)
		}
	}
	// Keys without a user are not visible, and are preserved.
	if err := keys.NewObjectFS("item", nil, ifs).Put(ctx, "github", 0600, []byte("none")); err != nil {
		t.Fatal(err)
	}

	for path, want := range map[string]string{"alice/github": "a-gh", "bob/github": "b-gh", "alice/dir/token": "a-dir"} {
		if got, err := ofs.Get(ctx, path); err != nil || string(got) != want {
			t.Errorf("Get(%q) = %q, %v, want %q", path, got, err, want)
		}
	}
	ims := readItem(t, ifs, "item")
	if ki, ok := ims.GetOwned("alice", "dir/token"); !ok || string(ki.Token().Value()) != "a-dir" {
		t.Errorf("alice/dir/token is not stored as user alice, ID dir/token: %v %v", ki, ok)
	}

	if err := ofs.Delete(ctx, "bob/github"); err != nil {
		t.Fatal(err)
	}
	if _, err := ofs.Get(ctx, "bob/github"); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("Get after Delete: got %v", err)
	}
	if err := ofs.DeleteAll(ctx, "alice/"); err != nil {
		t.Fatal(err)
	}
	ims = readItem(t, ifs, "item")
	if specs := ims.KeySpecs(); len(specs) != 1 || specs[0] != (keys.KeySpec{ID: "github"}) {
		t.Errorf("after deleting alice's and bob's keys: %v, want only the key without a user", specs)
	}
}

// With WithUserInPath, a path must name both a user and an ID.
func TestObjectFSUserInPathInvalid(t *testing.T) {
	ctx := t.Context()
	ofs := keys.NewObjectFS("item", nil, newItemFS(), keys.WithUserInPath())
	for _, path := range []string{"github", "/github", "alice/", ""} {
		if _, err := ofs.Get(ctx, path); !errors.Is(err, fs.ErrInvalid) {
			t.Errorf("Get(%q): got %v, want fs.ErrInvalid", path, err)
		}
		if err := ofs.Put(ctx, path, 0600, []byte("x")); !errors.Is(err, fs.ErrInvalid) {
			t.Errorf("Put(%q): got %v, want fs.ErrInvalid", path, err)
		}
		if err := ofs.Delete(ctx, path); !errors.Is(err, fs.ErrInvalid) {
			t.Errorf("Delete(%q): got %v, want fs.ErrInvalid", path, err)
		}
	}
}
