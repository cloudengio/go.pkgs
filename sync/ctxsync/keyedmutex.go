// Copyright 2026 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

package ctxsync

import (
	"context"
	"hash/fnv"
)

// DefaultStripes is the number of lock stripes used by a KeyedMutex when
// not otherwise specified.
const DefaultStripes = 64

// KeyedMutex provides context-aware mutual exclusion on string keys using a
// fixed number of lock stripes. A key always maps to the same stripe, so
// holders of the same key exclude each other, but distinct keys may share a
// stripe and so occasionally wait for each other. This bounds memory use
// without tracking, or cleaning up, a lock per key. Waiting for a stripe is
// abandoned when the context is done. The locks are held in-process only.
type KeyedMutex struct {
	stripes []chan struct{}
}

// NewKeyedMutex returns a KeyedMutex with the specified number of stripes,
// or DefaultStripes if stripes is not positive.
func NewKeyedMutex(stripes int) *KeyedMutex {
	if stripes <= 0 {
		stripes = DefaultStripes
	}
	k := &KeyedMutex{stripes: make([]chan struct{}, stripes)}
	for i := range k.stripes {
		k.stripes[i] = make(chan struct{}, 1)
	}
	return k
}

// Lock acquires the lock for key and returns the function that releases it,
// which must be called exactly once. It returns ctx.Err() if ctx is done
// before the lock is acquired. Locks are not reentrant.
func (k *KeyedMutex) Lock(ctx context.Context, key string) (unlock func(), err error) {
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
