// Copyright 2026 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

package objstore

import (
	"context"
	"time"
)

// Locker provides mutual exclusion on named keys, typically across
// processes and hosts, and is used by Store implementations that cannot
// otherwise make a read-modify-write sequence atomic to widen their Scope.
// A Locker excludes only clients that use the same Locker implementation,
// and the same lock namespace.
type Locker interface {
	// Lock waits until the lock for key is held, or ctx is done, and returns
	// the function to release it. The release function takes its own
	// context so that the lock can be released after the context passed to
	// Lock is done. It reports an error if the lock was no longer held, for
	// example because a lease on it expired, in which case mutual exclusion
	// may have been violated while it was held.
	Lock(ctx context.Context, key string) (unlock func(ctx context.Context) error, err error)
}

type leaseLocker struct {
	store  Store
	prefix string
	ttl    time.Duration
	opts   []LeaseOption
}

// NewLeaseLocker returns a Locker that holds a lease, using Acquire, on
// prefix+key in s for the duration of the lock. Its Scope is that of s, and
// since the leases expire after ttl, ttl must exceed the time for which a
// lock is held. Unlock reports an error wrapping ErrLeaseLost if the lease
// expired and was taken by another client. prefix, and each key, must form a
// valid Store key.
func NewLeaseLocker(s Store, prefix string, ttl time.Duration, opts ...LeaseOption) Locker {
	return &leaseLocker{store: s, prefix: prefix, ttl: ttl, opts: opts}
}

// Lock implements Locker.
func (l *leaseLocker) Lock(ctx context.Context, key string) (func(context.Context) error, error) {
	lease, err := Acquire(ctx, l.store, l.prefix+key, l.ttl, l.opts...)
	if err != nil {
		return nil, err
	}
	return lease.Release, nil
}
