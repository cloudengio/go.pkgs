// Copyright 2026 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

package localfs

import (
	"context"
	"io/fs"

	ilocalfs "cloudeng.io/file/internal/localfs"
)

func (f *T) readFile(ctx context.Context, name string) ([]byte, error) {
	return ilocalfs.ReadFile(ctx, stripFileScheme(name), f.opts.fileLocking)
}

func (f *T) writeFile(ctx context.Context, name string, data []byte, perm fs.FileMode) error {
	return ilocalfs.WriteFile(ctx, stripFileScheme(name), data, perm, f.opts.fileLocking)
}

func (f *T) remove(ctx context.Context, name string) error {
	return ilocalfs.Remove(ctx, stripFileScheme(name), f.opts.deleteLocking)
}

func (f *T) removeAll(ctx context.Context, path string) error {
	return ilocalfs.RemoveAll(ctx, stripFileScheme(path), f.opts.deleteLocking)
}
