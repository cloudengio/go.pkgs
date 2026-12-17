// Copyright 2026 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

package cmdstate

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"iter"
	"strings"

	"cloudeng.io/file/objstore"
	"cloudeng.io/sync/ctxsync"
	"cloudeng.io/sync/patterns"
)

// ItemChange describes a change to a keyed item in a Collection[T].
// Subscribers must treat Prev and Current as read-only snapshots and not mutate
// reference fields such as slices or maps.
type ItemChange[T any] struct {
	Key     string
	Op      Op
	Prev    T
	HasPrev bool
	Current T
	Version objstore.Version
	Source  string
}

// Collection manages multiple independent typed items of type T under a common
// key prefix in an objstore.Store and broadcasts item changes in order to
// subscribers. It is safe for concurrent use.
type Collection[T any] struct {
	store  objstore.Store
	prefix string
	opts   options[T]
	locks  *ctxsync.KeyedMutex
	bus    *broadcaster[ItemChange[T]]
}

// NewCollection creates a Collection backed by s under prefix (which may be
// empty).
func NewCollection[T any](s objstore.Store, prefix string, opts ...Option) (*Collection[T], error) {
	if s == nil {
		return nil, errors.New("cmdstate: nil objstore.Store")
	}
	p := strings.Trim(prefix, "/")
	if p != "" {
		if err := objstore.ValidateKey(p); err != nil {
			return nil, err
		}
		p += "/"
	}
	o, err := resolveOptions[T](opts)
	if err != nil {
		return nil, err
	}
	return &Collection[T]{
		store:  s,
		prefix: p,
		opts:   o,
		locks:  ctxsync.NewKeyedMutex(ctxsync.DefaultStripes),
		bus:    newBroadcaster[ItemChange[T]](),
	}, nil
}

func (c *Collection[T]) fullKey(key string) (string, error) {
	if err := objstore.ValidateKey(key); err != nil {
		return "", err
	}
	return c.prefix + key, nil
}

// Subscribe returns a patterns.Subscriber that receives ItemChange[T] events.
func (c *Collection[T]) Subscribe(ctx context.Context, capacity int) *patterns.Subscriber[ItemChange[T]] {
	return c.bus.Subscribe(ctx, capacity)
}

// Unsubscribe removes sub and closes its channel once buffered events drain.
func (c *Collection[T]) Unsubscribe(sub *patterns.Subscriber[ItemChange[T]]) {
	c.bus.Unsubscribe(sub)
}

// Close closes the underlying PubSub broadcaster.
func (c *Collection[T]) Close() {
	c.bus.Close()
}

// Get reads, decodes and validates the item at key.
func (c *Collection[T]) Get(ctx context.Context, key string) (T, objstore.Version, error) {
	var zero T
	fk, err := c.fullKey(key)
	if err != nil {
		return zero, "", err
	}
	raw, ver, err := c.store.Get(ctx, fk)
	if err != nil {
		return zero, "", err
	}
	val, err := decodeValidated(c.opts, key, raw, true)
	if err != nil {
		return zero, "", err
	}
	return val, ver, nil
}

// Put validates and stores val at key (subject to opts) and broadcasts an
// OpPut event, which has no Prev, on success.
func (c *Collection[T]) Put(ctx context.Context, key, source string, val T, opts objstore.PutOptions) (objstore.Version, error) {
	fk, err := c.fullKey(key)
	if err != nil {
		return "", err
	}
	applyDefaults(&val)
	if err := validateValue(&val); err != nil {
		return "", err
	}
	payload, err := c.opts.codec.Marshal(val)
	if err != nil {
		return "", fmt.Errorf("cmdstate: marshal %q: %w", key, err)
	}
	if opts.Perm == 0 {
		opts.Perm = c.opts.perm
	}
	unlock, err := c.locks.Lock(ctx, fk)
	if err != nil {
		return "", err
	}
	defer unlock()
	ver, err := c.store.Put(ctx, fk, payload, opts)
	if err != nil {
		return "", err
	}
	c.bus.Publish(ItemChange[T]{
		Key:     key,
		Op:      OpPut,
		Current: val,
		Version: ver,
		Source:  source,
	})
	return ver, nil
}

