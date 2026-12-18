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
// such as a keychain item. By default an object's path is the ID of a key
// with no user; with WithUserInPath it is "<user>/<id>", so that keys with
// commonly used IDs, eg. "github", can be stored for more than one user. An
// object's contents are the key's token. ObjectFS implements
// cloudeng.io/file/objstore.ObjectFS, and is intended to be used with
// objstore.FromObjectFS to keep a small number of secrets, eg. OAuth 2.0
// refresh tokens, in one keychain item.
//
// Every operation reads the whole item, and Put, Delete and DeleteAll write
// it back. These read-modify-write cycles are serialized for all ObjectFS
// values in the process that use the same item, but not across processes.
// Keys in the item that cannot be named by a path, those with a user by
// default and those without one with WithUserInPath, are preserved but are
// not visible through ObjectFS.
type ObjectFS struct {
	item       string
	ro         file.ReadFileFS
	rw         file.ReadWriteFileFS
	mu         *sync.Mutex
	userInPath bool
}

// ObjectFSOption represents an option to NewObjectFS.
type ObjectFSOption func(*ObjectFS)

// WithUserInPath names objects by "<user>/<id>": the path's first element
// is the key's user, and the remainder, which may contain further slashes,
// its ID. A path without a non-empty user and ID is rejected with an error
// wrapping fs.ErrInvalid.
func WithUserInPath() ObjectFSOption {
	return func(o *ObjectFS) { o.userInPath = true }
}

// itemLocks holds a *sync.Mutex for each item used by an ObjectFS.
var itemLocks sync.Map

// NewObjectFS returns an ObjectFS that stores objects in item. Reads use ro,
// or rw if ro is nil; writes use rw. Either may be nil, in which case the
// operations that need it return an error.
func NewObjectFS(item string, ro file.ReadFileFS, rw file.ReadWriteFileFS, opts ...ObjectFSOption) *ObjectFS {
	mu, _ := itemLocks.LoadOrStore(item, &sync.Mutex{})
	o := &ObjectFS{item: item, ro: ro, rw: rw, mu: mu.(*sync.Mutex)}
	for _, fn := range opts {
		fn(o)
	}
	return o
}

// spec returns the key named by path.
func (o *ObjectFS) spec(path string) (KeySpec, error) {
	if !o.userInPath {
		return KeySpec{ID: path}, nil
	}
	user, id, ok := strings.Cut(path, "/")
	if !ok || user == "" || id == "" {
		return KeySpec{}, fmt.Errorf("keys.ObjectFS %q: %q is not of the form <user>/<id>: %w", o.item, path, fs.ErrInvalid)
	}
	return KeySpec{User: user, ID: id}, nil
}

// path returns the path that names ki, and false if there is none.
func (o *ObjectFS) path(ki Info) (string, bool) {
	if !o.userInPath {
		return ki.ID, ki.User == ""
	}
	return ki.User + "/" + ki.ID, ki.User != ""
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
	spec, err := o.spec(path)
	if err != nil {
		return nil, err
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	ims, err := o.read(ctx)
	if err != nil {
		return nil, err
	}
	defer ims.Clear()
	ki, ok := ims.GetOwned(spec.User, spec.ID)
	if !ok {
		return nil, fmt.Errorf("keys.ObjectFS %q: %q: %w", o.item, path, fs.ErrNotExist)
	}
	return bytes.Clone(ki.token), nil
}

// Put implements objstore.ObjectFS. The permissions are ignored. data is
// not modified.
func (o *ObjectFS) Put(ctx context.Context, path string, _ fs.FileMode, data []byte) error {
	spec, err := o.spec(path)
	if err != nil {
		return err
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	ims, err := o.read(ctx)
	if err != nil {
		return err
	}
	defer ims.Clear()
	// NewInfo zeroes the slice it is given, so pass a copy.
	ims.Add(NewInfo(spec.User, spec.ID, slices.Clone(data)))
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
	spec, err := o.spec(path)
	if err != nil {
		return err
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	ims, err := o.read(ctx)
	if err != nil {
		return err
	}
	defer ims.Clear()
	ki, ok := ims.GetOwned(spec.User, spec.ID)
	if !ok {
		return fmt.Errorf("keys.ObjectFS %q: %q: %w", o.item, path, fs.ErrNotExist)
	}
	clear(ki.token)
	ims.Delete(spec.User, spec.ID)
	return o.write(ctx, ims)
}

// DeleteAll implements objstore.ObjectFS. It deletes the objects whose
// paths start with prefix; with WithUserInPath, "alice/" deletes all of
// alice's keys.
func (o *ObjectFS) DeleteAll(ctx context.Context, prefix string) error {
	o.mu.Lock()
	defer o.mu.Unlock()
	ims, err := o.read(ctx)
	if err != nil {
		return err
	}
	defer ims.Clear()
	for _, ki := range ims.Keys() {
		if p, ok := o.path(ki); ok && strings.HasPrefix(p, prefix) {
			clear(ki.token)
			ims.Delete(ki.User, ki.ID)
		}
	}
	return o.write(ctx, ims)
}
