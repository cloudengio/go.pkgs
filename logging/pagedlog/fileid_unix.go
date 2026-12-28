// Copyright 2026 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

//go:build unix && !linux

package pagedlog

import (
	"fmt"
	"os"
	"syscall"
)

// identify returns the identity and size of f. The birth time is set on
// systems whose stat structure records it.
func identify(f *os.File) (fileID, int64, error) {
	fi, err := f.Stat()
	if err != nil {
		return fileID{}, 0, err
	}
	st, ok := fi.Sys().(*syscall.Stat_t)
	if !ok {
		return fileID{}, 0, fmt.Errorf("%v: no inode available", f.Name())
	}
	return fileID{
		dev:   uint64(st.Dev), //nolint:gosec,unconvert // Dev's type varies by platform; only equality matters.
		ino:   uint64(st.Ino), //nolint:unconvert // Ino's type varies by platform.
		btime: birthTime(st),
	}, fi.Size(), nil
}
