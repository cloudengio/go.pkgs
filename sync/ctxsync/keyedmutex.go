// Copyright 2026 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

package ctxsync

import (
	"context"
	"errors"
	"hash/fnv"
)

// DefaultStripes is the number of lock stripes used by a KeyedMutex when
// not otherwise specified.
const DefaultStripes = 64

// ErrUninitialized is returned by KeyedMutex.Lock for a KeyedMutex that was
// not created by NewKeyedMutex and so holds no stripes.
var ErrUninitialized = errors.New("ctxsync: KeyedMutex was not created by NewKeyedMutex")

// KeyedMutex provides context-aware mutual exclusion on string keys using a
// fixed number of lock stripes. A key always maps to the same stripe, so
// holders of the same key exclude each other, but distinct keys may share a
// stripe and so occasionally wait for each other. This bounds memory use
// without tracking, or cleaning up, a lock per key. Waiting for a stripe is
// abandoned when the context is done. The locks are held in-process only.
//
// A KeyedMutex must be created by NewKeyedMutex: the zero value holds no
// stripes and Lock reports ErrUninitialized for one, rather than lazily
// allocating them, so that the lifetime of the stripes is always that of a
// value the caller created. A KeyedMutex shared by several users is therefore
// theirs to create and to hold, by whatever means suit them, and never a
// hidden singleton here.
type KeyedMutex struct {
	stripes []chan struct{}
}

// NewKeyedMutex returns a KeyedMutex with the specified number of stripes,
// or DefaultStripes if stripes is not positive.
func NewKeyedMutex(stripes int) *KeyedMutex {
	return &KeyedMutex{stripes: newStripes(stripes)}
}

func newStripes(n int) []chan struct{} {
	if n <= 0 {
		n = DefaultStripes
	}
	stripes := make([]chan struct{}, n)
	for i := range stripes {
		stripes[i] = make(chan struct{}, 1)
	}
	return stripes
}

// Lock acquires the lock for key and returns the function that releases it,
// which must be called exactly once. It returns ErrUninitialized if k was not
// created by NewKeyedMutex, or ctx.Err() if ctx is done before the lock is
// acquired. Locks are not reentrant.
func (k *KeyedMutex) Lock(ctx context.Context, key string) (unlock func(), err error) {
	if len(k.stripes) == 0 {
		return nil, ErrUninitialized
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	h := fnv.New32a()
	_, _ = h.Write([]byte(key))
	ch := k.stripes[int(h.Sum32()%uint32(len(k.stripes)))] //nolint:gosec // G115: len is small and positive.
	select {
	case ch <- struct{}{}:
		return func() { <-ch }, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}
