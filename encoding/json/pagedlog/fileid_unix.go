// Copyright 2026 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

//go:build unix

package pagedlog

import (
	"fmt"
	"os"
	"syscall"
)

// identify returns the file system identity (inode) and size of f.
func identify(f *os.File) (uint64, int64, error) {
	fi, err := f.Stat()
	if err != nil {
		return 0, 0, err
	}
	st, ok := fi.Sys().(*syscall.Stat_t)
	if !ok {
		return 0, 0, fmt.Errorf("%v: no inode available", f.Name())
	}
	return uint64(st.Ino), fi.Size(), nil //nolint:unconvert // Ino's type varies by platform.
}
