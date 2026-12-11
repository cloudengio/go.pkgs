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
	store Store
	now   func() time.Time
}

// NewExpiring returns an Expiring that uses s and the clock now, or
// time.Now if now is nil.
func NewExpiring(s Store, now func() time.Time) *Expiring {
	if now == nil {
		now = time.Now
	}
	return &Expiring{store: s, now: now}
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
	// An existing object only conflicts with IfAbsent if it has not
	// expired. Concurrent writers, and the deletion of expired objects by
	// Get and Sweep, may change the object between the operations below,
	// so retry until the outcome is determined by a live object, or the
	// absence of any object, rather than by an intervening change.
	var err error
	backoff := minBackoff
	for attempt := 1; attempt <= maxExpiringAttempts; attempt++ {
		if attempt > 1 {
			if serr := sleep(ctx, jitter(backoff)); serr != nil {
				return "", serr
			}
			backoff = min(backoff*2, maxBackoff)
		}
		var v Version
		if v, err = e.store.Put(ctx, key, raw, opts); err == nil || !errors.Is(err, ErrConflict) {
			return v, err
		}
		cur, curVersion, gerr := e.store.Get(ctx, key)
		if errors.Is(gerr, ErrNotExist) {
			continue // deleted since the Put, try to create it again.
		}
		if gerr != nil {
			return "", gerr
		}
		if _, curExpires, derr := decodeExpiring(cur); derr != nil || !e.expired(curExpires) {
			return "", err // a live object, or one not written by Expiring.
		}
		if v, err = e.store.Put(ctx, key, raw, PutOptions{IfMatch: curVersion, Perm: opts.Perm}); err == nil || !errors.Is(err, ErrConflict) {
			return v, err
		}
		// The expired object was replaced or deleted concurrently.
	}
	return "", fmt.Errorf("objstore: put of %q abandoned after %d attempts: %w", key, maxExpiringAttempts, err)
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
	backoff := minBackoff
	for attempt := 1; ; attempt++ {
		raw, v, err := e.store.Get(ctx, key)
		if err != nil {
			return nil, err
		}
		data, expires, err := decodeExpiring(raw)
		if err != nil {
			return nil, fmt.Errorf("%q: %w", key, err)
		}
		if e.expired(expires) {
			_ = e.store.Delete(ctx, key, v)
			return nil, ErrNotExist
		}
		switch err = e.store.Delete(ctx, key, v); {
		case err == nil:
			return data, nil
		case errors.Is(err, ErrNotExist):
			// Removed by another caller after the Get above.
			return nil, ErrNotExist
		case !errors.Is(err, ErrConflict):
			return nil, err
		}
		// Replaced since the Get above: re-read rather than remove an object
		// whose contents were never returned.
		if attempt >= maxExpiringAttempts {
			return nil, fmt.Errorf("objstore: take of %q abandoned after %d attempts: %w", key, attempt, err)
		}
		if err := sleep(ctx, jitter(backoff)); err != nil {
			return nil, err
		}
		backoff = min(backoff*2, maxBackoff)
	}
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
