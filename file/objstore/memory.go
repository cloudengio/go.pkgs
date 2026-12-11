// Copyright 2026 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

package objstore

import (
	"bytes"
	"context"
	"iter"
	"slices"
	"strconv"
	"strings"
	"sync"
)

// Memory is an in-memory Store and Lister whose guarantees hold within a
// single process. Versions are never reused, even for identical contents.
type Memory struct {
	mu   sync.Mutex
	objs map[string]memObject
	next uint64
}

type memObject struct {
	data    []byte
	version Version
}

// NewMemory returns a new, empty, in-memory Store.
func NewMemory() *Memory {
	return &Memory{objs: map[string]memObject{}}
}

// Get implements Store.
func (m *Memory) Get(ctx context.Context, key string) ([]byte, Version, error) {
	if err := ValidateKey(key); err != nil {
		return nil, "", err
	}
	if err := ctx.Err(); err != nil {
		return nil, "", err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	obj, ok := m.objs[key]
	if !ok {
		return nil, "", NotExistError(key)
	}
	return bytes.Clone(obj.data), obj.version, nil
}

// Put implements Store.
func (m *Memory) Put(ctx context.Context, key string, data []byte, opts PutOptions) (Version, error) {
	if err := ValidateKey(key); err != nil {
		return "", err
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	cur, ok := m.objs[key]
	if err := opts.Check(ok, cur.version); err != nil {
		return "", err
	}
	m.next++
	v := Version(strconv.FormatUint(m.next, 10))
	m.objs[key] = memObject{data: bytes.Clone(data), version: v}
	return v, nil
}

// Delete implements Store.
func (m *Memory) Delete(ctx context.Context, key string, ifMatch Version) error {
	if err := ValidateKey(key); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	cur, ok := m.objs[key]
	if !ok {
		return NotExistError(key)
	}
	if ifMatch != "" && cur.version != ifMatch {
		return ConflictError(key, "version mismatch")
	}
	delete(m.objs, key)
	return nil
}

// Take implements Store.
func (m *Memory) Take(ctx context.Context, key string) ([]byte, error) {
	if err := ValidateKey(key); err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	obj, ok := m.objs[key]
	if !ok {
		return nil, NotExistError(key)
	}
	delete(m.objs, key)
	// The object is no longer referenced by the store, so its data can be
	// handed to the caller without a copy.
	return obj.data, nil
}

// Scope implements Store.
func (m *Memory) Scope() Scope {
	return ScopeProcess
}

// Len returns the number of objects in the store.
func (m *Memory) Len() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.objs)
}

// List implements Lister. The keys are returned in lexical order as of the
// time that List is called.
func (m *Memory) List(_ context.Context, prefix string) iter.Seq2[string, error] {
	m.mu.Lock()
	keys := make([]string, 0, len(m.objs))
	for k := range m.objs {
		if strings.HasPrefix(k, prefix) {
			keys = append(keys, k)
		}
	}
	m.mu.Unlock()
	slices.Sort(keys)
	return func(yield func(string, error) bool) {
		for _, k := range keys {
			if !yield(k, nil) {
				return
			}
		}
	}
}
