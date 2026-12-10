// Copyright 2026 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

package objstore

import (
	"context"
	"errors"
	"io/fs"
	"path"

	"cloudeng.io/file/objstore/internal/stripes"
)

// FromObjectFS returns a Store backed by ofs whose guarantees hold only
// within the current process and only for access made via the returned
// Store: operations on the same key are serialized using in-process locks
// and versions are derived from object contents (see ContentVersion).
// Keys are used as paths within ofs, which should therefore be rooted at
// an appropriate location (eg. using localfs.NewRoot). Not-exist errors
// are recognized via errors.Is(err, fs.ErrNotExist) or, if ofs implements
// it, an IsNotExist(error) bool method.
func FromObjectFS(ofs ObjectFS) Store {
	return &objectFSStore{fs: ofs}
}

type objectFSStore struct {
	fs    ObjectFS
	locks stripes.Mutexes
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
	mu := s.locks.For(key)
	mu.Lock()
	defer mu.Unlock()
	data, v, ok, err := s.get(ctx, key)
	if err != nil {
		return nil, "", err
	}
	if !ok {
		return nil, "", ErrNotExist
	}
	return data, v, nil
}

// Put implements Store.
func (s *objectFSStore) Put(ctx context.Context, key string, data []byte, opts PutOptions) (Version, error) {
	if err := ValidateKey(key); err != nil {
		return "", err
	}
	mu := s.locks.For(key)
	mu.Lock()
	defer mu.Unlock()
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
	mu := s.locks.For(key)
	mu.Lock()
	defer mu.Unlock()
	return s.delete(ctx, key, ifMatch)
}

func (s *objectFSStore) delete(ctx context.Context, key string, ifMatch Version) error {
	if ifMatch != "" {
		_, cur, ok, err := s.get(ctx, key)
		if err != nil {
			return err
		}
		if !ok {
			return ErrNotExist
		}
		if cur != ifMatch {
			return ErrConflict
		}
	}
	if err := s.fs.Delete(ctx, key); err != nil {
		if s.isNotExist(err) {
			return ErrNotExist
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
	mu := s.locks.For(key)
	mu.Lock()
	defer mu.Unlock()
	data, _, ok, err := s.get(ctx, key)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, ErrNotExist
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
