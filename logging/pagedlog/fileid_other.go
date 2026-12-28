// Copyright 2026 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

//go:build !unix && !windows

package pagedlog

import (
	"errors"
	"os"
)

func identify(*os.File) (fileID, int64, error) {
	return fileID{}, 0, errors.ErrUnsupported
}
