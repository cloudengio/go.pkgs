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

	"cloudeng.io/algo/ratecontrol"
)

var (
	// ErrLeaseHeld is returned by TryAcquire when the lease is held by
	// another owner and has not expired.
	ErrLeaseHeld = errors.New("objstore: lease is held by another owner")
	// ErrLeaseLost is returned by Lease.Release and Lease.Extend when the
	// lease has expired and been acquired, or deleted, by another owner.
	ErrLeaseLost = errors.New("objstore: lease lost")
)

// DefaultLeasePollInterval is the longest interval between the attempts that
// Acquire makes whilst a lease is held by another owner, ie. the interval that
// DefaultLeaseBackoff draws each of its delays from.
const DefaultLeasePollInterval = 50 * time.Millisecond

// DefaultLeaseBackoff returns the backoff used by Acquire when no other is
// supplied (see WithLeaseBackoff). Each delay is a fresh random duration in
// (0, DefaultLeasePollInterval), so Acquire polls at a roughly constant rate
// and clients waiting on one lease do not poll in step.
//
// It does not escalate, since the wait is for a holder to release or for its
// lease to expire rather than for contention to subside: a longer interval
// would only delay noticing that the lease has become free, and the lease's
// ttl already bounds the wait. The alternative is worth supplying for a
// store that is expensive to poll, where the rate matters more than the
// latency; see WithLeaseBackoff.
//
// Its retries are unlimited, so Acquire waits until it holds the lease or ctx
// is done. A replacement that limits its own retries bounds the wait instead:
// Acquire then returns the last error it saw rather than waiting on.
func DefaultLeaseBackoff() ratecontrol.Backoff {
	return ratecontrol.NewExponentialBackoff(DefaultLeasePollInterval, 1,
		ratecontrol.WithRandomizedDelays(true), ratecontrol.WithUnlimitedRetries(true))
}

// maxLeaseAttempts bounds the number of times TryAcquire will retry a
// conditional write that lost a race with another writer.
const maxLeaseAttempts = 3

type leaseOptions struct {
	now     func() time.Time
	backoff func() ratecontrol.Backoff
}

// LeaseOption represents an option to TryAcquire and Acquire.
type LeaseOption func(*leaseOptions)

// WithLeaseClock sets the clock used to set and check lease expiry.
func WithLeaseClock(now func() time.Time) LeaseOption {
	return func(o *leaseOptions) {
		o.now = now
	}
}

// WithLeaseBackoff sets the backoff taken by Acquire between attempts whilst
// the lease is held by another owner, see DefaultLeaseBackoff for the default
// and for what is required of a replacement. A nil argument, or one that
// returns nil, selects the default. It is a function rather than a value
// because each Acquire takes its own instance.
//
// It does not affect the conditional writes within a single attempt: those
// lose races with other writers rather than waiting for a holder, and back off
// as DefaultBackoff describes.
func WithLeaseBackoff(backoff func() ratecontrol.Backoff) LeaseOption {
	return func(o *leaseOptions) {
		o.backoff = backoff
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
// serialized with respect to each other, and Expires never blocks on the
// store.
type Lease struct {
	store Store
	key   string
	owner string
	now   func() time.Time

	// op serializes Extend and Release so that the read-modify-write of the
	// lease record is not interleaved with another's. It is held across the
	// store operation.
	op sync.Mutex

	// mu guards the fields below, and is never held across a store operation
	// so that Expires cannot be made to wait for one.
	mu      sync.Mutex
	version Version
	expires time.Time
}

// state returns the lease's current version and expiry.
func (l *Lease) state() (Version, time.Time) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.version, l.expires
}

// commit records the version and expiry that the store has accepted.
func (l *Lease) commit(v Version, expires time.Time) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.version, l.expires = v, expires
}

type leaseRecord struct {
	Owner   string    `json:"owner"`
	Expires time.Time `json:"expires"`
}

