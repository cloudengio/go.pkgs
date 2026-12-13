// Copyright 2026 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

// Package permfs wraps the file package's filesystem interfaces to enforce the
// file rules of a cloudeng.io/cmdutil/permissions configuration on every path
// that is accessed through them.
//
// Reading a path, including opening it, listing it, and its metadata, needs
// permissions.KindFileRead; writing needs permissions.KindFileWrite. A path
// that is not allowed gets an error wrapping permissions.ErrAccessDenied and
// fs.ErrPermission, and the wrapped filesystem's IsPermissionError reports it
// as a permission error.
//
// Rules are evaluated by permissions.Access, which resolves symbolic links for
// the "file" scheme. For other schemes, such as object stores, paths are
// matched as written, rooted and cleaned but not resolved; see WithLocal.
package permfs

import (
	"context"
	"errors"
	"io/fs"

	"cloudeng.io/cmdutil/permissions"
	"cloudeng.io/file"
)

// Option configures a wrapper.
type Option func(*checker)

// WithLocal states whether paths are local file system paths, which are
// resolved and made absolute before they are matched, or names in another
// namespace, such as object store keys, which are matched as written. NewFS
// determines it from the wrapped filesystem's scheme, and the other
// constructors default to true.
func WithLocal(local bool) Option {
	return func(c *checker) { c.local = local }
}

// checker evaluates requests for one filesystem.
type checker struct {
	access *permissions.Access
	local  bool // paths are local file system paths.
}

func (c checker) check(op, name string) error {
	req := permissions.FileRequest{Op: op, Path: name}
	if !c.local {
		return c.access.CheckPath(req)
	}
	return c.access.CheckFile(req)
}

func (c checker) read(name string) error  { return c.check(permissions.KindFileRead, name) }
func (c checker) write(name string) error { return c.check(permissions.KindFileWrite, name) }

// FS wraps a file.FS, checking read access to every path.
type FS struct {
	file.FS
	c checker
}

// NewFS returns a file.FS that allows the accesses that access allows to fs.
func NewFS(fs file.FS, access *permissions.Access, opts ...Option) *FS {
	c := checker{access: access, local: fs.Scheme() == "file"}
	for _, o := range opts {
		o(&c)
	}
	return &FS{FS: fs, c: c}
}

func newChecker(access *permissions.Access, opts []Option) checker {
	c := checker{access: access, local: true}
	for _, o := range opts {
		o(&c)
	}
	return c
}

// Open implements fs.FS.
func (f *FS) Open(name string) (fs.File, error) {
	if err := f.c.read(name); err != nil {
		return nil, err
	}
	return f.FS.Open(name)
}

// OpenCtx implements file.FS.
func (f *FS) OpenCtx(ctx context.Context, name string) (fs.File, error) {
	if err := f.c.read(name); err != nil {
		return nil, err
	}
	return f.FS.OpenCtx(ctx, name)
}

// Readlink implements file.FS.
func (f *FS) Readlink(ctx context.Context, name string) (string, error) {
	if err := f.c.read(name); err != nil {
		return "", err
	}
	return f.FS.Readlink(ctx, name)
}

// Stat implements file.FS.
func (f *FS) Stat(ctx context.Context, name string) (file.Info, error) {
	if err := f.c.read(name); err != nil {
		return file.Info{}, err
	}
	return f.FS.Stat(ctx, name)
}

// Lstat implements file.FS.
func (f *FS) Lstat(ctx context.Context, name string) (file.Info, error) {
	if err := f.c.read(name); err != nil {
		return file.Info{}, err
	}
	return f.FS.Lstat(ctx, name)
}

// XAttr implements file.FS.
func (f *FS) XAttr(ctx context.Context, name string, fi file.Info) (file.XAttr, error) {
	if err := f.c.read(name); err != nil {
		return file.XAttr{}, err
	}
	return f.FS.XAttr(ctx, name, fi)
}

// IsPermissionError implements file.FS, additionally reporting the errors
// returned for a path that the rules do not allow.
func (f *FS) IsPermissionError(err error) bool {
	return errors.Is(err, permissions.ErrAccessDenied) || f.FS.IsPermissionError(err)
}

// ReadFileFS wraps a file.ReadFileFS, checking read access to every path.
type ReadFileFS struct {
	fs file.ReadFileFS
	c  checker
}

// NewReadFileFS returns a file.ReadFileFS that allows the reads that access
// allows. Its paths are local file system paths.
func NewReadFileFS(fs file.ReadFileFS, access *permissions.Access, opts ...Option) *ReadFileFS {
	return &ReadFileFS{fs: fs, c: newChecker(access, opts)}
}

// ReadFile implements file.ReadFileFS.
func (r *ReadFileFS) ReadFile(name string) ([]byte, error) {
	if err := r.c.read(name); err != nil {
		return nil, err
	}
	return r.fs.ReadFile(name)
}

// ReadFileCtx implements file.ReadFileFS.
func (r *ReadFileFS) ReadFileCtx(ctx context.Context, name string) ([]byte, error) {
	if err := r.c.read(name); err != nil {
		return nil, err
	}
	return r.fs.ReadFileCtx(ctx, name)
}

// WriteFileFS wraps a file.WriteFileFS, checking write access to every path.
type WriteFileFS struct {
	fs file.WriteFileFS
	c  checker
}

// NewWriteFileFS returns a file.WriteFileFS that allows the writes that
// access allows. Its paths are local file system paths.
func NewWriteFileFS(fs file.WriteFileFS, access *permissions.Access, opts ...Option) *WriteFileFS {
	return &WriteFileFS{fs: fs, c: newChecker(access, opts)}
}

// WriteFile implements file.WriteFileFS.
func (w *WriteFileFS) WriteFile(name string, data []byte, perm fs.FileMode) error {
	if err := w.c.write(name); err != nil {
		return err
	}
	return w.fs.WriteFile(name, data, perm)
}

// WriteFileCtx implements file.WriteFileFS.
func (w *WriteFileFS) WriteFileCtx(ctx context.Context, name string, data []byte, perm fs.FileMode) error {
	if err := w.c.write(name); err != nil {
		return err
	}
	return w.fs.WriteFileCtx(ctx, name, data, perm)
}

// ReadWriteFileFS wraps a file.ReadWriteFileFS, checking read access for
// reads and write access for writes.
type ReadWriteFileFS struct {
	*ReadFileFS
	*WriteFileFS
}

// NewReadWriteFileFS returns a file.ReadWriteFileFS that allows the accesses
// that access allows. Its paths are local file system paths.
func NewReadWriteFileFS(fs file.ReadWriteFileFS, access *permissions.Access, opts ...Option) *ReadWriteFileFS {
	return &ReadWriteFileFS{
		ReadFileFS:  NewReadFileFS(fs, access, opts...),
		WriteFileFS: NewWriteFileFS(fs, access, opts...),
	}
}