// Update atomically reads the item at key (or initial/zero value if absent),
// calls fn(&val, exists), validates, persists via objstore.Update, and
// broadcasts an OpPut event on success. A call that leaves an existing item
// unchanged writes nothing and publishes nothing,.
//
// Calls for the same key are serialized, and those for keys that share a lock
// stripe may be too. fn may be called more than once, if the update is retried
// because the item changed in the backing store, so it must have no effects
// other than on its argument, and it must not call methods of c.
func (c *Collection[T]) Update(ctx context.Context, key, source string, fn func(val *T, exists bool) error) (objstore.Version, error) {
	fk, err := c.fullKey(key)
	if err != nil {
		return "", err
	}
	unlock, err := c.locks.Lock(ctx, fk)
	if err != nil {
		return "", err
	}
	defer unlock()
	var (
		prevVal   T
		existed   bool
		committed T
		unchanged bool
	)
	updateOpts := append([]objstore.UpdateOption{objstore.WithUpdatePerm(c.opts.perm)}, c.opts.updateOpts...)
	ver, err := objstore.Update(ctx, c.store, fk, func(raw []byte, exists bool) (objstore.UpdateAction, []byte, error) {
		var zero T
		prevVal, existed = zero, false
		cur, derr := decodeOrInitial(c.opts, key, raw, exists)
		if derr != nil {
			return objstore.UpdateNone, nil, derr
		}
		if exists {
			var cerr error
			prevVal, cerr = cloneViaCodec(c.opts.codec, cur)
			if cerr != nil {
				return objstore.UpdateNone, nil, cerr
			}
		}
		existed = exists
		if err := fn(&cur, exists); err != nil {
			return objstore.UpdateNone, nil, err
		}
		if err := validateValue(&cur); err != nil {
			return objstore.UpdateNone, nil, err
		}
		payload, err := c.opts.codec.Marshal(cur)
		if err != nil {
			return objstore.UpdateNone, nil, fmt.Errorf("cmdstate: marshal %q: %w", key, err)
		}
		if exists && bytes.Equal(raw, payload) {
			unchanged = true
			return objstore.UpdateNone, nil, nil
		}
		unchanged = false
		committed = cur
		return objstore.UpdateWrite, payload, nil
	}, updateOpts...)
	if err != nil || unchanged {
		return ver, err
	}
	c.bus.Publish(ItemChange[T]{
		Key:     key,
		Op:      OpPut,
		Prev:    prevVal,
		HasPrev: existed,
		Current: committed,
		Version: ver,
		Source:  source,
	})
	return ver, nil
}

// Delete removes the item at key (subject to ifMatch) and broadcasts an
// OpDelete event on success. The event has no Prev or Current, and its Version
// is ifMatch.
func (c *Collection[T]) Delete(ctx context.Context, key, source string, ifMatch objstore.Version) error {
	fk, err := c.fullKey(key)
	if err != nil {
		return err
	}
	unlock, err := c.locks.Lock(ctx, fk)
	if err != nil {
		return err
	}
	defer unlock()
	if err := c.store.Delete(ctx, fk, ifMatch); err != nil {
		return err
	}
	c.bus.Publish(ItemChange[T]{
		Key:     key,
		Op:      OpDelete,
		Version: ifMatch,
		Source:  source,
	})
	return nil
}

// List yields keys under c.prefix matching prefix. The backing store must
// implement objstore.Lister.
func (c *Collection[T]) List(ctx context.Context, prefix string) iter.Seq2[string, error] {
	return func(yield func(string, error) bool) {
		lister, ok := c.store.(objstore.Lister)
		if !ok {
			yield("", fmt.Errorf("cmdstate: %T does not implement objstore.Lister", c.store))
			return
		}
		for k, err := range lister.List(ctx, c.prefix+prefix) {
			if err != nil {
				yield("", err)
				return
			}
			if !yield(strings.TrimPrefix(k, c.prefix), nil) {
				return
			}
		}
	}
}
