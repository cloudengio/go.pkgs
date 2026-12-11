// Copyright 2026 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

package objstore

import (
	"context"
	"fmt"
	"hash/fnv"
	"os"
	"path/filepath"

	ilocalfs "cloudeng.io/file/internal/localfs"
	"cloudeng.io/sync/ctxsync"
)

// FileLockStripes is the number of lock files used by NewFileLocker, and the
// default number of in-process lock stripes when InitLocks is not called. Keys
// are hashed to a stripe, so two unrelated keys may share one and so serialize
// against each other; this bounds the number of lock files that accumulate in
// the lock directory to a constant.
const FileLockStripes = ctxsync.DefaultStripes

type fileLocker struct {
	dir   string
	locks *ctxsync.KeyedMutex
}

// NewFileLocker returns a Locker that provides mutual exclusion on keys using
// advisory file locks in dir, creating dir if necessary. Its Scope is
// [ScopeHost]: it excludes any client, in this or any other process on the
// same host, that uses a Locker over the same directory. It does not exclude
// clients on other hosts, even when dir is on a shared filesystem, since
// advisory file locking over network filesystems is not dependable.
//
// Keys need not be valid Store keys and are never used as path elements: each
// lock file is named from a hash of the key, so a key containing a path
// separator, or one longer than the filesystem permits, is handled like any
// other.
//
// This is the implementation that a Store whose underlying storage cannot
// make a read-modify-write sequence atomic — a Store over a keychain,
// credential store or similar — needs in order to report [ScopeHost]. Locks
// are not reentrant: locking the same key twice without releasing it, in one
// goroutine or in one process, deadlocks.
func NewFileLocker(dir string) (Locker, error) {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, fmt.Errorf("objstore: file locker: %w", err)
	}
	return &fileLocker{
		dir:   dir,
		locks: getLocks(),
	}, nil
}

// lockFile returns the path of the lock file for key. The hash and modulus
// match those used by ctxsync.KeyedMutex, so the in-process lock and the lock
// file for a key always belong to the same stripe.
func (l *fileLocker) lockFile(key string) string {
	h := fnv.New32a()
	_, _ = h.Write([]byte(key))
	return filepath.Join(l.dir, fmt.Sprintf("%02d.lock", h.Sum32()%FileLockStripes))
}

// Lock implements Locker. The returned unlock function ignores its context
// and always returns nil: a file lock is held until it is released and so
// cannot be lost while held.
func (l *fileLocker) Lock(ctx context.Context, key string) (func(context.Context) error, error) {
	unlockKey, err := l.locks.Lock(ctx, key)
	if err != nil {
		return nil, err
	}
	unlockFile, err := ilocalfs.Lock(ctx, l.lockFile(key))
	if err != nil {
		unlockKey()
		return nil, fmt.Errorf("objstore: lock %q: %w", key, err)
	}
	return func(context.Context) error {
		// The lock file holds no data and closing it releases the lock even
		// if Close reports an error (the descriptor is always closed), so the
		// error is not reported: doing so would make a modification that has
		// already been made appear to have failed.
		_ = unlockFile()
		unlockKey()
		return nil
	}, nil
}
