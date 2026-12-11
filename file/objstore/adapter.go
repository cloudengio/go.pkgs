// Copyright 2026 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

package objstore

import (
	"context"
	"errors"
	"io/fs"
	"path"

	"cloudeng.io/sync/ctxsync"
)

// FromObjectFS returns a Store backed by ofs whose guarantees hold within
// the current process: operations on the same key are serialized using the
// package's process-wide lock (see InitProcessLock) and versions are derived
// from object contents (see ContentVersion).
// Keys are used as paths within ofs, which should therefore be rooted at
// an appropriate location (eg. using localfs.NewRoot). Not-exist errors
// are recognized via errors.Is(err, fs.ErrNotExist) or, if ofs implements
// it, an IsNotExist(error) bool method. Every method reports ctx.Err() if ctx
// is done, including whilst waiting for a key's lock, rather than blocking.
//
// The in-process lock is the only thing that makes a read-modify-write here
// atomic, so the shared lock is what allows the Store to report
// [ScopeProcess]: any number of Stores over the same ofs exclude each other.
// With WithPrivateLock the serialization covers only operations issued
// through the returned Store, and it is then the caller's responsibility to
// ensure that it is the only Store over ofs; two Stores over one ofs with
// private locks will interleave a read-modify-write and lose writes.
func FromObjectFS(ofs ObjectFS, opts ...LockOption) Store {
	return &objectFSStore{
		fs:    ofs,
		locks: resolveLock(opts, WithProcessLock()),
	}
}

type objectFSStore struct {
	fs    ObjectFS
	locks *ctxsync.KeyedMutex
}

func (s *objectFSStore) isNotExist(err error) bool {
	if errors.Is(err, fs.ErrNotExist) {
		return true
	}
	if ne, ok := s.fs.(interface{ IsNotExist(error) bool }); ok {
		return ne.IsNotExist(err)
	}
	return false
}

func (s *objectFSStore) get(ctx context.Context, key string) ([]byte, Version, bool, error) {
	data, err := s.fs.Get(ctx, key)
	if err != nil {
		if s.isNotExist(err) {
			return nil, "", false, nil
		}
		return nil, "", false, err
	}
	return data, ContentVersion(data), true, nil
}

// Get implements Store.
func (s *objectFSStore) Get(ctx context.Context, key string) ([]byte, Version, error) {
	if err := ValidateKey(key); err != nil {
		return nil, "", err
	}
	unlock, err := s.locks.Lock(ctx, key)
	if err != nil {
		return nil, "", err
	}
	defer unlock()
	data, v, ok, err := s.get(ctx, key)
	if err != nil {
		return nil, "", err
	}
	if !ok {
		return nil, "", NotExistError(key)
	}
	return data, v, nil
}

// Put implements Store.
func (s *objectFSStore) Put(ctx context.Context, key string, data []byte, opts PutOptions) (Version, error) {
	if err := ValidateKey(key); err != nil {
		return "", err
	}
	unlock, err := s.locks.Lock(ctx, key)
	if err != nil {
		return "", err
	}
	defer unlock()
	_, cur, ok, err := s.get(ctx, key)
	if err != nil {
		return "", err
	}
	if err := opts.Check(ok, cur); err != nil {
		return "", err
	}
	if dir := path.Dir(key); dir != "." {
		if err := s.fs.EnsurePrefix(ctx, dir, 0700); err != nil {
			return "", err
		}
	}
	if err := s.fs.Put(ctx, key, opts.FileMode(), data); err != nil {
		return "", err
	}
	return ContentVersion(data), nil
}

// Delete implements Store.
func (s *objectFSStore) Delete(ctx context.Context, key string, ifMatch Version) error {
	if err := ValidateKey(key); err != nil {
		return err
	}
	unlock, err := s.locks.Lock(ctx, key)
	if err != nil {
		return err
	}
	defer unlock()
	return s.delete(ctx, key, ifMatch)
}

func (s *objectFSStore) delete(ctx context.Context, key string, ifMatch Version) error {
	if ifMatch != "" {
		_, cur, ok, err := s.get(ctx, key)
		if err != nil {
			return err
		}
		if !ok {
			return NotExistError(key)
		}
		if cur != ifMatch {
			return ConflictError(key, "version mismatch")
		}
	}
	if err := s.fs.Delete(ctx, key); err != nil {
		if s.isNotExist(err) {
			return NotExistError(key)
		}
		return err
	}
	return nil
}

// Take implements Store.
func (s *objectFSStore) Take(ctx context.Context, key string) ([]byte, error) {
	if err := ValidateKey(key); err != nil {
		return nil, err
	}
	unlock, err := s.locks.Lock(ctx, key)
	if err != nil {
		return nil, err
	}
	defer unlock()
	data, _, ok, err := s.get(ctx, key)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, NotExistError(key)
	}
	if err := s.delete(ctx, key, ""); err != nil {
		return nil, err
	}
	return data, nil
}

// Scope implements Store.
func (s *objectFSStore) Scope() Scope {
	return ScopeProcess
}
