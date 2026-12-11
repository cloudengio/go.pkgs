// Copyright 2026 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

package objstore

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"math/rand/v2"
	"time"

	"cloudeng.io/algo/ratecontrol"
)

// UpdateAction is what an UpdateFunc asks Update to do with the object it was
// given.
type UpdateAction int

const (
	// UpdateWrite writes the data returned alongside it, conditional on the
	// object not having changed since it was read.
	UpdateWrite UpdateAction = iota
	// UpdateDelete removes the object, conditional on it not having changed
	// since it was read. Update returns an empty Version for it.
	UpdateDelete
	// UpdateNone leaves the object as it is and ends the update successfully,
	// returning the version that was read, or an empty Version if the object
	// does not exist. It is how an UpdateFunc declines to write without
	// reporting a failure, and costs nothing, unlike writing back what was
	// read.
	UpdateNone
)

// UpdateFunc decides what to do with the current contents of an object. exists
// is false if the object does not exist, in which case old is nil. The data
// returned is used only for UpdateWrite.
//
// Returning an error abandons the update, which is how a condition that cannot
// be expressed by PutOptions is enforced: an UpdateFunc that inspects old and
// returns an error has refused the write having seen the value that any write
// would have been conditional on, so the refusal is as atomic as the write
// would have been. The error is returned to Update's caller unwrapped, so a
// sentinel of the caller's own reaches it intact.
//
// It is called once per attempt, immediately before the operation it asks for,
// and may be called any number of times: anything derived from the current time
// must be computed in it rather than passed into it, and anything it reports to
// its caller through a captured variable must be assigned on every call rather
// than only once. It must not retain or modify old.
type UpdateFunc func(old []byte, exists bool) (UpdateAction, []byte, error)

// DefaultUpdateAttempts is the default maximum number of attempts made by
// Update.
const DefaultUpdateAttempts = 100

type updateOptions struct {
	attempts int
	perm     fs.FileMode
	backoff  func() ratecontrol.Backoff
	op       string
}

// UpdateOption represents an option to Update.
type UpdateOption func(*updateOptions)

// WithUpdateAttempts sets the maximum number of attempts made by Update.
func WithUpdateAttempts(n int) UpdateOption {
	return func(o *updateOptions) {
		o.attempts = max(n, 1)
	}
}

// WithUpdatePerm sets the permissions used when writing the object.
func WithUpdatePerm(perm fs.FileMode) UpdateOption {
	return func(o *updateOptions) {
		o.perm = perm
	}
}

// WithUpdateOp sets the name Update uses for the operation when it reports
// that the attempt limit was exhausted, so that an operation built on Update
// is not described as an update. It is "update" by default.
func WithUpdateOp(op string) UpdateOption {
	return func(o *updateOptions) {
		o.op = op
	}
}

// WithUpdateBackoff sets the backoff taken between attempts, see
// DefaultBackoff for the default and for what is required of a replacement.
// A nil argument, or one that returns nil, selects the default.
func WithUpdateBackoff(backoff func() ratecontrol.Backoff) UpdateOption {
	return func(o *updateOptions) {
		o.backoff = backoff
	}
}

// DefaultBackoffInterval and DefaultBackoffSteps configure the backoff
// returned by DefaultBackoff: an initial delay of DefaultBackoffInterval,
// doubling on each retry up to DefaultBackoffInterval * 2^(DefaultBackoffSteps-1),
// ie. 1ms through 32ms, after which every delay is 32ms.
const (
	DefaultBackoffInterval = time.Millisecond
	DefaultBackoffSteps    = 6
)

// DefaultBackoff returns the backoff taken between attempts at a conditional
// write that lost a race, used by Update and Expiring when no other is
// supplied (see WithUpdateBackoff and WithExpiringBackoff). The first delay is
// randomized, so that clients that begin contending at the same instant do not
// retry in lockstep; the delays double from that offset and so stay spread.
//
// Its retries are unlimited, which leaves terminating the loop entirely to the
// caller: each operation has its own attempt limit (see DefaultUpdateAttempts
// and maxExpiringAttempts), and those, not the number of distinct delays, are
// what bound the retrying. A replacement that limits its own retries is
// permitted and shortens the loop accordingly: a done backoff abandons the
// operation with the same error as an exhausted attempt limit.
//
// A ratecontrol.Backoff is stateful and is not safe for concurrent use, which
// is why the options take a function rather than a value: one instance is made
// per operation, as ratecontrol's own WithBackoff and Controller.Backoff do.
func DefaultBackoff() ratecontrol.Backoff {
	return ratecontrol.NewExponentialBackoffOffset(DefaultBackoffInterval, DefaultBackoffSteps,
		ratecontrol.WithUnlimitedRetries(true))
}

// newBackoff returns an instance of the configured backoff, or of the default
// if none is configured or the configured function returns nil.
func newBackoff(fn func() ratecontrol.Backoff) ratecontrol.Backoff {
	if fn == nil {
		return DefaultBackoff()
	}
	if b := fn(); b != nil {
		return b
	}
	return DefaultBackoff()
}

