// Copyright 2026 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

package cmdconfig

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"sync"

	"cloudeng.io/cmdutil/cmdyaml"
	"cloudeng.io/file/objstore"
	"gopkg.in/yaml.v3"
)

// ErrNoOverrideStore is returned by Store.Update, Store.Reload, and
// Store.Reset when the Store was opened without an objstore.Store.
var ErrNoOverrideStore = errors.New("cmdconfig: no override store configured")

// SaveMode controls what Store.Update writes to the override store.
type SaveMode int

const (
	// SaveDiff writes only the YAML fields that differ from the static base
	// configuration (via cmdyaml.Diff), so future changes to unrelated fields
	// in the static configuration files continue to take effect.
	SaveDiff SaveMode = iota
	// SaveFull writes the entire configuration struct as YAML.
	SaveFull
)

// StoreOption configures a Store opened by Open.
type StoreOption func(*storeOptions)

type storeOptions struct {
	saveMode   SaveMode
	loadOpts   LoadOptions
	updateOpts []objstore.UpdateOption
}

// WithSaveMode sets whether Store.Update writes a sparse diff against the
// static base configuration (SaveDiff, the default) or the full configuration
// (SaveFull).
func WithSaveMode(mode SaveMode) StoreOption {
	return func(o *storeOptions) { o.saveMode = mode }
}

// WithStoreLoadOptions sets the LoadOptions used when loading the static
// configuration files.
func WithStoreLoadOptions(opts LoadOptions) StoreOption {
	return func(o *storeOptions) { o.loadOpts = opts }
}

// WithStoreUpdateOptions appends objstore.UpdateOptions passed to
// objstore.Update when persisting overrides.
func WithStoreUpdateOptions(opts ...objstore.UpdateOption) StoreOption {
	return func(o *storeOptions) { o.updateOpts = append(o.updateOpts, opts...) }
}

// Store manages a configuration of type T composed of static configuration
// files (loaded via Spec.FS, local or remote) overlaid with dynamic YAML/JSON
// overrides persisted in an objstore.Store. It is safe for concurrent use.
type Store[T any] struct {
	loc         *Located
	base        T
	baseYAML    []byte
	overrides   objstore.Store
	overrideKey string
	opts        storeOptions

	updateMu sync.Mutex // serializes Update, Reload and Reset.
	mu       sync.RWMutex
	active   T
}

// Open locates and loads the static configuration files named by ff and spec
// (using spec.FS, defaulting to local files), then applies any dynamic YAML
// overrides stored at overrideKey in overrideStore.
//
// The stored overrides are validated, if T implements Validate() error, so an
// override that no longer suits the static configuration is an error: use Reset
// to discard it.
//
// If overrideStore is nil, the Store is read-only and Update, Reload, and
// Reset return ErrNoOverrideStore.
func Open[T any](ctx context.Context, ff *FilesFlag, spec Spec, overrideStore objstore.Store, overrideKey string, opts ...StoreOption) (*Store[T], error) {
	var o storeOptions
	for _, fn := range opts {
		fn(&o)
	}
	var loc *Located
	var base T
	if ff != nil {
		var err error
		loc, err = ff.LocateCtx(ctx, spec)
		if err != nil {
			return nil, err
		}
		if err := LoadFilesWithOptions(ctx, &base, loc, o.loadOpts); err != nil {
			return nil, err
		}
	} else {
		loc = &Located{FS: spec.FS}
		applyDefaults(&base)
	}

	return newStore(ctx, base, loc, overrideStore, overrideKey, o)
}

func newStore[T any](ctx context.Context, base T, loc *Located, overrideStore objstore.Store, overrideKey string, o storeOptions) (*Store[T], error) {
	baseYAML, err := yaml.Marshal(base)
	if err != nil {
		return nil, fmt.Errorf("cmdconfig: marshal base config: %w", err)
	}

	s := &Store[T]{
		loc:         loc,
		base:        base,
		baseYAML:    baseYAML,
		overrides:   overrideStore,
		overrideKey: overrideKey,
		opts:        o,
	}

	active, err := s.load(ctx)
	if err != nil {
		return nil, err
	}
	s.active = active
	return s, nil
}

