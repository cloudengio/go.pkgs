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

// FileLockStripes is the number of lock files used by NewFileLocker. Keys are
// hashed to one of them, so two unrelated keys may share a lock file and
// serialize against each other; this bounds the number of lock files in a lock
// directory.
//
// It determines file names on disk and so must be agreed by every process
// locking over a given directory: two that disagree map the same key to
// different files and both acquire it, which is what [ScopeHost] rules out.
// Changing it is therefore an on-disk compatibility break, and every program
// over a directory must be built against the same version of this package.
//
// It is also the floor for the stripe count of a private in-process lock here
// (see WithPrivateLock): fewer stripes than this make keys with distinct lock
// files wait for each other, more add no false contention.
const FileLockStripes = 64

// lockDirPerm is the permission used for a lock directory created by
// NewFileLocker; the files within hold no data and exist only to be locked.
const lockDirPerm = 0700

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
// credential store or similar — needs in order to report [ScopeHost].
//
// No lock may be taken whilst another is held: keys are striped, so any two
// keys may map to one lock, and nesting deadlocks whether or not the keys are
// equal.
//
// The lock files provide the exclusion on their own, so no LockOption can
// weaken [ScopeHost]; opts only choose the in-process lock that keeps
// goroutines of this process from queueing on a file, which is faster under
// contention on one key. It is private by default, so keys here do not contend
// with equal keys used elsewhere in the process.
func NewFileLocker(dir string, opts ...LockOption) (Locker, error) {
	if err := os.MkdirAll(dir, lockDirPerm); err != nil {
		return nil, fmt.Errorf("objstore: file locker: %w", err)
	}
	return &fileLocker{
		dir:   dir,
		locks: resolveLock(opts, WithPrivateLock(FileLockStripes)),
	}, nil
}

// lockFile returns the path of the lock file for key.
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
