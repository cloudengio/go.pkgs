// Copyright 2026 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

//go:build windows

package fileid

import (
	"os"
	"syscall"
)

func fromHandle(name string, h syscall.Handle) (ID, int64, error) {
	var d syscall.ByHandleFileInformation
	if err := syscall.GetFileInformationByHandle(h, &d); err != nil {
		return ID{}, 0, &os.PathError{Op: "GetFileInformationByHandle", Path: name, Err: err}
	}
	id := ID{
		Device: uint64(d.VolumeSerialNumber),
		Inode:  uint64(d.FileIndexHigh)<<32 | uint64(d.FileIndexLow),
		Birth:  d.CreationTime.Nanoseconds(),
	}
	size := int64(d.FileSizeHigh)<<32 | int64(d.FileSizeLow)
	return id, size, nil
}

func get(f *os.File) (ID, int64, error) {
	rc, err := f.SyscallConn()
	if err != nil {
		return ID{}, 0, err
	}
	var (
		id   ID
		size int64
		herr error
	)
	if err := rc.Control(func(fd uintptr) {
		id, size, herr = fromHandle(f.Name(), syscall.Handle(fd))
	}); err != nil {
		return ID{}, 0, err
	}
	return id, size, herr
}

func stat(name string) (ID, int64, error) {
	p, err := syscall.UTF16PtrFromString(name)
	if err != nil {
		return ID{}, 0, &os.PathError{Op: "open", Path: name, Err: err}
	}
	// An access mode of zero allows the file's attributes to be queried,
	// and FILE_FLAG_BACKUP_SEMANTICS allows directories to be opened.
	h, err := syscall.CreateFile(p, 0,
		syscall.FILE_SHARE_READ|syscall.FILE_SHARE_WRITE|syscall.FILE_SHARE_DELETE,
		nil, syscall.OPEN_EXISTING, syscall.FILE_FLAG_BACKUP_SEMANTICS, 0)
	if err != nil {
		return ID{}, 0, &os.PathError{Op: "open", Path: name, Err: err}
	}
	defer syscall.CloseHandle(h) //nolint:errcheck // read-only handle.
	return fromHandle(name, h)
}
