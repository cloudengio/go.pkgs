// Copyright 2026 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

//go:build unix && !darwin && !freebsd && !netbsd

package fileid

import "syscall"

// birthTime returns 0 since the stat structure does not record a birth
// time; on Linux, statx is used to obtain it instead.
func birthTime(*syscall.Stat_t) int64 {
	return 0
}
