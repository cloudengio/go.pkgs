// Copyright 2026 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

package objstore

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"time"
)

var (
	// ErrLeaseHeld is returned by TryAcquire when the lease is held by
	// another owner and has not expired.
	ErrLeaseHeld = errors.New("objstore: lease is held by another owner")
	// ErrLeaseLost is returned by Lease.Release and Lease.Extend when the
	// lease has expired and been acquired, or deleted, by another owner.
	ErrLeaseLost = errors.New("objstore: lease lost")
)

// DefaultLeasePollInterval is the default interval at which Acquire checks
// whether a held lease has been released or has expired.
const DefaultLeasePollInterval = 50 * time.Millisecond

// maxLeaseAttempts bounds the number of times TryAcquire will retry a
// conditional write that lost a race with another writer.
const maxLeaseAttempts = 3

type leaseOptions struct {
	now  func() time.Time
	poll time.Duration
}

// LeaseOption represents an option to TryAcquire and Acquire.
type LeaseOption func(*leaseOptions)

// WithLeaseClock sets the clock used to set and check lease expiry.
func WithLeaseClock(now func() time.Time) LeaseOption {
	return func(o *leaseOptions) {
		o.now = now
	}
}

// WithLeasePollInterval sets the interval at which Acquire checks whether
// a held lease has become available.
func WithLeasePollInterval(d time.Duration) LeaseOption {
	return func(o *leaseOptions) {
		o.poll = d
	}
}

// Lease represents a lease, ie. a lock with an expiry time, held on a key in
// a Store. Leases are advisory: they exclude only other clients that use
// leases on the same key. Since expiry is determined using each client's
// clock, the clocks of clients that share a lease must be loosely
// synchronized relative to the lease's duration.
//
// A Lease is safe for concurrent use, so that a lease may be extended by one
// goroutine whilst another uses, or releases, it. Extend and Release are
// serialized with respect to each other and to Expires.
type Lease struct {
	store Store
	key   string
	owner string
	now   func() time.Time

	// mu guards the lease state that Extend and Release modify, and is held
	// across the store operation that modifies it so that the
	// read-modify-write is not interleaved with another Extend or Release.
	mu      sync.Mutex
	version Version
	expires time.Time
}

type leaseRecord struct {
	Owner   string    `json:"owner"`
	Expires time.Time `json:"expires"`
}

// TryAcquire acquires a lease on key, valid for ttl, if it is not held by
// another owner or the other owner's lease has expired, otherwise it returns
// an error wrapping ErrLeaseHeld.
func TryAcquire(ctx context.Context, s Store, key string, ttl time.Duration, opts ...LeaseOption) (*Lease, error) {
	o := newLeaseOptions(opts)
	owner, err := newLeaseOwner()
	if err != nil {
		return nil, err
	}
	l := &Lease{store: s, key: key, owner: owner, now: o.now}
	// A small number of attempts covers a lease being released, or taken
	// over by another client, between the Put and Get below.
	for range maxLeaseAttempts {
		expires, data, err := l.record(ttl)
		if err != nil {
			return nil, err
		}
		v, err := s.Put(ctx, key, data, PutOptions{IfAbsent: true})
		if err == nil {
			l.version, l.expires = v, expires
			return l, nil
		}
		if !errors.Is(err, ErrConflict) {
			return nil, err
		}
		cur, curVersion, err := s.Get(ctx, key)
		if errors.Is(err, ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		var rec leaseRecord
		// An unreadable record is treated as expired so that it cannot
		// block all future acquisitions.
		if json.Unmarshal(cur, &rec) == nil && rec.Expires.After(l.now()) {
			return nil, fmt.Errorf("%w: %q until %v", ErrLeaseHeld, key, rec.Expires)
		}
		v, err = s.Put(ctx, key, data, PutOptions{IfMatch: curVersion})
		if err == nil {
			l.version, l.expires = v, expires
			return l, nil
		}
		if !errors.Is(err, ErrConflict) {
			return nil, err
		}
	}
	// Every attempt lost a race with another writer rather than finding an
	// unexpired lease: the lease may well be free. ErrLeaseHeld would tell
	// the caller to wait for a holder that may not exist.
	return nil, fmt.Errorf("%w: %q: abandoned after %v attempts", ErrConflict, key, maxLeaseAttempts)
}

// Acquire is like TryAcquire, but waits until the lease can be acquired or
// ctx is done.
func Acquire(ctx context.Context, s Store, key string, ttl time.Duration, opts ...LeaseOption) (*Lease, error) {
	o := newLeaseOptions(opts)
	for {
		l, err := TryAcquire(ctx, s, key, ttl, opts...)
		// ErrLeaseHeld: wait for the holder. ErrConflict: TryAcquire's
		// conditional writes lost races with other writers, so retrying is
		// what the caller asked for.
		if err == nil || (!errors.Is(err, ErrLeaseHeld) && !errors.Is(err, ErrConflict)) {
			return l, err
		}
		if err := sleep(ctx, jitter(o.poll)); err != nil {
			return nil, err
		}
	}
}

func newLeaseOptions(opts []LeaseOption) leaseOptions {
	o := leaseOptions{now: time.Now, poll: DefaultLeasePollInterval}
	for _, fn := range opts {
		fn(&o)
	}
	o.poll = max(o.poll, 2*time.Millisecond)
	return o
}

func newLeaseOwner() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(b[:]), nil
}

// record returns the expiry time that a lease valid for ttl from now would
// have, and its encoding. It does not record that expiry on l: the caller
// does so only once the store has accepted the record, so that a failed
// Extend cannot advance the expiry that Expires reports.
func (l *Lease) record(ttl time.Duration) (time.Time, []byte, error) {
	expires := l.now().Add(ttl)
	data, err := json.Marshal(leaseRecord{Owner: l.owner, Expires: expires})
	return expires, data, err
}

// Key returns the key that the lease is held on.
func (l *Lease) Key() string {
	return l.key
}

// Expires returns the time at which the lease expires. The expiry it reports
// is always one that the store accepted: a failed Extend leaves it unchanged.
func (l *Lease) Expires() time.Time {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.expires
}

// Extend extends the lease to expire ttl from now. It returns an error
// wrapping ErrLeaseLost if the lease is no longer held, in which case neither
// Expires nor the version used by Release is changed.
func (l *Lease) Extend(ctx context.Context, ttl time.Duration) error {
	expires, data, err := l.record(ttl)
	if err != nil {
		return err
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	v, err := l.store.Put(ctx, l.key, data, PutOptions{IfMatch: l.version})
	if errors.Is(err, ErrConflict) {
		return fmt.Errorf("%w: %q", ErrLeaseLost, l.key)
	}
	if err != nil {
		return err
	}
	l.version, l.expires = v, expires
	return nil
}

// Release releases the lease. It returns an error wrapping ErrLeaseLost if
// the lease is no longer held.
func (l *Lease) Release(ctx context.Context) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	err := l.store.Delete(ctx, l.key, l.version)
	if errors.Is(err, ErrConflict) || errors.Is(err, ErrNotExist) {
		return fmt.Errorf("%w: %q", ErrLeaseLost, l.key)
	}
	return err
}
