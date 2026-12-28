// Copyright 2026 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

//go:build windows

package pagedlog

import (
	"os"
	"syscall"
)

// identify returns the identity of f, its volume serial number, file index
// and creation time, and its size. NTFS may give a new file the creation
// time of a recently deleted or renamed file of the same name (file system
// tunneling), but its file index includes a sequence number that differs.
func identify(f *os.File) (fileID, int64, error) {
	var d syscall.ByHandleFileInformation
	if err := syscall.GetFileInformationByHandle(syscall.Handle(f.Fd()), &d); err != nil {
		return fileID{}, 0, &os.PathError{Op: "GetFileInformationByHandle", Path: f.Name(), Err: err}
	}
	id := fileID{
		dev:   uint64(d.VolumeSerialNumber),
		ino:   uint64(d.FileIndexHigh)<<32 | uint64(d.FileIndexLow),
		btime: d.CreationTime.Nanoseconds(),
	}
	size := int64(d.FileSizeHigh)<<32 | int64(d.FileSizeLow)
	return id, size, nil
}