// waitBackoff waits for the next backoff delay. It returns ctx's error if ctx
// is done first, and otherwise whether the backoff has reached its own retry
// limit, in which case no delay was taken and the caller must stop retrying.
// DefaultBackoff never does so, but a caller-supplied one may.
func waitBackoff(ctx context.Context, backoff ratecontrol.Backoff) (bool, error) {
	done, err := backoff.Wait(ctx, nil)
	if err != nil {
		return true, err
	}
	return done, nil
}

// updateState is the object as an attempt read it, and is what that attempt's
// operation is made conditional on.
type updateState struct {
	version Version
	exists  bool
}

// apply carries out action, conditional on st still being the object's state.
// It reports whether the operation lost a race with another writer and so may
// be retried against the object as it now stands; the error returned is then
// one wrapping ErrConflict. The Version returned is meaningful only when the
// operation succeeded.
func (o updateOptions) apply(ctx context.Context, s Store, key string, st updateState, action UpdateAction, data []byte) (Version, bool, error) {
	switch action {
	case UpdateNone:
		return st.version, false, nil
	case UpdateWrite:
		nv, err := s.Put(ctx, key, data, PutOptions{IfMatch: st.version, IfAbsent: !st.exists, Perm: o.perm})
		if err != nil {
			return "", errors.Is(err, ErrConflict), err
		}
		return nv, false, nil
	case UpdateDelete:
		if !st.exists {
			return "", false, NotExistError(key)
		}
		if err := s.Delete(ctx, key, st.version); err != nil {
			return "", errors.Is(err, ErrConflict), err
		}
		return "", false, nil
	}
	return "", false, fmt.Errorf("%w: unknown UpdateAction %d", ErrInvalidOptions, action)
}

// Update reads key, asks fn what to do with it and carries that out
// conditional on the object not having changed in between, retrying, with
// randomized backoff, when it has. It is the read-modify-write loop that
// Store's conditional operations require: the retry rebases, so fn always sees
// the current contents and the write it asks for is never applied to a value
// another writer has since replaced.
//
// It is also the loop on which the package's own compound operations are
// built, and is general enough for others: see UpdateFunc and UpdateAction for
// how to express a precondition that PutOptions cannot, a removal, or a
// decision not to write.
//
// It returns the new version of the object, or an empty Version for
// UpdateDelete and for UpdateNone on an object that does not exist. The errors
// it returns are fn's, unwrapped; the store's, for a failure that is not a
// conflict; the context's; and, if the attempt limit or the backoff's own
// retry limit is reached, an error wrapping ErrConflict.
//
// Update rebases on a concurrent write and so must not be used where one has
// to fail instead: an operation that may only proceed if a version it already
// holds is still current, such as Lease.Extend, states that version in
// PutOptions.IfMatch directly.
func Update(ctx context.Context, s Store, key string, fn UpdateFunc, opts ...UpdateOption) (Version, error) {
	o := updateOptions{attempts: DefaultUpdateAttempts, op: "update"}
	for _, apply := range opts {
		apply(&o)
	}
	backoff := newBackoff(o.backoff)
	for attempt := 1; ; attempt++ {
		old, v, err := s.Get(ctx, key)
		exists := err == nil
		if err != nil {
			if !errors.Is(err, ErrNotExist) {
				return "", err
			}
			// Store.Get is not required to return a zero Version alongside
			// ErrNotExist, and IfMatch with IfAbsent is ErrInvalidOptions.
			old, v = nil, ""
		}
		action, data, err := fn(old, exists)
		if err != nil {
			return "", err
		}
		nv, conflict, err := o.apply(ctx, s, key, updateState{version: v, exists: exists}, action, data)
		if !conflict {
			return nv, err
		}
		// The object changed between the Get above and the operation, so err
		// wraps ErrConflict and the attempt may be remade against the object
		// as it now stands.
		if attempt >= o.attempts {
			return "", abandonedError(o.op, key, attempt, err)
		}
		// A backoff that limits its own retries ends the loop as an exhausted
		// attempt limit does, reporting the conflict that was last seen.
		done, werr := waitBackoff(ctx, backoff)
		if werr != nil {
			return "", werr
		}
		if done {
			return "", abandonedError(o.op, key, attempt, err)
		}
	}
}

// abandonedError reports that op on key was given up on after attempts tries,
// the last of which failed with err. It is shared so that the operations that
// retry cannot drift in how they say the same thing.
func abandonedError(op, key string, attempts int, err error) error {
	return fmt.Errorf("objstore: %s of %q abandoned after %d attempts: %w", op, key, attempts, err)
}

// jitter returns a random duration in [d/2, d] for a positive d, and zero
// otherwise.
func jitter(d time.Duration) time.Duration {
	if d <= 0 {
		return 0
	}
	return d/2 + rand.N(d/2+1) //nolint:gosec // G404: jitter does not need a cryptographic RNG.
}

func sleep(ctx context.Context, d time.Duration) error {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}
