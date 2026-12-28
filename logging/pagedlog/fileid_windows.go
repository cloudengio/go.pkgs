// Copyright 2026 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

//go:build windows

package pagedlog

import (
	"os"
	"syscall"
)

// identify returns the file system identity (file index) and size of f.
func identify(f *os.File) (uint64, int64, error) {
	var d syscall.ByHandleFileInformation
	if err := syscall.GetFileInformationByHandle(syscall.Handle(f.Fd()), &d); err != nil {
		return 0, 0, &os.PathError{Op: "GetFileInformationByHandle", Path: f.Name(), Err: err}
	}
	id := uint64(d.FileIndexHigh)<<32 | uint64(d.FileIndexLow)
	size := int64(d.FileSizeHigh)<<32 | int64(d.FileSizeLow)
	return id, size, nil
}
