// Copyright 2023 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

package objstore

import (
	"context"
	"io/fs"
)

// ObjectFS represents a writeable object store. It is intended to be backed
// by cloud or local filesystems. The permissions may be ignored by some
// implementations.
//
// ObjectFS makes no guarantees regarding concurrent access: operations need
// not be atomic, a concurrent Get may observe a partially written object and
// concurrent Puts may interleave. Use Store when such guarantees are
// required.
type ObjectFS interface {
	Get(ctx context.Context, path string) ([]byte, error)
	Put(ctx context.Context, path string, perm fs.FileMode, data []byte) error
	EnsurePrefix(ctx context.Context, path string, perm fs.FileMode) error
	Delete(ctx context.Context, path string) error
	// DeleteAll deletes all objects with the specified prefix.
	DeleteAll(ctx context.Context, prefix string) error
}
