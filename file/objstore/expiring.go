// Copyright 2026 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

package objstore

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"time"

	"cloudeng.io/algo/ratecontrol"
)

// ErrNotExpiring is returned for objects that were not written by Expiring.
var ErrNotExpiring = errors.New("objstore: object has no expiry header")

// expiryMagic prefixes the header written by Expiring; it is followed by
// the expiry time as big endian Unix nanoseconds, zero for none.
var expiryMagic = []byte("objx\x01")

const expiryHeaderLen = 5 + 8

// Expiring stores objects with an expiry time in an underlying Store.
// Expired objects are treated as not existing, are deleted when they are
// read and can be deleted in bulk using Sweep. Expiry is determined using
// the clock of each client.
type Expiring struct {
	store   Store
	now     func() time.Time
	backoff func() ratecontrol.Backoff
}

// ExpiringOption represents an option to NewExpiring.
type ExpiringOption func(*Expiring)

// WithExpiringBackoff sets the backoff taken between attempts by Put and Take,
// see DefaultBackoff for the default and for what is required of a
// replacement. A nil argument, or one that returns nil, selects the default.
// It is a function rather than a value because each operation takes its own
// instance: one Expiring serves any number of concurrent operations.
func WithExpiringBackoff(backoff func() ratecontrol.Backoff) ExpiringOption {
	return func(e *Expiring) {
		e.backoff = backoff
	}
}

// NewExpiring returns an Expiring that uses s and the clock now, or
// time.Now if now is nil.
func NewExpiring(s Store, now func() time.Time, opts ...ExpiringOption) *Expiring {
	if now == nil {
		now = time.Now
	}
	e := &Expiring{store: s, now: now}
	for _, fn := range opts {
		fn(e)
	}
	return e
}

// Store returns the underlying Store.
func (e *Expiring) Store() Store {
	return e.store
}

func encodeExpiring(data []byte, expires time.Time) []byte {
	buf := make([]byte, expiryHeaderLen, expiryHeaderLen+len(data))
	copy(buf, expiryMagic)
	var ns int64
	if !expires.IsZero() {
		ns = expires.UnixNano()
	}
	binary.BigEndian.PutUint64(buf[len(expiryMagic):], uint64(ns)) //nolint:gosec // G115: round trips via decodeExpiring.
	return append(buf, data...)
}

func decodeExpiring(raw []byte) ([]byte, time.Time, error) {
	if len(raw) < expiryHeaderLen || !bytes.Equal(raw[:len(expiryMagic)], expiryMagic) {
		return nil, time.Time{}, ErrNotExpiring
	}
	ns := int64(binary.BigEndian.Uint64(raw[len(expiryMagic):expiryHeaderLen])) //nolint:gosec // G115: written by encodeExpiring.
	var expires time.Time
	if ns != 0 {
		expires = time.Unix(0, ns)
	}
	return raw[expiryHeaderLen:], expires, nil
}

func (e *Expiring) expired(expires time.Time) bool {
	return !expires.IsZero() && !e.now().Before(expires)
}

// Put writes data to key, to expire ttl from now, subject to opts; a ttl of
// zero or less means that the object never expires. An object that exists
// but has expired is treated as not existing by opts.IfAbsent.
func (e *Expiring) Put(ctx context.Context, key string, data []byte, ttl time.Duration, opts PutOptions) (Version, error) {
	var expires time.Time
	if ttl > 0 {
		expires = e.now().Add(ttl)
	}
	raw := encodeExpiring(data, expires)
	if !opts.IfAbsent {
		return e.store.Put(ctx, key, raw, opts)
	}
	// An existing object only conflicts with IfAbsent if it has not expired,
	// which is a precondition on the value rather than on mere existence and
	// so cannot be stated in PutOptions. Update evaluates it against the
	// object the write is made conditional on, and retries if a concurrent
	// writer, or the deletion of an expired object by Get or Sweep, changes it
	// in between.
	return Update(ctx, e.store, key, func(cur []byte, exists bool) (UpdateAction, []byte, error) {
		if exists {
			if _, curExpires, derr := decodeExpiring(cur); derr != nil || !e.expired(curExpires) {
				// A live object, or one not written by Expiring: IfAbsent is
				// not satisfied and no retry can change that.
				return UpdateNone, nil, ConflictError(key, "object exists")
			}
		}
		// Absent, or expired and so treated as absent.
		return UpdateWrite, raw, nil
	}, WithUpdateAttempts(maxExpiringAttempts), WithUpdateBackoff(e.backoff),
		WithUpdatePerm(opts.Perm), WithUpdateOp("put"))
}

