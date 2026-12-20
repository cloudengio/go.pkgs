// Copyright 2026 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

package cmdconfig

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"cloudeng.io/cmdutil"
	"cloudeng.io/cmdutil/cmdjson"
	"cloudeng.io/cmdutil/cmdyaml"
	"cloudeng.io/cmdutil/subcmd"
	"cloudeng.io/file/objstore"
)

// ConfigHook is a PreHook, see its Run method, that loads the configuration
// of a command from the files named by a FilesFlag, registered as a global
// flag, and the environment variables files that go with them.
type ConfigHook[T any] struct {
	// ID identifies the hook in error reporting, it defaults to
	// "withConfigPrehook".
	ID string
	// Files is the flag that holds the names of the files.
	Files *FilesFlag
	// Spec determines how the files are located.
	Spec Spec
	// Initial is the value of the configuration before the files are parsed
	// into it, and the value that is used if there are none. It is copied
	// shallowly, so any maps or slices that it holds are modified by parsing.
	Initial T
	// Required causes it to be an error for there to be no configuration file.
	Required bool
	// YAMLParseOptions are passed to LoadWithOptions for YAML files.
	YAMLParseOptions []cmdyaml.Option
	// JSONParseOptions are passed to LoadWithOptions for JSON files.
	JSONParseOptions []cmdjson.Option
	// ParseOrder is LoadOptions.Order.
	ParseOrder string
	// ValidateFields causes cmdyaml.ValidateFields to be called, before the
	// Validate method of the configuration, if it has one.
	ValidateFields bool
	// OverrideStore, if not nil, is called after the static configuration files
	// are parsed to obtain the objstore.Store and key used to open a *Store[T]
	// for dynamic JSON overrides. The opened *Store[T] is added to the context
	// via cmdutil.ContextWithValue and its active configuration becomes the
	// configuration passed to validation, the context, and Store.
	OverrideStore func(ctx context.Context, cfg T, loc *Located) (objstore.Store, string, error)
	// StoreOptions are passed when opening the *Store[T] if OverrideStore is set.
	StoreOptions []StoreOption
	// Store, if not nil, is called with the configuration, and the files it was
	// located in, to add anything else the commands need to the context. The
	// configuration, as a T, and the files, as a *Located, are always
	// added, see cmdutil.ContextWithValue.
	Store func(ctx context.Context, cfg T, loc *Located) context.Context
}

// Run locates and parses the files, as Load does, and validates the
// configuration if it was read from a file: the fields, if ValidateFields is set,
// and then the configuration itself if it has a Validate method. It adds the
// configuration and the files to the context and calls Store. Errors from
// parsing and validating say which files they are in and that they need to
// be edited. It implements PreHook.
//
// If OverrideStore is set, a *Store[T] is then opened over the static
// configuration, which is what OverrideStore is passed, and added to the
// context. The configuration added to the context, validated with the
// stored overrides applied and passed to Store is the store's active
// configuration at that point; use the *Store[T] to see later changes.
func (h ConfigHook[T]) Run(ctx context.Context) (context.Context, string, subcmd.PostHook, error) {
	id := h.ID
	if id == "" {
		id = "withConfigPrehook"
	}
	postHook := func(context.Context) (string, error) { return id, nil }
	cfg := h.Initial
	loadOpts := LoadOptions{
		YAML:  h.YAMLParseOptions,
		JSON:  h.JSONParseOptions,
		Order: h.ParseOrder,
	}
	loc, err := LoadWithOptions(ctx, &cfg, h.Files, h.Spec, loadOpts)
	if err != nil {
		var pe *parseError
		if loc == nil || !errors.As(err, &pe) {
			return ctx, id, postHook, err
		}
		files, _ := loc.ConfigFiles(h.ParseOrder)
		return ctx, id, postHook, fmt.Errorf("failed to read the configuration file(s) %v: %w\nedit that file to correct it", strings.Join(files, ", "), err)
	}
	files, _ := loc.ConfigFiles(h.ParseOrder)
	if len(files) == 0 && h.Required {
		wanted := slices.Concat(h.Files.Files(FileTypeYAML, false), h.Files.Files(FileTypeJSON, false))
		return ctx, id, postHook, fmt.Errorf("no configuration file found, looked for %v in any of %v",
			strings.Join(wanted, ", "), strings.Join(loc.SearchDirs, ", "))
	}
	if len(files) > 0 {
		if err := h.validate(&cfg); err != nil {
			return ctx, id, postHook, fmt.Errorf("the configuration in file(s) %v is invalid: %w\nedit that file to correct it", strings.Join(files, ", "), err)
		}
	}
	if h.OverrideStore != nil {
		store, err := h.openStore(ctx, cfg, loc, loadOpts)
		if err != nil {
			return ctx, id, postHook, err
		}
		cfg = store.Get()
		if store.overrides != nil {
			if err := h.validate(&cfg); err != nil {
				return ctx, id, postHook, fmt.Errorf("the configuration with the overrides stored at %q is invalid: %w\nuse Reset to discard them", store.overrideKey, err)
			}
		}
		ctx = cmdutil.ContextWithValue(ctx, store)
	}
	// The configuration in the context is a snapshot: with an OverrideStore,
	// later changes are seen through the *Store[T] in the context.
	ctx = cmdutil.ContextWithValue(ctx, cfg)
	ctx = cmdutil.ContextWithValue(ctx, loc)
	if h.Store != nil {
		ctx = h.Store(ctx, cfg, loc)
	}
	return ctx, id, postHook, nil
}

func (h ConfigHook[T]) openStore(ctx context.Context, base T, loc *Located, loadOpts LoadOptions) (*Store[T], error) {
	ovStore, ovKey, err := h.OverrideStore(ctx, base, loc)
	if err != nil {
		return nil, fmt.Errorf("cmdconfig: open override store: %w", err)
	}
	o := storeOptions{loadOpts: loadOpts}
	for _, fn := range h.StoreOptions {
		fn(&o)
	}
	return newStore(ctx, base, loc, ovStore, ovKey, o)
}

func (h ConfigHook[T]) validate(cfg *T) error {
	if h.ValidateFields {
		if err := cmdyaml.ValidateFields(cfg); err != nil {
			return err
		}
	}
	if v, ok := any(cfg).(interface{ Validate() error }); ok {
		return v.Validate()
	}
	return nil
}
