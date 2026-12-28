// Copyright 2026 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

//go:build !unix && !windows

package fileid

import (
	"errors"
	"os"
)

func get(*os.File) (ID, int64, error) {
	return ID{}, 0, errors.ErrUnsupported
}

func stat(string) (ID, int64, error) {
	return ID{}, 0, errors.ErrUnsupported
}