// maxExpiringAttempts bounds the attempts made by Expiring.Put and
// Expiring.Take when the object is concurrently modified.
const maxExpiringAttempts = 10

// Get returns the contents, version and expiry time of key. ErrNotExist is
// returned if the object does not exist or has expired, in which case it is
// deleted. ErrNotExpiring is returned for objects not written by Put.
func (e *Expiring) Get(ctx context.Context, key string) ([]byte, Version, time.Time, error) {
	raw, v, err := e.store.Get(ctx, key)
	if err != nil {
		return nil, "", time.Time{}, err
	}
	data, expires, err := decodeExpiring(raw)
	if err != nil {
		return nil, "", time.Time{}, fmt.Errorf("%q: %w", key, err)
	}
	if e.expired(expires) {
		// Best-effort reclamation: the caller is told the object does not
		// exist whether or not it could be removed, so a failure here is not
		// worth reporting in its place.
		_ = e.store.Delete(ctx, key, v)
		return nil, "", time.Time{}, ErrNotExist
	}
	return data, v, expires, nil
}

// Take reads and removes key, returning ErrNotExist if it does not exist or
// has expired, and ErrNotExpiring for objects not written by Put. An object
// is removed only once its contents have been decoded and are being returned
// to the caller: an object that Take refuses is left in the store, as Get
// leaves it, rather than being destroyed.
//
// Unlike Store.Take this is not a single atomic operation but a read followed
// by a conditional delete, retried, with randomized backoff, if the object
// changes in between. The object returned is nevertheless the exact object
// removed, so no two callers can be given the same object.
func (e *Expiring) Take(ctx context.Context, key string) ([]byte, error) {
	// taken and expired are assigned on every call, since the decision is
	// remade against the object each attempt reads.
	var taken []byte
	var expired bool
	// A conflict means the object was replaced since it was read, so Update
	// re-reads rather than removing an object whose contents were never
	// returned to the caller.
	_, err := Update(ctx, e.store, key, func(raw []byte, exists bool) (UpdateAction, []byte, error) {
		taken, expired = nil, false
		if !exists {
			return UpdateNone, nil, NotExistError(key)
		}
		data, expires, derr := decodeExpiring(raw)
		if derr != nil {
			// Refused, and so left in the store as Get leaves it.
			return UpdateNone, nil, fmt.Errorf("%q: %w", key, derr)
		}
		if e.expired(expires) {
			// Reclaimed, as in Get, but the caller is told it does not exist.
			expired = true
			return UpdateDelete, nil, nil
		}
		taken = data
		return UpdateDelete, nil, nil
	}, WithUpdateAttempts(maxExpiringAttempts), WithUpdateBackoff(e.backoff),
		WithUpdateOp("take"))
	if err != nil {
		return nil, err
	}
	if expired {
		return nil, ErrNotExist
	}
	return taken, nil
}

// Delete removes key, see Store.Delete.
func (e *Expiring) Delete(ctx context.Context, key string, ifMatch Version) error {
	return e.store.Delete(ctx, key, ifMatch)
}

// Sweep deletes the expired objects whose keys start with prefix and
// returns the number deleted. Objects not written by Put are ignored. It
// returns an error if the underlying Store does not implement Lister.
func (e *Expiring) Sweep(ctx context.Context, prefix string) (int, error) {
	lister, ok := e.store.(Lister)
	if !ok {
		return 0, fmt.Errorf("objstore: %T does not implement Lister", e.store)
	}
	deleted := 0
	for key, err := range lister.List(ctx, prefix) {
		if err != nil {
			return deleted, err
		}
		if err := ctx.Err(); err != nil {
			return deleted, err
		}
		raw, v, err := e.store.Get(ctx, key)
		if err != nil {
			if errors.Is(err, ErrNotExist) {
				continue
			}
			return deleted, err
		}
		_, expires, err := decodeExpiring(raw)
		if err != nil || !e.expired(expires) {
			continue
		}
		switch err := e.store.Delete(ctx, key, v); {
		case err == nil:
			deleted++
		case errors.Is(err, ErrNotExist), errors.Is(err, ErrConflict):
		default:
			return deleted, err
		}
	}
	return deleted, nil
}
