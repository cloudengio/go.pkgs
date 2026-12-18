// Copyright 2026 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

package keys

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strings"
	"sync"

	"cloudeng.io/file"
	"gopkg.in/yaml.v3"
)

// ObjectFS stores objects as the keys of an InMemoryKeyStore that is kept,
// as YAML, in a single item of a file.ReadFileFS and file.ReadWriteFileFS,
// such as a keychain item. An object's path is the ID of a key with no user,
// and its contents are the key's token. ObjectFS implements
// cloudeng.io/file/objstore.ObjectFS, and is intended to be used with
// objstore.FromObjectFS to keep a small number of secrets, eg. OAuth 2.0
// refresh tokens, in one keychain item.
//
// Every operation reads the whole item, and Put, Delete and DeleteAll write
// it back. These read-modify-write cycles are serialized for all ObjectFS
// values in the process that use the same item, but not across processes.
// Keys in the item that have a user are preserved but are not visible
// through ObjectFS.
type ObjectFS struct {
	item string
	ro   file.ReadFileFS
	rw   file.ReadWriteFileFS
	mu   *sync.Mutex
}

// itemLocks holds a *sync.Mutex for each item used by an ObjectFS.
var itemLocks sync.Map

// NewObjectFS returns an ObjectFS that stores objects in item. Reads use ro,
// or rw if ro is nil; writes use rw. Either may be nil, in which case the
// operations that need it return an error.
func NewObjectFS(item string, ro file.ReadFileFS, rw file.ReadWriteFileFS) *ObjectFS {
	mu, _ := itemLocks.LoadOrStore(item, &sync.Mutex{})
	return &ObjectFS{item: item, ro: ro, rw: rw, mu: mu.(*sync.Mutex)}
}

func (o *ObjectFS) read(ctx context.Context) (*InMemoryKeyStore, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	rfs := o.ro
	if rfs == nil && o.rw != nil {
		rfs = o.rw
	}
	if rfs == nil {
		return nil, fmt.Errorf("keys.ObjectFS %q: no filesystem to read from", o.item)
	}
	ims := NewInMemoryKeyStore()
	data, err := rfs.ReadFileCtx(ctx, o.item)
	if errors.Is(err, fs.ErrNotExist) {
		return ims, nil
	}
	if err != nil {
		return nil, err
	}
	defer clear(data)
	if err := yaml.Unmarshal(data, ims); err != nil {
		ims.Clear()
		return nil, fmt.Errorf("keys.ObjectFS %q: %w", o.item, err)
	}
	return ims, nil
}

func (o *ObjectFS) write(ctx context.Context, ims *InMemoryKeyStore) error {
	if o.rw == nil {
		return fmt.Errorf("keys.ObjectFS %q: no filesystem to write to", o.item)
	}
	data, err := yaml.Marshal(ims)
	if err != nil {
		return fmt.Errorf("keys.ObjectFS %q: %w", o.item, err)
	}
	defer clear(data)
	return o.rw.WriteFileCtx(ctx, o.item, data, 0600)
}

// Get implements objstore.ObjectFS. It returns an error wrapping
// fs.ErrNotExist if there is no object at path.
func (o *ObjectFS) Get(ctx context.Context, path string) ([]byte, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	ims, err := o.read(ctx)
	if err != nil {
		return nil, err
	}
	defer ims.Clear()
	ki, ok := ims.GetOwned("", path)
	if !ok {
		return nil, fmt.Errorf("keys.ObjectFS %q: %q: %w", o.item, path, fs.ErrNotExist)
	}
	return bytes.Clone(ki.token), nil
}

// Put implements objstore.ObjectFS. The permissions are ignored. data is
// not modified.
func (o *ObjectFS) Put(ctx context.Context, path string, _ fs.FileMode, data []byte) error {
	o.mu.Lock()
	defer o.mu.Unlock()
	ims, err := o.read(ctx)
	if err != nil {
		return err
	}
	defer ims.Clear()
	// NewInfo zeroes the slice it is given, so pass a copy.
	ims.Add(NewInfo("", path, slices.Clone(data)))
	return o.write(ctx, ims)
}

// EnsurePrefix implements objstore.ObjectFS; it does nothing since objects
// are not stored in a hierarchy.
func (o *ObjectFS) EnsurePrefix(context.Context, string, fs.FileMode) error {
	return nil
}

// Delete implements objstore.ObjectFS. It returns an error wrapping
// fs.ErrNotExist if there is no object at path.
func (o *ObjectFS) Delete(ctx context.Context, path string) error {
	o.mu.Lock()
	defer o.mu.Unlock()
	ims, err := o.read(ctx)
	if err != nil {
		return err
	}
	defer ims.Clear()
	ki, ok := ims.GetOwned("", path)
	if !ok {
		return fmt.Errorf("keys.ObjectFS %q: %q: %w", o.item, path, fs.ErrNotExist)
	}
	clear(ki.token)
	ims.Delete("", path)
	return o.write(ctx, ims)
}

// DeleteAll implements objstore.ObjectFS.
func (o *ObjectFS) DeleteAll(ctx context.Context, prefix string) error {
	o.mu.Lock()
	defer o.mu.Unlock()
	ims, err := o.read(ctx)
	if err != nil {
		return err
	}
	defer ims.Clear()
	for _, ki := range ims.Keys() {
		if ki.User == "" && strings.HasPrefix(ki.ID, prefix) {
			clear(ki.token)
			ims.Delete("", ki.ID)
		}
	}
	return o.write(ctx, ims)
}