// TryAcquire acquires a lease on key, valid for ttl from the instant the
// store accepts it, if it is not held by another owner or the other owner's
// lease has expired.
//
// It returns an error wrapping ErrLeaseHeld if an unexpired lease is held by
// another owner, and one wrapping ErrConflict if maxLeaseAttempts conditional
// writes each lost a race with another writer without any held lease being
// found. The two call for different responses: the first means waiting for a
// holder, the second that the lease may well be free and retrying is worth
// while, which is what Acquire does with them.
func TryAcquire(ctx context.Context, s Store, key string, ttl time.Duration, opts ...LeaseOption) (*Lease, error) {
	o := newLeaseOptions(opts)
	owner, err := newLeaseOwner()
	if err != nil {
		return nil, err
	}
	// l is not published until TryAcquire returns it, so version and expires
	// are written below without holding l.mu.
	l := &Lease{store: s, key: key, owner: owner, now: o.now}
	// expires is assigned on every call, since the record is re-encoded per
	// attempt: the ttl runs from the write that takes the lease, not from
	// before the operations that preceded it.
	var expires time.Time
	// A small number of attempts covers a lease being released, or taken over
	// by another client, between the read and the write. Exhausting them means
	// that every attempt lost a race with another writer rather than finding
	// an unexpired lease: the lease may well be free, and the ErrConflict that
	// Update reports says so, where ErrLeaseHeld would tell the caller to wait
	// for a holder that may not exist.
	v, err := Update(ctx, s, key, func(cur []byte, exists bool) (UpdateAction, []byte, error) {
		if exists {
			var rec leaseRecord
			// An unreadable record is treated as expired so that it cannot
			// block all future acquisitions.
			if json.Unmarshal(cur, &rec) == nil && rec.Expires.After(l.now()) {
				return UpdateNone, nil, fmt.Errorf("%w: %q until %v", ErrLeaseHeld, key, rec.Expires)
			}
		}
		// Absent, expired or unreadable: take it. Update makes the write
		// conditional on cur still being current, so a holder that appears in
		// between cannot be overwritten.
		var data []byte
		var rerr error
		if expires, data, rerr = l.record(ttl); rerr != nil {
			return UpdateNone, nil, rerr
		}
		return UpdateWrite, data, nil
	}, WithUpdateAttempts(maxLeaseAttempts), WithUpdateOp("acquire"))
	if err != nil {
		return nil, err
	}
	l.version, l.expires = v, expires
	return l, nil
}

// Acquire is like TryAcquire, but waits until the lease can be acquired or
// ctx is done: it retries both while the lease is held by another owner and
// while TryAcquire's conditional writes lose races, and so returns only once
// the lease is held, ctx is done, or the store fails. The wait between
// attempts is taken by the backoff, see DefaultLeaseBackoff and
// WithLeaseBackoff; a backoff that limits its own retries bounds the wait, in
// which case the last error seen is returned.
func Acquire(ctx context.Context, s Store, key string, ttl time.Duration, opts ...LeaseOption) (*Lease, error) {
	o := newLeaseOptions(opts)
	backoff := newBackoff(o.backoff, DefaultLeaseBackoff)
	for {
		l, err := TryAcquire(ctx, s, key, ttl, opts...)
		// ErrLeaseHeld: wait for the holder. ErrConflict: TryAcquire's
		// conditional writes lost races with other writers, so retrying is
		// what the caller asked for.
		if err == nil || (!errors.Is(err, ErrLeaseHeld) && !errors.Is(err, ErrConflict)) {
			return l, err
		}
		done, werr := waitBackoff(ctx, backoff)
		if werr != nil {
			return nil, werr
		}
		if done {
			return nil, err
		}
	}
}

func newLeaseOptions(opts []LeaseOption) leaseOptions {
	o := leaseOptions{now: time.Now}
	for _, fn := range opts {
		fn(&o)
	}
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

// Extend extends the lease to expire ttl from now, where now is the instant
// at which the extension is written rather than that at which Extend was
// called: a lease is valid for ttl from the store accepting it, not from
// before any wait for a concurrent Extend or Release. It returns an error
// wrapping ErrLeaseLost if the lease is no longer held, in which case neither
// Expires nor the version used by Release is changed.
func (l *Lease) Extend(ctx context.Context, ttl time.Duration) error {
	l.op.Lock()
	defer l.op.Unlock()
	// Taken after op, so that the ttl is not consumed by waiting for it.
	version, _ := l.state()
	expires, data, err := l.record(ttl)
	if err != nil {
		return err
	}
	v, err := l.store.Put(ctx, l.key, data, PutOptions{IfMatch: version})
	if errors.Is(err, ErrConflict) {
		return fmt.Errorf("%w: %q", ErrLeaseLost, l.key)
	}
	if err != nil {
		return err
	}
	l.commit(v, expires)
	return nil
}

// Release releases the lease. It returns an error wrapping ErrLeaseLost if
// the lease is no longer held. A released lease reports a zero Expires; the
// version is retained so that a second Release reports ErrLeaseLost rather
// than deleting a lease that another owner has since acquired.
func (l *Lease) Release(ctx context.Context) error {
	l.op.Lock()
	defer l.op.Unlock()
	version, _ := l.state()
	err := l.store.Delete(ctx, l.key, version)
	if errors.Is(err, ErrConflict) || errors.Is(err, ErrNotExist) {
		return fmt.Errorf("%w: %q", ErrLeaseLost, l.key)
	}
	if err != nil {
		return err
	}
	l.commit(version, time.Time{})
	return nil
}
