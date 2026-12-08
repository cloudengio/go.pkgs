// Copyright 2026 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

package keyscmd_test

import (
	"context"
	"errors"
	"testing"

	"cloudeng.io/cmdutil/keys/keyscmd"
	"cloudeng.io/cmdutil/registry"
	"cloudeng.io/file"
	"cloudeng.io/file/localfs"
)

func TestKeychainRegistry(t *testing.T) {
	ctx := context.Background()
	reg := &keyscmd.KeychainRegistry{}

	if _, err := keyscmd.NewKeychainFromRegistry(ctx, nil, "file"); err == nil {
		t.Fatal("expected error for nil registry")
	}

	if _, err := keyscmd.NewKeychainFromRegistry(ctx, reg, "missing"); !errors.Is(err, registry.ErrUnknownKey) {
		t.Fatalf("expected ErrUnknownKey, got: %v", err)
	}

	var gotArgs []any
	reg.Register("file", func(_ context.Context, args ...any) (file.ReadWriteFileFS, error) {
		gotArgs = args
		return localfs.New(), nil
	})

	fs, err := keyscmd.NewKeychainFromRegistry(ctx, reg, "file", "arg1", true)
	if err != nil {
		t.Fatalf("NewKeychainFromRegistry failed: %v", err)
	}
	if fs == nil {
		t.Fatal("expected non-nil ReadWriteFileFS")
	}
	if len(gotArgs) != 2 || gotArgs[0] != "arg1" || gotArgs[1] != true {
		t.Fatalf("unexpected args passed to factory: %#v", gotArgs)
	}

	clone := keyscmd.DefaultKeychainRegistry()
	clone.Register("custom", func(context.Context, ...any) (file.ReadWriteFileFS, error) {
		return localfs.New(), nil
	})
	if _, err := keyscmd.NewKeychain(ctx, "custom"); !errors.Is(err, registry.ErrUnknownKey) {
		t.Fatalf("modifying DefaultKeychainRegistry clone should not mutate built-in registry, got: %v", err)
	}
}
