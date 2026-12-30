// Copyright 2026 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

package keyscmd

import (
	"context"
	"fmt"

	"cloudeng.io/cmdutil/registry"
	"cloudeng.io/file"
)

// KeychainRegistry is a registry of factories that create keychain instances
// (as file.ReadWriteFileFS) keyed by backend name (e.g. "macos", "linux",
// "file").
type KeychainRegistry = registry.T[file.ReadWriteFileFS]

// KeychainFactory constructs a keychain instance (as file.ReadWriteFileFS)
// from optional configuration or flag arguments passed via args.
type KeychainFactory = registry.New[file.ReadWriteFileFS]

var defaultKeychainRegistry = &KeychainRegistry{}

// DefaultKeychainRegistry returns a clone of the built-in keychain registry.
func DefaultKeychainRegistry() *KeychainRegistry {
	return defaultKeychainRegistry.Clone()
}

// RegisterKeychain registers a keychain factory under key in the built-in
// keychain registry, replacing any factory already registered for key.
func RegisterKeychain(key string, factory KeychainFactory) {
	defaultKeychainRegistry.Register(key, factory)
}

// NewKeychain creates a keychain instance for key using the built-in keychain
// registry, returning an error wrapping registry.ErrUnknownKey if key is not
// registered.
func NewKeychain(ctx context.Context, key string, args ...any) (file.ReadWriteFileFS, error) {
	return NewKeychainFromRegistry(ctx, defaultKeychainRegistry, key, args...)
}

// NewKeychainFromRegistry creates a keychain instance for key using reg,
// returning an error wrapping registry.ErrUnknownKey if key is not registered.
func NewKeychainFromRegistry(ctx context.Context, reg *KeychainRegistry, key string, args ...any) (file.ReadWriteFileFS, error) {
	if reg == nil {
		return nil, fmt.Errorf("keychain registry is nil")
	}
	fn := reg.Get(key)
	if fn == nil {
		return nil, fmt.Errorf("keychain %q: %w", key, registry.ErrUnknownKey)
	}
	return fn(ctx, args...)
}
