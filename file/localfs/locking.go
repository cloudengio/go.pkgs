// Copyright 2026 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

package localfs

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"cloudeng.io/os/lockedfile"
)

func (f *T) readFile(ctx context.Context, name string) ([]byte, error) {
	if !f.opts.fileLocking {
		return os.ReadFile(name)
	}
	lf, err := lockFile(ctx, name, os.O_RDONLY, 0)
	if err != nil {
		return nil, err
	}
	data, err := io.ReadAll(lf)
	if cerr := lf.Close(); err == nil {
		err = cerr
	}
	return data, err
}

func (f *T) writeFile(ctx context.Context, name string, data []byte, perm fs.FileMode) error {
	if !f.opts.fileLocking {
		return os.WriteFile(name, data, perm)
	}
	lf, err := lockFile(ctx, name, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, perm)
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

// lockFile opens and locks name. If ctx can be cancelled it polls for the
// lock so that waiting can be abandoned, otherwise it blocks.
func lockFile(ctx context.Context, name string, flag int, perm fs.FileMode) (*lockedfile.File, error) {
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

func (f *T) remove(ctx context.Context, name string) error {
	if !f.opts.deleteLocking {
		return os.Remove(name)
	}
	if info, err := os.Lstat(name); err != nil || !info.Mode().IsRegular() {
		return os.Remove(name)
	}
	lf, err := lockFile(ctx, name, os.O_RDWR, 0)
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

func (f *T) removeAll(ctx context.Context, path string) error {
	if !f.opts.deleteLocking {
		return os.RemoveAll(path)
	}
	err := filepath.WalkDir(path, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				return nil
			}
			return err
		}
		if !d.Type().IsRegular() {
			return nil
		}
		if err := f.remove(ctx, p); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		return nil
	})
	if err != nil {
		return err
	}
	return os.RemoveAll(path)
}