// Get returns the active configuration. Slices and maps in the result are
// shared with the Store and must be treated as read-only; use Update to
// change the configuration.
func (s *Store[T]) Get() T {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.active
}

// Located returns the Located static configuration files. It has no search
// directories if the Store was opened without a FilesFlag.
func (s *Store[T]) Located() *Located {
	return s.loc
}

// Update atomically reads the latest overrides from the override store,
// applies them onto the static base configuration, invokes fn(&cfg), validates
// cfg if T implements Validate() error, persists the resulting overrides (as a
// sparse diff by default, or full YAML with WithSaveMode(SaveFull)), and
// updates the in-memory configuration on success. Concurrent calls are
// serialized, and fn may be called more than once, if the update is retried
// because another process changed the overrides, so it must have no effects
// other than on its argument. It must not call back into the Store, other
// than Get.
//
// T is cloned via yaml.v3 and so must round-trip through it: fields tagged
// yaml:"-" and unexported fields are lost. Overrides are read using yaml tags,
// so overrides written when they used JSON tags may need to be Reset. The
// persisted overrides are checked to reproduce the updated configuration, if
// not, as when clearing a cmdyaml.Regexp, or an omitempty field with
// SaveFull, Update returns an error.
func (s *Store[T]) Update(ctx context.Context, fn func(*T) error) error {
	if s.overrides == nil {
		return ErrNoOverrideStore
	}
	s.updateMu.Lock()
	defer s.updateMu.Unlock()
	var committed T
	_, err := objstore.Update(ctx, s.overrides, s.overrideKey, func(cur []byte, exists bool) (objstore.UpdateAction, []byte, error) {
		candidate, err := s.cloneBase()
		if err != nil {
			return objstore.UpdateNone, nil, err
		}
		if exists && len(cur) > 0 {
			if err := s.applyOverrides(&candidate, cur); err != nil {
				return objstore.UpdateNone, nil, err
			}
		}
		applyDefaults(&candidate)
		if err := fn(&candidate); err != nil {
			return objstore.UpdateNone, nil, err
		}
		if err := validate(&candidate); err != nil {
			return objstore.UpdateNone, nil, err
		}
		payload, err := s.payload(&candidate)
		if err != nil {
			return objstore.UpdateNone, nil, err
		}
		committed = candidate
		if len(payload) == 0 {
			if exists {
				return objstore.UpdateDelete, nil, nil
			}
			return objstore.UpdateNone, nil, nil
		}
		return objstore.UpdateWrite, payload, nil
	}, s.opts.updateOpts...)
	if err != nil {
		return err
	}
	s.mu.Lock()
	s.active = committed
	s.mu.Unlock()
	return nil
}

// payload returns the overrides to persist for cfg: a sparse diff by default,
// or the full configuration with SaveFull. Loading some changes does not
// reproduce them, such as clearing a cmdyaml.Regexp, so the payload is checked
// by loading it. If a diff fails the check the full configuration is tried,
// and if that fails too an error is returned rather than persisting overrides
// that silently differ from cfg.
func (s *Store[T]) payload(cfg *T) ([]byte, error) {
	want, err := yaml.Marshal(*cfg)
	if err != nil {
		return nil, err
	}
	if s.opts.saveMode != SaveFull {
		// Pass s.base (not s.baseYAML) so cmdyaml.Diff has the Go reflect.Type
		// needed to emit typed zero values and null for cleared maps.
		diff, err := cmdyaml.Diff(s.base, *cfg)
		if err != nil {
			return nil, err
		}
		if len(diff) == 0 || s.reproduces(diff, want) {
			return diff, nil
		}
	}
	if !s.reproduces(want, want) {
		return nil, fmt.Errorf("cmdconfig: configuration cannot be persisted as overrides: loading them would not reproduce it, eg. a cleared cmdyaml.Regexp or, with SaveFull, an omitempty field")
	}
	return want, nil
}

