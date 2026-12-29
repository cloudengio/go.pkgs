// Copyright 2018 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package lockedfile

import (
	"fmt"
	"os"
	"sync"
)

// A Mutex provides mutual exclusion within and across processes by locking a
// well-known file. Such a file generally guards some other part of the
// filesystem: for example, a Mutex file in a directory might guard access to
// the entire tree rooted in that directory.
//
// Mutex does not implement sync.Locker: unlike a sync.Mutex, a lockedfile.Mutex
// can fail to lock (e.g. if there is a permission error in the filesystem).
//
// Like a sync.Mutex, a Mutex may be included as a field of a larger struct but
// must not be copied after first use. The Path field must be set before first
// use and must not be change thereafter.
type Mutex struct {
	Path string     // The path to the well-known lock file. Must be non-empty.
	mu   sync.Mutex // A redundant mutex. The race detector doesn't know about file locking, so in tests we may need to lock something that it understands.
}

// MutexAt returns a new Mutex with Path set to the given non-empty path.
func MutexAt(path string) *Mutex {
	if path == "" {
		panic("lockedfile.MutexAt: path must be non-empty")
	}
	return &Mutex{Path: path}
}

func (mu *Mutex) String() string {
	return fmt.Sprintf("lockedfile.Mutex(%s)", mu.Path)
}

// Lock attempts to lock the Mutex.
//
// If successful, Lock returns a non-nil unlock function: it is provided as a
// return-value instead of a separate method to remind the caller to check the
// accompanying error. (See https://golang.org/issue/20803.)
func (mu *Mutex) Lock() (unlock func(), err error) {
	if mu.Path == "" {
		panic("lockedfile.Mutex: missing Path during Lock")
	}

	// We could use either O_RDWR or O_WRONLY here. If we choose O_RDWR and the
	// file at mu.Path is write-only, the call to OpenFile will fail with a
	// permission error. That's actually what we want: if we add an RLock method
	// in the future, it should call OpenFile with O_RDONLY and will require the
	// files must be readable, so we should not let the caller make any
	// assumptions about Mutex working with write-only files.
	f, err := OpenFile(mu.Path, os.O_RDWR|os.O_CREATE, 0666)
	if err != nil {
		return nil, err
	}
	mu.mu.Lock()

	return func() {
		mu.mu.Unlock()
		f.Close()
	}, nil
}

// TryLock is like Lock but, instead of blocking, returns ok=false (with a nil
// error and a nil unlock) if the Mutex is already locked by another process.
//
// This makes a Mutex suitable for single-instance enforcement: the lock is held
// until unlock is called or the process exits (including on crash), so it never
// goes stale.
func (mu *Mutex) TryLock() (unlock func(), ok bool, err error) {
	if mu.Path == "" {
		panic("lockedfile.Mutex: missing Path during TryLock")
	}
	return mu.tryFileLock(os.O_RDWR|os.O_CREATE, 0666)
}

// TryRLock is like RLock but, instead of blocking, returns a nil unlock, false,
// and a nil error when the lock would block, including when another goroutine
// holds mu, since readers using the same Mutex exclude each other. The lock
// file must already exist, otherwise an error satisfying os.IsNotExist is
// returned: use TryRLockCreate to create it.
//
// On Plan 9 there are no shared locks: a read lock is exclusive, so TryRLock
// fails whenever the file is locked at all, and it sets the file's exclusive
// mode bit.
func (mu *Mutex) TryRLock() (unlock func(), ok bool, err error) {
	if mu.Path == "" {
		panic("lockedfile.Mutex: missing Path during TryRLock")
	}
	return mu.tryFileLock(os.O_RDONLY, 0444)
}

// TryRLockCreate is like TryRLock but creates the lock file if it does not
// exist.
func (mu *Mutex) TryRLockCreate() (unlock func(), ok bool, err error) {
	if mu.Path == "" {
		panic("lockedfile.Mutex: missing Path during TryRLockCreate")
	}
	unlock, ok, err = mu.tryFileLock(os.O_RDONLY, 0444)
	if err == nil || !os.IsNotExist(err) {
		return unlock, ok, err
	}
	// Creating the file does not lock it, so this does not block.
	f, err := os.OpenFile(mu.Path, os.O_RDWR|os.O_CREATE, 0666)
	if err != nil {
		return nil, false, err
	}
	if err := f.Close(); err != nil {
		return nil, false, err
	}
	return mu.tryFileLock(os.O_RDONLY, 0444)
}

func (mu *Mutex) tryFileLock(flag int, perm os.FileMode) (func(), bool, error) {
	// Use sync.Mutex.TryLock, rather than the blocking Lock that Lock and RLock
	// use, to keep this non-blocking when another goroutine holds mu.
	if !mu.mu.TryLock() {
		return nil, false, nil
	}
	f, ok, err := TryOpenFile(mu.Path, flag, perm)
	if err != nil || !ok {
		mu.mu.Unlock()
		return nil, ok, err
	}

	return func() {
		mu.mu.Unlock()
		f.Close()
	}, true, nil
}

// RLock attempts to lock the Mutex for read-only access.
func (mu *Mutex) RLock() (unlock func(), err error) {
	if mu.Path == "" {
		panic("lockedfile.Mutex: missing Path during RLock")
	}
	f, err := OpenFile(mu.Path, os.O_RDONLY, 0444)
	if err != nil {
		return nil, err
	}
	mu.mu.Lock()

	return func() {
		mu.mu.Unlock()
		f.Close()
	}, nil
}

// RLockCreate attempts to lock the Mutex for read-only access but
// will create the lock file if one does not already exist.
func (mu *Mutex) RLockCreate() (unlock func(), err error) {
	if mu.Path == "" {
		panic("lockedfile.Mutex: missing Path during RLockCreate")
	}
	f, err := OpenFile(mu.Path, os.O_RDONLY, 0444)
	if err != nil {
		if !os.IsNotExist(err) {
			return nil, err
		}
		nf, nerr := OpenFile(mu.Path, os.O_RDWR|os.O_CREATE, 0666)
		if nerr != nil {
			return nil, err
		}
		nf.Close()
		f, err = OpenFile(mu.Path, os.O_RDONLY, 0444)
		if err != nil {
			return nil, err
		}
	}
	mu.mu.Lock()

	return func() {
		mu.mu.Unlock()
		f.Close()
	}, nil
}
