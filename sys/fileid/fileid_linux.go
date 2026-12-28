// Copyright 2026 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

//go:build linux

package fileid

import (
	"errors"
	"os"

	"golang.org/x/sys/unix"
)

const statxMask = unix.STATX_INO | unix.STATX_SIZE | unix.STATX_BTIME

func fromStatx(stx *unix.Statx_t) (ID, int64) {
	id := ID{
		Device: unix.Mkdev(stx.Dev_major, stx.Dev_minor),
		Inode:  stx.Ino,
	}
	if stx.Mask&unix.STATX_BTIME != 0 {
		id.Birth = stx.Btime.Sec*1e9 + int64(stx.Btime.Nsec)
	}
	return id, int64(stx.Size) //nolint:gosec // file sizes fit in an int64.
}

// statxUnavailable reports whether err shows that statx is not available,
// as on kernels older than 4.11 or under some seccomp policies.
func statxUnavailable(err error) bool {
	return errors.Is(err, unix.ENOSYS) || errors.Is(err, unix.EPERM)
}

func get(f *os.File) (ID, int64, error) {
	rc, err := f.SyscallConn()
	if err != nil {
		return ID{}, 0, err
	}
	var stx unix.Statx_t
	var serr error
	if err := rc.Control(func(fd uintptr) {
		serr = unix.Statx(int(fd), "", unix.AT_EMPTY_PATH|unix.AT_STATX_SYNC_AS_STAT, statxMask, &stx) //nolint:gosec // fd fits in an int.
	}); err != nil {
		return ID{}, 0, err
	}
	switch {
	case serr == nil:
		id, size := fromStatx(&stx)
		return id, size, nil
	case !statxUnavailable(serr):
		return ID{}, 0, &os.PathError{Op: "statx", Path: f.Name(), Err: serr}
	}
	fi, err := f.Stat()
	if err != nil {
		return ID{}, 0, err
	}
	return fromFileInfo(f.Name(), fi)
}

func stat(name string) (ID, int64, error) {
	var stx unix.Statx_t
	err := unix.Statx(unix.AT_FDCWD, name, unix.AT_STATX_SYNC_AS_STAT, statxMask, &stx)
	switch {
	case err == nil:
		id, size := fromStatx(&stx)
		return id, size, nil
	case !statxUnavailable(err):
		return ID{}, 0, &os.PathError{Op: "statx", Path: name, Err: err}
	}
	fi, err := os.Stat(name)
	if err != nil {
		return ID{}, 0, err
	}
	return fromFileInfo(name, fi)
}
