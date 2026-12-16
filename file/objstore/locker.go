// Copyright 2026 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

package objstore

import (
	"context"
	"time"

	"cloudeng.io/sync/ctxsync"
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

type keyedLocker struct {
	locks *ctxsync.KeyedMutex
}

// NewKeyedLocker returns a Locker that provides mutual exclusion on keys using
// an in-process keyed mutex. Its Scope is [ScopeProcess]: it excludes only
// goroutines of this process, and nothing prevents another process, or a tool
// operating on the same storage by other means, from interleaving with it.
//
// It is what a Store whose underlying storage cannot make a read-modify-write
// sequence atomic uses when it has no lock directory to work with, and so
// cannot report [ScopeHost]; such a Store should offer [NewFileLocker] as the
// alternative that widens its Scope.
//
// The lock is the exclusion here, rather than an optimization over one, so by
// default it is the process-wide lock, as for [FromObjectFS]: sharing it is
// what makes the exclusion cover the process when two Stores are constructed
// over the same backend. [WithPrivateLock] gives the returned Locker stripes
// of its own, which is correct only when nothing else in the process reaches
// the same objects.
//
// Keys need not be valid Store keys. No lock may be taken whilst another is
// held: keys are striped, so any two keys may map to one lock, and nesting
// deadlocks whether or not the keys are equal.
func NewKeyedLocker(opts ...LockOption) Locker {
	return &keyedLocker{locks: resolveLock(opts, WithProcessLock())}
}

// Lock implements Locker. The returned unlock function ignores its context and
// always returns nil: the mutex is held until it is released and so cannot be
// lost while held.
func (l *keyedLocker) Lock(ctx context.Context, key string) (func(context.Context) error, error) {
	unlock, err := l.locks.Lock(ctx, key)
	if err != nil {
		return nil, err
	}
	return func(context.Context) error {
		unlock()
		return nil
	}, nil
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
