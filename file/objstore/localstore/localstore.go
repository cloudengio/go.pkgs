// Copyright 2026 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

// Package localstore provides an objstore.Store backed by files in a local
// directory whose guarantees hold across all processes on a host.
package localstore

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"iter"
	"os"
	"path"
	"path/filepath"
	"strings"

	ilocalfs "cloudeng.io/file/internal/localfs"
	"cloudeng.io/file/objstore"
)

// Store is an objstore.Store and objstore.Lister that stores each object in
// its own file below a root directory. Operations that modify an object
// are serialized, across goroutines and processes, using an
// objstore.Locker over the .locks sub-directory of the root (see
// objstore.NewFileLocker), so that all stores over the same root agree on
// the lock namespace by construction. The file operations are shared with
// cloudeng.io/file/localfs. Objects
// are written to a temporary file that is then renamed into place so that
// readers never observe partially written objects and Get requires no
// lock. Versions are derived from object contents. Writes are not synced to
// stable storage.
type Store struct {
	root   string
	locker objstore.Locker
}

const (
	dirPerm = 0700
	lockDir = ".locks"
)

// New returns a Store rooted at root, creating root if necessary. opts select
// the in-process locking used by the store's objstore.Locker; since the lock
// files, not the in-process lock, are what give the Store its ScopeHost
// guarantee, no option weakens it. The default is a private lock, so keys here
// do not contend with equal keys used elsewhere in the process; see
// objstore.NewFileLocker.
func New(root string, opts ...objstore.LockOption) (*Store, error) {
	if err := os.MkdirAll(root, dirPerm); err != nil {
		return nil, fmt.Errorf("localstore: %w", err)
	}
	locker, err := objstore.NewFileLocker(filepath.Join(root, lockDir), opts...)
	if err != nil {
		return nil, fmt.Errorf("localstore: %w", err)
	}
	return &Store{root: root, locker: locker}, nil
}

// Root returns the store's root directory.
func (s *Store) Root() string {
	return s.root
}

func (s *Store) path(key string) string {
	return filepath.Join(s.root, filepath.FromSlash(key))
}

// lock acquires the in-process and inter-process locks for key. The returned
// function releases them and reports any error from doing so: objstore.Locker
// permits an implementation to report that the lock had been lost, which
// means mutual exclusion may have been violated whilst it was held, so the
// callers below join it to their own result rather than discarding it. It is
// released with a context that cannot be cancelled, since the lock must be
// given up even when the operation's context is already done.
func (s *Store) lock(ctx context.Context, key string) (func() error, error) {
	unlock, err := s.locker.Lock(ctx, key)
	if err != nil {
		return nil, fmt.Errorf("localstore: lock %q: %w", key, err)
	}
	release := context.WithoutCancel(ctx)
	return func() error {
		if err := unlock(release); err != nil {
			return fmt.Errorf("localstore: unlock %q: %w", key, err)
		}
		return nil
	}, nil
}

func (s *Store) read(key string) ([]byte, objstore.Version, bool, error) {
	// Get does not lock since objects are replaced atomically.
	data, err := ilocalfs.ReadFile(context.Background(), s.path(key), false)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, "", false, nil
		}
		return nil, "", false, err
	}
	return data, objstore.ContentVersion(data), true, nil
}

// Get implements objstore.Store.
func (s *Store) Get(ctx context.Context, key string) ([]byte, objstore.Version, error) {
	if err := objstore.ValidateKey(key); err != nil {
		return nil, "", err
	}
	if err := ctx.Err(); err != nil {
		return nil, "", err
	}
	data, v, ok, err := s.read(key)
	if err != nil {
		return nil, "", err
	}
	if !ok {
		return nil, "", objstore.NotExistError(key)
	}
	return data, v, nil
}

// Put implements objstore.Store.
func (s *Store) Put(ctx context.Context, key string, data []byte, opts objstore.PutOptions) (_ objstore.Version, err error) {
	if err := objstore.ValidateKey(key); err != nil {
		return "", err
	}
	unlock, err := s.lock(ctx, key)
	if err != nil {
		return "", err
	}
	defer func() { err = errors.Join(err, unlock()) }()
	_, cur, ok, err := s.read(key)
	if err != nil {
		return "", err
	}
	if err := opts.Check(ok, cur); err != nil {
		// Check does not know the key; wrapping keeps Put's conflicts worded
		// like Delete's rather than arriving without one.
		return "", fmt.Errorf("%q: %w", key, err)
	}
	if err := ilocalfs.ReplaceFile(s.path(key), data, opts.FileMode(), dirPerm); err != nil {
		return "", fmt.Errorf("localstore: put %q: %w", key, err)
	}
	return objstore.ContentVersion(data), nil
}

// Delete implements objstore.Store.
func (s *Store) Delete(ctx context.Context, key string, ifMatch objstore.Version) (err error) {
	if err := objstore.ValidateKey(key); err != nil {
		return err
	}
	unlock, err := s.lock(ctx, key)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, unlock()) }()
	_, cur, ok, err := s.read(key)
	if err != nil {
		return err
	}
	if !ok {
		return objstore.NotExistError(key)
	}
	if ifMatch != "" && cur != ifMatch {
		return objstore.ConflictError(key, "version mismatch")
	}
	return s.remove(key)
}

func (s *Store) remove(key string) error {
	// The caller holds the key's lock.
	if err := ilocalfs.Remove(context.Background(), s.path(key), false); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return objstore.NotExistError(key)
		}
		return err
	}
	return nil
}

// Take implements objstore.Store.
func (s *Store) Take(ctx context.Context, key string) (_ []byte, err error) {
	if err := objstore.ValidateKey(key); err != nil {
		return nil, err
	}
	unlock, err := s.lock(ctx, key)
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, unlock()) }()
	data, _, ok, err := s.read(key)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, objstore.NotExistError(key)
	}
	if err := s.remove(key); err != nil {
		return nil, err
	}
	return data, nil
}

// Scope implements objstore.Store.
func (s *Store) Scope() objstore.Scope {
	return objstore.ScopeHost
}

// List implements objstore.Lister.
func (s *Store) List(ctx context.Context, prefix string) iter.Seq2[string, error] {
	return func(yield func(string, error) bool) {
		// Walk only the directory that contains all keys with prefix.
		start := s.root
		if i := strings.LastIndexByte(prefix, '/'); i >= 0 {
			dir := path.Clean(prefix[:i])
			if err := objstore.ValidateKey(dir); err != nil {
				yield("", err)
				return
			}
			start = s.path(dir)
		}
		err := filepath.WalkDir(start, func(p string, d fs.DirEntry, err error) error {
			return s.visit(ctx, start, prefix, p, d, err, yield)
		})
		if err != nil {
			yield("", err)
		}
	}
}

// visit is the filepath.WalkDirFunc used by List.
func (s *Store) visit(ctx context.Context, start, prefix, p string, d fs.DirEntry, err error, yield func(string, error) bool) error {
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if p == start {
		return nil
	}
	if strings.HasPrefix(d.Name(), ".") {
		// Internal files and directories.
		if d.IsDir() {
			return filepath.SkipDir
		}
		return nil
	}
	if d.IsDir() {
		return nil
	}
	rel, err := filepath.Rel(s.root, p)
	if err != nil {
		return err
	}
	if key := filepath.ToSlash(rel); strings.HasPrefix(key, prefix) && !yield(key, nil) {
		return filepath.SkipAll
	}
	return nil
}
