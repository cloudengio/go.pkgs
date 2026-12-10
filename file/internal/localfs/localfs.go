// Copyright 2026 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

// Package localfs provides the local filesystem operations, including
// those that use advisory file locks, that are shared by
// cloudeng.io/file/localfs and cloudeng.io/file/objstore/localstore.
package localfs

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"time"

	"cloudeng.io/os/lockedfile"
)

// ReadFile reads name, holding a shared lock on it while doing so if
// locking is set.
func ReadFile(ctx context.Context, name string, locking bool) ([]byte, error) {
	if !locking {
		return os.ReadFile(name)
	}
	lf, err := LockFile(ctx, name, os.O_RDONLY, 0)
	if err != nil {
		return nil, err
	}
	data, err := io.ReadAll(lf)
	if cerr := lf.Close(); err == nil {
		err = cerr
	}
	return data, err
}

// WriteFile writes name, holding an exclusive lock on it while doing so if
// locking is set. The file is truncated only once the lock is held.
func WriteFile(ctx context.Context, name string, data []byte, perm fs.FileMode, locking bool) error {
	if !locking {
		return os.WriteFile(name, data, perm)
	}
	lf, err := LockFile(ctx, name, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, perm)
	if err != nil {
		return err
	}
	_, err = lf.Write(data)
	if cerr := lf.Close(); err == nil {
		err = cerr
	}
	return err
}

const (
	minLockPoll = time.Millisecond
	maxLockPoll = 50 * time.Millisecond
)

// LockFile opens and locks name, with a shared lock if flag is O_RDONLY
// and an exclusive lock otherwise. If ctx can be canceled it polls for the
// lock so that waiting can be abandoned, otherwise it blocks.
func LockFile(ctx context.Context, name string, flag int, perm fs.FileMode) (*lockedfile.File, error) {
	if ctx.Done() == nil {
		return lockedfile.OpenFile(name, flag, perm)
	}
	delay := minLockPoll
	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		lf, ok, err := lockedfile.TryOpenFile(name, flag, perm)
		if err != nil || ok {
			return lf, err
		}
		timer := time.NewTimer(delay)
		select {
		case <-ctx.Done():
			timer.Stop()
			return nil, ctx.Err()
		case <-timer.C:
		}
		delay = min(delay*2, maxLockPoll)
	}
}

// Remove removes name, first waiting for an exclusive lock on it if
// locking is set and it is a regular file that can be locked.
func Remove(ctx context.Context, name string, locking bool) error {
	if !locking {
		return os.Remove(name)
	}
	if info, err := os.Lstat(name); err != nil || !info.Mode().IsRegular() {
		return os.Remove(name)
	}
	lf, err := LockFile(ctx, name, os.O_RDWR, 0)
	if errors.Is(err, fs.ErrPermission) {
		return os.Remove(name) // not writable, so it cannot be locked.
	}
	if err != nil {
		return err
	}
	if runtime.GOOS == "windows" {
		if err := lf.Close(); err != nil {
			return err
		}
		return os.Remove(name)
	}
	err = os.Remove(name)
	if cerr := lf.Close(); err == nil {
		err = cerr
	}
	return err
}

// RemoveAll removes path and everything below it, locking each regular
// file as per Remove if locking is set. When locking, every regular file is
// removed via Remove, including those created while RemoveAll is running:
// directories are removed individually, deepest first, and any that are not
// empty because files were created in them concurrently are walked again,
// up to maxRemoveAllPasses times, after which an error is returned.
func RemoveAll(ctx context.Context, path string, locking bool) error {
	if !locking {
		return os.RemoveAll(path)
	}
	var err error
	for range maxRemoveAllPasses {
		var dirs []string
		if dirs, err = removeFiles(ctx, path); err != nil {
			return err
		}
		if err = removeDirs(dirs); err == nil {
			return nil
		}
	}
	return err
}

const maxRemoveAllPasses = 10

// removeFiles removes every file below path, using Remove with locking,
// and returns the directories below, and including, path in the order
// that they were visited.
func removeFiles(ctx context.Context, path string) ([]string, error) {
	var dirs []string
	err := filepath.WalkDir(path, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				return nil
			}
			return err
		}
		if d.IsDir() {
			dirs = append(dirs, p)
			return nil
		}
		if err := Remove(ctx, p, true); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		return nil
	})
	return dirs, err
}

// removeDirs removes dirs, which must be in the order visited by WalkDir,
// deepest first.
func removeDirs(dirs []string) error {
	for _, d := range slices.Backward(dirs) {
		if err := os.Remove(d); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	return nil
}

// Lock acquires an exclusive lock on the lock file name, creating it if
// necessary, and returns a function that releases the lock.
func Lock(ctx context.Context, name string) (func() error, error) {
	lf, err := LockFile(ctx, name, os.O_RDWR|os.O_CREATE, 0600)
	if err != nil {
		return nil, err
	}
	return lf.Close, nil
}

// ReplaceFile atomically replaces name with data by writing it to a
// temporary file in the same directory, creating that directory with
// dirPerm if necessary, and renaming the temporary file to name. Readers
// therefore never observe a partially written file. perm is applied to the
// file even if it already exists. The data is not synced to stable storage.
func ReplaceFile(name string, data []byte, perm, dirPerm fs.FileMode) error {
	dir := filepath.Dir(name)
	if err := os.MkdirAll(dir, dirPerm); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".tmp-*")
	if err != nil {
		return err
	}
	tmp := f.Name()
	_, err = f.Write(data)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Chmod(tmp, perm)
	}
	if err == nil {
		err = os.Rename(tmp, name)
	}
	if err != nil {
		_ = os.Remove(tmp)
	}
	return err
}
