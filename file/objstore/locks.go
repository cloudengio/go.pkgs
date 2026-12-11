// Copyright 2026 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

package objstore

import (
	"sync"

	"cloudeng.io/sync/ctxsync"
)

var (
	processLockOnce    sync.Once
	processLock        *ctxsync.KeyedMutex
	processLockStripes int
)

// InitProcessLock initializes the process-wide KeyedMutex that FromObjectFS
// and NewFileLocker use unless told otherwise, with the specified number of
// stripes or ctxsync.DefaultStripes if stripes is not positive, and returns
// the number of stripes in use.
//
// Only the first call allocates, and the first use of the lock counts as such
// a call. The returned value is therefore the authoritative stripe count and
// need not equal stripes: a caller that requires a particular number must
// compare the result with what it asked for rather than assume it was
// honoured, since init order across packages is not generally controllable.
//
// Callers that need a stripe count of their own, or that must not share
// stripes with the rest of the process, should pass WithPrivateLock to the
// Store or Locker instead of configuring this one.
func InitProcessLock(stripes int) int {
	processLockOnce.Do(func() {
		if stripes <= 0 {
			stripes = ctxsync.DefaultStripes
		}
		processLock = ctxsync.NewKeyedMutex(stripes)
		processLockStripes = stripes
	})
	return processLockStripes
}

// LockOption selects the in-process locking used by a Store or Locker
// constructed by this package.
type LockOption func(*lockOptions)

type lockOptions struct {
	// locks is nil for the process-wide lock, which is resolved when the
	// Store or Locker is constructed so that InitProcessLock may run first.
	locks *ctxsync.KeyedMutex
}

// WithProcessLock selects the process-wide lock, shared with every other
// Store and Locker in this package that uses it, and initialized with
// ctxsync.DefaultStripes stripes if InitProcessLock has not been called by
// the time it is first used. This is the default.
func WithProcessLock() LockOption {
	return func(o *lockOptions) {
		o.locks = nil
	}
}

// WithPrivateLock selects a newly allocated KeyedMutex, with the specified
// number of stripes or ctxsync.DefaultStripes if stripes is not positive,
// used by the returned Store or Locker alone. Keys then cannot contend with
// those used elsewhere in the process, at the cost of whatever exclusion the
// shared lock was providing: see FromObjectFS and NewFileLocker, for which
// that cost differs.
func WithPrivateLock(stripes int) LockOption {
	return func(o *lockOptions) {
		o.locks = ctxsync.NewKeyedMutex(stripes)
	}
}

// resolveLock returns the KeyedMutex selected by opts, defaulting to the
// process-wide lock.
func resolveLock(opts []LockOption) *ctxsync.KeyedMutex {
	var o lockOptions
	for _, fn := range opts {
		fn(&o)
	}
	if o.locks != nil {
		return o.locks
	}
	InitProcessLock(ctxsync.DefaultStripes)
	return processLock
}
