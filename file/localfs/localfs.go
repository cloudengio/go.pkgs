// Copyright 2023 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

package localfs

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"cloudeng.io/file"
	"cloudeng.io/path/cloudpath"
)

var localMatchers = cloudpath.MatcherSpec{
	cloudpath.WindowsMatcher,
	cloudpath.UnixMatcher,
}

// stripFileScheme returns the local path named by a file:// URI. Only URIs
// for this machine, with no host or the host localhost, are stripped: one
// naming another host is returned unchanged, so that using it fails rather
// than silently operating on the same path here.
func stripFileScheme(path string) string {
	if !strings.HasPrefix(path, "file://") {
		return path
	}
	m := localMatchers.Match(path)
	if len(m.Matched) == 0 || (m.Host != "" && !strings.EqualFold(m.Host, "localhost")) {
		return path
	}
	return m.Path
}

// T represents the local filesystem. It implements file.FS,
// objstore.ObjectFS and filewalk.FS.
type T struct {
	opts options
}

type Option func(o *options)

type options struct {
	scannerOpenWait time.Duration
	scannerPrefetch int
	fileLocking     bool
	deleteLocking   bool
}

// WithFileLocking makes ReadFile, ReadFileCtx, WriteFile, WriteFileCtx, Get
// and Put (the objstore.ObjectFS reads and writes) hold an advisory lock on the file for the duration of the call, so
// that a write excludes all other locked readers and writers, and reads
// exclude writers but not each other. The lock is taken with the same
// mechanism as cloudeng.io/os/lockedfile and so also excludes other
// processes that use it. Writes truncate the file only once the lock is held.
// The Ctx variants stop waiting for a lock, and return the context's error,
// when the context is done. Open and OpenCtx are not locked, and Delete and
// DeleteAll are locked only with WithDeleteLocking. Locking is advisory, so
// clients that do not lock are not excluded.
func WithFileLocking() Option {
	return func(o *options) {
		o.fileLocking = true
	}
}

// WithDeleteLocking makes Delete wait for exclusive access to a regular file
// before removing it, and DeleteAll do so for every regular file below the
// path. Directories, symbolic links and files that cannot be opened for
// writing (and so cannot be locked) are removed without locking. A client
// that was already waiting for the lock of a file when it is removed
// proceeds to operate on the removed file. As with WithFileLocking, the lock
// is held only on Unix systems while the file is removed, and is released
// just before on Windows, which cannot remove an open file. The Ctx
// variants stop waiting when the context is done.
func WithDeleteLocking() Option {
	return func(o *options) {
		o.deleteLocking = true
	}
}

// WithScannerOpenWait configures the amount of time to wait for the scanner
// to open a file before timing out. If zero then no timeout is applied
// and open is called directly.
func WithScannerOpenWait(d time.Duration) Option {
	return func(o *options) {
		o.scannerOpenWait = d
	}
}

// DefaultPrefetch is the default number of entries that must be read from a
// directory before the remainder is prefetched.
const DefaultPrefetch = 2000

// WithPrefetch configures scanners to read the remainder of a directory in the
// background, overlapping IO with the processing of each batch of entries,
// once at least minEntries entries have been read from it and more remain.
// Small directories are thus read synchronously. The default is
// DefaultPrefetch, a value of zero or less disables prefetching.
func WithPrefetch(minEntries int) Option {
	return func(o *options) {
		o.scannerPrefetch = minEntries
	}
}

// New returns an instance of file.FS that provides access to the
// local filesystem.
func New(opts ...Option) *T {
	t := &T{opts: options{scannerPrefetch: DefaultPrefetch}}
	for _, fn := range opts {
		fn(&t.opts)
	}
	return t
}

func (f *T) Open(name string) (fs.File, error) {
	return os.Open(stripFileScheme(name))
}

func (f *T) Scheme() string {
	return "file"
}

func (f *T) OpenCtx(_ context.Context, name string) (fs.File, error) {
	return os.Open(stripFileScheme(name))
}

func (f *T) Readlink(_ context.Context, path string) (string, error) {
	return os.Readlink(stripFileScheme(path))
}

func (f *T) ReadFile(name string) ([]byte, error) {
	return f.readFile(context.Background(), name)
}

func (f *T) ReadFileCtx(ctx context.Context, name string) ([]byte, error) {
	return f.readFile(ctx, name)
}

func (f *T) WriteFile(name string, data []byte, perm fs.FileMode) error {
	return f.writeFile(context.Background(), name, data, perm)
}

func (f *T) WriteFileCtx(ctx context.Context, name string, data []byte, perm fs.FileMode) error {
	return f.writeFile(ctx, name, data, perm)
}

func (f *T) Stat(_ context.Context, path string) (file.Info, error) {
	info, err := os.Stat(stripFileScheme(path))
	if err != nil {
		return file.Info{}, err
	}
	return file.NewInfoFromFileInfo(info), nil
}

func (f *T) Lstat(_ context.Context, path string) (file.Info, error) {
	path = stripFileScheme(path)
	info, err := os.Lstat(path)
	if err != nil {
		return file.Info{}, err
	}
	if info.Mode()&os.ModeSymlink == os.ModeSymlink {
		return symlinkInfo(path, info)
	}
	return file.NewInfoFromFileInfo(info), nil
}

func (f *T) Join(components ...string) string {
	if len(components) > 0 && strings.HasPrefix(components[0], "file://") {
		c := slices.Clone(components)
		c[0] = stripFileScheme(c[0])
		return filepath.Join(c...)
	}
	return filepath.Join(components...)
}

func (f *T) Base(path string) string {
	return filepath.Base(stripFileScheme(path))
}

func (f *T) IsPermissionError(err error) bool {
	return os.IsPermission(err)
}

