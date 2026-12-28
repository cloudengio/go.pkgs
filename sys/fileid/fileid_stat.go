// Copyright 2026 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

//go:build unix && !linux

package fileid

import "os"

func get(f *os.File) (ID, int64, error) {
	fi, err := f.Stat()
	if err != nil {
		return ID{}, 0, err
	}
	return fromFileInfo(f.Name(), fi)
}

func stat(name string) (ID, int64, error) {
	fi, err := os.Stat(name)
	if err != nil {
		return ID{}, 0, err
	}
	return fromFileInfo(name, fi)
}
