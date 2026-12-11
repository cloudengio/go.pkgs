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
// uses unless told otherwise, with the specified number of stripes or
// ctxsync.DefaultStripes if stripes is not positive, and returns the number of
// stripes in use.
//
// NewFileLocker does not use it by default, since for that Locker the file
// locks provide the exclusion and the KeyedMutex is only an optimization that
// has nothing to gain from being shared; WithProcessLock selects it there.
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
	// locks is nil if no option named a lock, in which case the constructor's
	// own default is used. It is a function so that nothing is allocated for
	// an option that a later one overrides, and so that the process-wide lock
	// is resolved when the Store or Locker is constructed rather than when the
	// option is created, leaving InitProcessLock free to run first.
	locks func() *ctxsync.KeyedMutex
}

// WithProcessLock selects the process-wide lock, shared with every other
// Store and Locker in this package that uses it, and initialized with
// ctxsync.DefaultStripes stripes if InitProcessLock has not been called by
// the time it is first used. It is the default for FromObjectFS, where the
// lock is the exclusion and sharing it is what makes that exclusion cover the
// process; it is not the default for NewFileLocker, see WithPrivateLock.
func WithProcessLock() LockOption {
	return func(o *lockOptions) {
		o.locks = func() *ctxsync.KeyedMutex {
			InitProcessLock(ctxsync.DefaultStripes)
			return processLock
		}
	}
}

// WithPrivateLock selects a newly allocated KeyedMutex, with the specified
// number of stripes or ctxsync.DefaultStripes if stripes is not positive,
// used by the returned Store or Locker alone. Keys then cannot contend with
// those used elsewhere in the process, at the cost of whatever exclusion the
// shared lock was providing: see FromObjectFS and NewFileLocker, for which
// that cost differs. It is the default for NewFileLocker, with
// FileLockStripes stripes.
//
// A stripe count below that of whatever provides the exclusion serializes
// keys that need not be: for NewFileLocker, fewer stripes than
// FileLockStripes make keys with distinct lock files wait for each other, so
// a count there should be FileLockStripes or more.
func WithPrivateLock(stripes int) LockOption {
	return func(o *lockOptions) {
		o.locks = func() *ctxsync.KeyedMutex {
			return ctxsync.NewKeyedMutex(stripes)
		}
	}
}

// resolveLock returns the KeyedMutex selected by opts, or the one dflt selects
// if opts name none.
func resolveLock(opts []LockOption, dflt LockOption) *ctxsync.KeyedMutex {
	var o lockOptions
	for _, fn := range opts {
		fn(&o)
	}
	if o.locks == nil {
		dflt(&o)
	}
	return o.locks()
}
