// Copyright 2026 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

package keyscmd

import (
	"context"

	"cloudeng.io/file"
)

type readOnlyKeychainFSKey struct{}
type readWriteKeychainFSKey struct{}

// ContextWithReadOnlyKeychainFS returns a new context carrying the provided
// read-only keychain filesystem. Platform or provider specific packages
// (e.g. cloudeng.io/macos/cmdutils, cloudeng.io/aws/cmdutils) store their
// keychain filesystems using this function so that commands can retrieve
// them without depending on the specific backend.
func ContextWithReadOnlyKeychainFS(ctx context.Context, fs file.ReadFileFS) context.Context {
	return context.WithValue(ctx, readOnlyKeychainFSKey{}, fs)
}

// ReadOnlyKeychainFSFromContext returns the read-only keychain filesystem
// stored in ctx, if any.
func ReadOnlyKeychainFSFromContext(ctx context.Context) (file.ReadFileFS, bool) {
	fs, ok := ctx.Value(readOnlyKeychainFSKey{}).(file.ReadFileFS)
	return fs, ok && fs != nil
}

// ContextWithReadWriteKeychainFS returns a new context carrying the provided
// read/write keychain filesystem.
func ContextWithReadWriteKeychainFS(ctx context.Context, fs file.ReadWriteFileFS) context.Context {
	return context.WithValue(ctx, readWriteKeychainFSKey{}, fs)
}

// ReadWriteKeychainFSFromContext returns the read/write keychain filesystem
// stored in ctx, if any.
func ReadWriteKeychainFSFromContext(ctx context.Context) (file.ReadWriteFileFS, bool) {
	fs, ok := ctx.Value(readWriteKeychainFSKey{}).(file.ReadWriteFileFS)
	return fs, ok && fs != nil
}

// ContextWithKeychainFS is a convenience function that stores ro and rw
// as the read-only and read/write keychain filesystems respectively.
func ContextWithKeychainFS(ctx context.Context, ro file.ReadFileFS, rw file.ReadWriteFileFS) context.Context {
	ctx = ContextWithReadOnlyKeychainFS(ctx, ro)
	return ContextWithReadWriteKeychainFS(ctx, rw)
}