func (f *T) IsNotExist(err error) bool {
	return errors.Is(err, os.ErrNotExist)
}

func (f *T) XAttr(_ context.Context, name string, info file.Info) (file.XAttr, error) {
	return xAttr(stripFileScheme(name), info)
}

func (f *T) SysXAttr(existing any, merge file.XAttr) any {
	return mergeXAttr(existing, merge)
}

func (f *T) Put(ctx context.Context, path string, perm fs.FileMode, data []byte) error {
	return f.writeFile(ctx, path, data, perm)
}

func (f *T) Get(ctx context.Context, path string) ([]byte, error) {
	return f.readFile(ctx, path)
}

func (f *T) Delete(ctx context.Context, path string) error {
	return f.remove(ctx, path)
}

func (f *T) DeleteAll(ctx context.Context, path string) error {
	return f.removeAll(ctx, path)
}

func (f *T) EnsurePrefix(_ context.Context, path string, perm fs.FileMode) error {
	return os.MkdirAll(stripFileScheme(path), perm)
}

// R represents a local filesystem tree that is rooted at a specified directory.
type R struct {
	root string
	*T
}

// NewRoot returns an instance of file.FS that provides access to the
// local filesystem tree rooted at the specified directory.
func NewRoot(root string, opts ...Option) *R {
	r := &R{root: stripFileScheme(root)}
	r.T = New(opts...)
	return r
}

// join returns name, which is relative to the root, as a path. A file://
// URI is taken to be relative to the root as well, as file:///sub/x is, and so
// has any Windows drive, as in file:///c:/sub/x, dropped.
func (f *R) join(name string) string {
	p := stripFileScheme(name)
	if p != name && len(p) >= 2 && p[1] == ':' && (p[0]|0x20 >= 'a' && p[0]|0x20 <= 'z') {
		p = p[2:]
	}
	return filepath.Join(f.root, p)
}

func (f *R) Open(name string) (fs.File, error) {
	return f.T.Open(f.join(name))
}

func (f *R) Scheme() string {
	return "file"
}

func (f *R) OpenCtx(ctx context.Context, name string) (fs.File, error) {
	return f.T.OpenCtx(ctx, f.join(name))
}

func (f *R) Readlink(ctx context.Context, path string) (string, error) {
	return f.T.Readlink(ctx, f.join(path))
}

func (f *R) ReadFile(name string) ([]byte, error) {
	return f.T.ReadFile(f.join(name))
}

func (f *R) ReadFileCtx(ctx context.Context, name string) ([]byte, error) {
	return f.T.ReadFileCtx(ctx, f.join(name))
}

func (f *R) WriteFile(name string, data []byte, perm fs.FileMode) error {
	return f.T.WriteFile(f.join(name), data, perm)
}

func (f *R) WriteFileCtx(ctx context.Context, name string, data []byte, perm fs.FileMode) error {
	return f.T.WriteFileCtx(ctx, f.join(name), data, perm)
}

func (f *R) Stat(ctx context.Context, path string) (file.Info, error) {
	return f.T.Stat(ctx, f.join(path))
}

func (f *R) Lstat(ctx context.Context, path string) (file.Info, error) {
	return f.T.Lstat(ctx, f.join(path))
}

func (f *R) Join(components ...string) string {
	return f.T.Join(components...)
}

func (f *R) Base(path string) string {
	return f.T.Base(path)
}

func (f *R) IsPermissionError(err error) bool {
	return f.T.IsPermissionError(err)
}

func (f *R) IsNotExist(err error) bool {
	return f.T.IsNotExist(err)
}

func (f *R) XAttr(ctx context.Context, name string, info file.Info) (file.XAttr, error) {
	return f.T.XAttr(ctx, f.join(name), info)
}

func (f *R) SysXAttr(existing any, merge file.XAttr) any {
	return f.T.SysXAttr(existing, merge)
}

func (f *R) Put(ctx context.Context, path string, perm fs.FileMode, data []byte) error {
	return f.T.Put(ctx, f.join(path), perm, data)
}

func (f *R) Get(ctx context.Context, path string) ([]byte, error) {
	return f.T.Get(ctx, f.join(path))
}

func (f *R) Delete(ctx context.Context, path string) error {
	return f.T.Delete(ctx, f.join(path))
}

func (f *R) DeleteAll(ctx context.Context, path string) error {
	return f.T.DeleteAll(ctx, f.join(path))
}

func (f *R) EnsurePrefix(ctx context.Context, path string, perm fs.FileMode) error {
	return f.T.EnsurePrefix(ctx, f.join(path), perm)
}

// AnonymousReadFile is a wrapper around an io.Reader that implements
// the ReadFileFS interface by reading from the underlying reader and
// ignoring the file name passed to ReadFile or ReadFileCtx. It's useful
// for wrapping os.Stdin for example.
type AnonymousReadFile struct {
	io.Reader
}

func (arf AnonymousReadFile) ReadFile(_ string) ([]byte, error) {
	return io.ReadAll(arf.Reader)
}

func (arf AnonymousReadFile) ReadFileCtx(_ context.Context, _ string) ([]byte, error) {
	return arf.ReadFile("")
}

// AnonymousWriteFile is a wrapper around an io.Writer that implements
// the WriteFileFS interface by writing to the underlying writer and
// ignoring the file name passed to WriteFile or WriteFileCtx. It's useful
// for wrapping os.Stdout for example.
type AnonymousWriteFile struct {
	io.Writer
}

func (awf AnonymousWriteFile) WriteFile(_ string, data []byte, _ fs.FileMode) error {
	_, err := awf.Write(data)
	return err
}

func (awf AnonymousWriteFile) WriteFileCtx(_ context.Context, _ string, data []byte, _ fs.FileMode) error {
	return awf.WriteFile("", data, 0)
}
