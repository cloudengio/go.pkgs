// Copyright 2026 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

//go:build unix

package fileid

import (
	"fmt"
	"os"
	"syscall"
)

// fromFileInfo returns the identity and size recorded in fi.
func fromFileInfo(name string, fi os.FileInfo) (ID, int64, error) {
	st, ok := fi.Sys().(*syscall.Stat_t)
	if !ok {
		return ID{}, 0, fmt.Errorf("%v: no inode available", name)
	}
	return ID{
		Device: uint64(st.Dev), //nolint:gosec,unconvert // Dev's type varies by platform; only equality matters.
		Inode:  uint64(st.Ino), //nolint:unconvert // Ino's type varies by platform.
		Birth:  birthTime(st),
	}, fi.Size(), nil
}
