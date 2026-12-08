// Copyright 2025 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

package plugins

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"

	"cloudeng.io/file"
)

// FS implements a plugin-based file system for keychain
// that implements file.ReadFileFS and file.WriteFileFS.
type FS struct {
	pluginSpecific any
	binary         string
	args           []string
	logger         *slog.Logger
	writable       bool
	direct         file.ReadWriteFileFS
}

// ErrReadOnly is returned when attempting to write to a read-only FS.
var ErrReadOnly = errors.New("read-only FS")

// Option configures an FS created by NewFSWithOptions.
type Option func(*FS)

// WithWritable sets whether the FS allows writes.
func WithWritable(writable bool) Option {
	return func(f *FS) {
		f.writable = writable
	}
}

// WithPluginSpecific sets the plugin-specific configuration passed to the
// plugin in each request.
func WithPluginSpecific(pluginSpecific any) Option {
	return func(f *FS) {
		f.pluginSpecific = pluginSpecific
	}
}

// WithArgs appends command-line arguments passed when invoking the plugin binary.
func WithArgs(args ...string) Option {
	return func(f *FS) {
		f.args = append(f.args, args...)
	}
}

// WithPluginPath sets the path to the plugin binary.
func WithPluginPath(pluginPath string) Option {
	return func(f *FS) {
		f.binary = pluginPath
	}
}

// WithLogger sets the logger used by the FS.
func WithLogger(logger *slog.Logger) Option {
	return func(f *FS) {
		f.logger = logger
	}
}

// WithDirectFS sets a direct file.ReadWriteFileFS to use instead of invoking
// an out-of-process plugin binary.
func WithDirectFS(direct file.ReadWriteFileFS) Option {
	return func(f *FS) {
		f.direct = direct
	}
}

// NewFSWithOptions creates a new file.ReadWriteFileFS configured by opts.
// If WithDirectFS was provided with a non-nil FS, it is returned directly,
// bypassing the plugin.
func NewFSWithOptions(opts ...Option) file.ReadWriteFileFS {
	f := newFSWithOptions(opts...)
	if f.direct != nil {
		return f.direct
	}
	return f
}

func newFSWithOptions(opts ...Option) *FS {
	f := &FS{}
	for _, opt := range opts {
		if opt != nil {
			opt(f)
		}
	}
	if f.logger != nil && f.binary != "" {
		f.logger = f.logger.With("plugin", f.binary)
	}
	return f
}

// NewFS creates a new FS instance with the specified plugin path, writable flag,
// plugin-specific data, and plugin arguments. The plugin-specific data is passed
// to the plugin in the request.
func NewFS(pluginPath string, writable bool, pluginSpecific any, args ...string) *FS {
	return newFSWithOptions(
		WithPluginPath(pluginPath),
		WithWritable(writable),
		WithPluginSpecific(pluginSpecific),
		WithArgs(args...),
	)
}

func (f *FS) PluginPath() string {
	return f.binary
}

// WithLogger returns a new FS instance with the provided logger.
func (f *FS) WithLogger(logger *slog.Logger) *FS {
	if logger == nil {
		return f
	}
	n := *f
	n.logger = logger.With("plugin", f.binary)
	return &n
}

func (f FS) ReadFile(name string) ([]byte, error) {
	return f.ReadFileCtx(context.Background(), name)
}

func (f FS) ReadFileCtx(ctx context.Context, name string) ([]byte, error) {
	req, err := NewRequest(name, f.pluginSpecific)
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}
	resp, err := RunExtPlugin(ctx, f.binary, req, f.args...)
	if f.logger != nil {
		f.logger.Info("plugin read file", "name", name, "stderr", resp.Stderr, "error", err)
	}
	if err != nil {
		return nil, err
	}
	if resp.Error != nil {
		if errors.Is(resp.Error, ErrKeyNotFound) {
			return nil, os.ErrNotExist
		}
		return nil, fmt.Errorf("plugin error: %w", resp.Error)
	}
	return resp.Contents, nil
}

func (f FS) WriteFile(name string, data []byte, perm fs.FileMode) error {
	return f.WriteFileCtx(context.Background(), name, data, perm)
}

func (f FS) WriteFileCtx(ctx context.Context, name string, data []byte, _ fs.FileMode) error {
	if !f.writable {
		return ErrReadOnly
	}
	req, err := NewWriteRequest(name, data, f.pluginSpecific)
	if err != nil {
		return fmt.Errorf("failed to create request: %w", err)
	}
	resp, err := RunExtPlugin(ctx, f.binary, req, f.args...)
	if f.logger != nil {
		f.logger.Info("plugin write file", "name", name, "stderr", resp.Stderr, "error", err)
	}
	if err != nil {
		return err
	}
	if resp.Error != nil {
		return fmt.Errorf("error reported by plugin: %w", resp.Error)
	}
	return nil
}
