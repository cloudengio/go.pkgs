// Copyright 2026 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

//go:build darwin || freebsd || netbsd

package fileid

import "syscall"

func birthTime(st *syscall.Stat_t) int64 {
	return st.Birthtimespec.Nano()
}
