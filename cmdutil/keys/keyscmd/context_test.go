// Copyright 2026 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

package keyscmd_test

import (
	"context"
	"testing"

	"cloudeng.io/cmdutil/keys/keyscmd"
	"cloudeng.io/file/localfs"
)

func TestKeychainFSContextAccessors(t *testing.T) {
	ctx := context.Background()

	if _, ok := keyscmd.ReadOnlyKeychainFSFromContext(ctx); ok {
		t.Fatal("expected no read-only keychain FS in empty context")
	}
	if _, ok := keyscmd.ReadWriteKeychainFSFromContext(ctx); ok {
		t.Fatal("expected no read/write keychain FS in empty context")
	}

	roFS := localfs.New()
	rwFS := localfs.New()

	ctx = keyscmd.ContextWithKeychainFS(ctx, roFS, rwFS)

	if got, ok := keyscmd.ReadOnlyKeychainFSFromContext(ctx); !ok || got != roFS {
		t.Fatalf("ReadOnlyKeychainFSFromContext = (%v, %v), want (%v, true)", got, ok, roFS)
	}
	if got, ok := keyscmd.ReadWriteKeychainFSFromContext(ctx); !ok || got != rwFS {
		t.Fatalf("ReadWriteKeychainFSFromContext = (%v, %v), want (%v, true)", got, ok, rwFS)
	}

	// Storing nil does not report ok.
	ctxNil := keyscmd.ContextWithReadOnlyKeychainFS(ctx, nil)
	if _, ok := keyscmd.ReadOnlyKeychainFSFromContext(ctxNil); ok {
		t.Fatal("expected ok=false when nil read-only FS is stored")
	}
	ctxNil = keyscmd.ContextWithReadWriteKeychainFS(ctx, nil)
	if _, ok := keyscmd.ReadWriteKeychainFSFromContext(ctxNil); ok {
		t.Fatal("expected ok=false when nil read/write FS is stored")
	}
}
