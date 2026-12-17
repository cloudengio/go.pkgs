// Copyright 2026 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

package cmdstate

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"sync"

	"cloudeng.io/file/objstore"
	"cloudeng.io/sync/patterns"
)

// Change describes a transition of a Store[T]'s state.
// Subscribers must treat Prev and Current as read-only snapshots and not mutate
// reference fields such as slices or maps.
type Change[T any] struct {
	Op      Op
	Prev    T
	Current T
	Version objstore.Version
	Source  string
}

// Store manages a single typed state value T persisted at one key in an
// objstore.Store and broadcasts committed changes to subscribers in commit
// order. It is safe for concurrent use.
type Store[T any] struct {
	store objstore.Store
	key   string
	opts  options[T]
	bus   *broadcaster[Change[T]]

	updateMu sync.Mutex // serializes Update, Reload, Reset and ordered Publish
	mu       sync.RWMutex
	current  T
	version  objstore.Version
}

// Open opens a Store backed by s at key, loading existing state if present or
// initializing from WithInitial / SetDefaults otherwise.
func Open[T any](ctx context.Context, s objstore.Store, key string, opts ...Option) (*Store[T], error) {
	if s == nil {
		return nil, errors.New("cmdstate: nil objstore.Store")
	}
	if err := objstore.ValidateKey(key); err != nil {
		return nil, err
	}
	o, err := resolveOptions[T](opts)
	if err != nil {
		return nil, err
	}
	st := &Store[T]{
		store: s,
		key:   key,
		opts:  o,
		bus:   newBroadcaster[Change[T]](),
	}

	cur, ver, err := st.loadFromStore(ctx)
	if err != nil {
		return nil, err
	}
	st.current = cur
	st.version = ver
	return st, nil
}

// Key returns the objstore key used by this Store.
func (s *Store[T]) Key() string {
	return s.key
}

// Get returns a snapshot of the current state. Callers should not mutate
// slices or maps inside the returned value.
func (s *Store[T]) Get() T {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.current
}

// Version returns the objstore.Version of the current state, or empty if the
// key has not yet been persisted.
func (s *Store[T]) Version() objstore.Version {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.version
}

// Subscribe returns a patterns.Subscriber that receives Change[T] events.
// A capacity of 1 is typical for UI/TUI renderers so slow consumers coalesce
// bursts and always receive the latest state.
func (s *Store[T]) Subscribe(ctx context.Context, capacity int) *patterns.Subscriber[Change[T]] {
	return s.bus.Subscribe(ctx, capacity)
}

// Unsubscribe removes sub and closes its channel once buffered events drain.
func (s *Store[T]) Unsubscribe(sub *patterns.Subscriber[Change[T]]) {
	s.bus.Unsubscribe(sub)
}

// Close closes the underlying PubSub broadcaster.
func (s *Store[T]) Close() {
	s.bus.Close()
}

// Update atomically reads the latest state from the backing objstore.Store,
// invokes fn(&state), validates via Validate() error if implemented, persists
// the updated state via objstore.Update, updates the in-memory snapshot, and
// publishes a Change[T] to subscribers. A call that leaves the state unchanged
// writes nothing and publishes nothing.
//
// Calls are serialized. fn may be called more than once, if the update is
// retried because the state changed in the backing store, so it must have no
// effects other than on its argument, and it must not call methods of s.
func (s *Store[T]) Update(ctx context.Context, source string, fn func(*T) error) error {
	s.updateMu.Lock()
	defer s.updateMu.Unlock()

	var (
		committed T
		unchanged bool
	)
	updateOpts := append([]objstore.UpdateOption{objstore.WithUpdatePerm(s.opts.perm)}, s.opts.updateOpts...)
	ver, err := objstore.Update(ctx, s.store, s.key, func(raw []byte, exists bool) (objstore.UpdateAction, []byte, error) {
		candidate, err := decodeOrInitial(s.opts, s.key, raw, exists)
		if err != nil {
			return objstore.UpdateNone, nil, err
		}
		if err := fn(&candidate); err != nil {
			return objstore.UpdateNone, nil, err
		}
		if err := validateValue(&candidate); err != nil {
			return objstore.UpdateNone, nil, err
		}
		payload, err := s.opts.codec.Marshal(candidate)
		if err != nil {
			return objstore.UpdateNone, nil, fmt.Errorf("cmdstate: marshal %q: %w", s.key, err)
		}
		if exists && bytes.Equal(raw, payload) {
			unchanged = true
			return objstore.UpdateNone, nil, nil
		}
		unchanged = false
		committed = candidate
		return objstore.UpdateWrite, payload, nil
	}, updateOpts...)
	if err != nil || unchanged {
		return err
	}

	prev := s.swap(committed, ver)
	s.bus.Publish(Change[T]{
		Op:      OpPut,
		Prev:    prev,
		Current: committed,
		Version: ver,
		Source:  source,
	})
	return nil
}

// Reload re-reads the state from the backing objstore.Store. If the version
// changed, it updates the in-memory state and publishes an OpReload event.
func (s *Store[T]) Reload(ctx context.Context) error {
	s.updateMu.Lock()
	defer s.updateMu.Unlock()

	next, ver, err := s.loadFromStore(ctx)
	if err != nil {
		return err
	}
	if ver == s.Version() {
		return nil
	}
	prev := s.swap(next, ver)
	s.bus.Publish(Change[T]{
		Op:      OpReload,
		Prev:    prev,
		Current: next,
		Version: ver,
	})
	return nil
}

// Reset deletes the persisted key (if present), resets the in-memory state to
// the initial/default value, and publishes an OpReset event.
func (s *Store[T]) Reset(ctx context.Context, source string) error {
	s.updateMu.Lock()
	defer s.updateMu.Unlock()

	if err := s.store.Delete(ctx, s.key, ""); err != nil && !errors.Is(err, objstore.ErrNotExist) {
		return fmt.Errorf("cmdstate: reset %q: %w", s.key, err)
	}
	next, err := initialValue(s.opts, s.key)
	if err != nil {
		return err
	}
	prev := s.swap(next, "")
	s.bus.Publish(Change[T]{
		Op:      OpReset,
		Prev:    prev,
		Current: next,
		Source:  source,
	})
	return nil
}

func (s *Store[T]) swap(next T, ver objstore.Version) T {
	s.mu.Lock()
	defer s.mu.Unlock()
	prev := s.current
	s.current = next
	s.version = ver
	return prev
}

func (s *Store[T]) loadFromStore(ctx context.Context) (T, objstore.Version, error) {
	raw, ver, err := s.store.Get(ctx, s.key)
	if err != nil {
		if errors.Is(err, objstore.ErrNotExist) {
			initVal, ierr := initialValue(s.opts, s.key)
			return initVal, "", ierr
		}
		var zero T
		return zero, "", fmt.Errorf("cmdstate: get %q: %w", s.key, err)
	}
	val, err := decodeValidated(s.opts, s.key, raw, true)
	if err != nil {
		var zero T
		return zero, "", err
	}
	return val, ver, nil
}