// reproduces returns true if loading payload as overrides yields want.
func (s *Store[T]) reproduces(payload, want []byte) bool {
	loaded, err := s.cloneBase()
	if err != nil {
		return false
	}
	if err := s.applyOverrides(&loaded, payload); err != nil {
		return false
	}
	applyDefaults(&loaded)
	got, err := yaml.Marshal(loaded)
	return err == nil && bytes.Equal(got, want)
}

// Reload re-reads overrides from the override store and updates the in-memory
// configuration.
func (s *Store[T]) Reload(ctx context.Context) error {
	if s.overrides == nil {
		return ErrNoOverrideStore
	}
	s.updateMu.Lock()
	defer s.updateMu.Unlock()
	active, err := s.load(ctx)
	if err != nil {
		return err
	}
	s.set(active)
	return nil
}

// Reset deletes any dynamic overrides from the override store and resets the
// active configuration to the static base.
func (s *Store[T]) Reset(ctx context.Context) error {
	if s.overrides == nil {
		return ErrNoOverrideStore
	}
	s.updateMu.Lock()
	defer s.updateMu.Unlock()
	if err := s.overrides.Delete(ctx, s.overrideKey, ""); err != nil && !errors.Is(err, objstore.ErrNotExist) {
		return fmt.Errorf("cmdconfig: reset overrides %q: %w", s.overrideKey, err)
	}
	active, err := s.cloneBase()
	if err != nil {
		return err
	}
	applyDefaults(&active)
	s.set(active)
	return nil
}

func (s *Store[T]) set(active T) {
	s.mu.Lock()
	s.active = active
	s.mu.Unlock()
}

// load returns the base configuration with the stored overrides, if any,
// applied.
func (s *Store[T]) load(ctx context.Context) (T, error) {
	if s.overrides == nil {
		return s.baseCopy(), nil
	}
	data, _, err := s.overrides.Get(ctx, s.overrideKey)
	if err != nil && !errors.Is(err, objstore.ErrNotExist) {
		return s.baseCopy(), fmt.Errorf("cmdconfig: read overrides %q: %w", s.overrideKey, err)
	}
	if err != nil || len(data) == 0 {
		return s.baseCopy(), nil
	}
	active, err := s.cloneBase()
	if err != nil {
		return active, err
	}
	if err := s.applyOverrides(&active, data); err != nil {
		return active, fmt.Errorf("cmdconfig: parse overrides %q: %w", s.overrideKey, err)
	}
	applyDefaults(&active)
	if err := validate(&active); err != nil {
		return active, fmt.Errorf("cmdconfig: overrides %q are invalid, use Reset to discard them: %w", s.overrideKey, err)
	}
	return active, nil
}

// baseCopy returns the static configuration, which already has its defaults
// applied, without the YAML round trip that cloneBase makes. It shares
// slices and maps with the base, which Get documents as read-only.
func (s *Store[T]) baseCopy() T {
	return s.base
}

func (s *Store[T]) cloneBase() (T, error) {
	var out T
	if err := yaml.Unmarshal(s.baseYAML, &out); err != nil {
		return out, fmt.Errorf("cmdconfig: clone base config: %w", err)
	}
	return out, nil
}

// applyOverrides parses overrides without expanding variables: those are
// persisted values rather than hand written configuration, and may contain a $.
func (s *Store[T]) applyOverrides(dst *T, data []byte) error {
	opts := append([]cmdyaml.Option{cmdyaml.WithStrictFields(true)}, s.opts.loadOpts.YAML...)
	return cmdyaml.NewParser(opts...).Parse(dst, data)
}

func validate[T any](cfg *T) error {
	if v, ok := any(cfg).(interface{ Validate() error }); ok {
		return v.Validate()
	}
	return nil
}

func applyDefaults[T any](cfg *T) {
	if d, ok := any(cfg).(interface{ SetDefaults() }); ok {
		d.SetDefaults()
	}
}
