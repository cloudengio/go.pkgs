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
)

// UpdateFunc computes the new contents of an object from its current
// contents. exists is false if the object does not exist. Returning an
// error abandons the update. It may be called multiple times and must not
// retain or modify old.
type UpdateFunc func(old []byte, exists bool) ([]byte, error)

// DefaultUpdateAttempts is the default maximum number of attempts made by
// Update.
const DefaultUpdateAttempts = 100

type updateOptions struct {
	attempts int
	perm     fs.FileMode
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

const (
	minBackoff = time.Millisecond
	maxBackoff = 50 * time.Millisecond
)

// Update atomically replaces the contents of key with the result of fn
// applied to its current contents, retrying, with randomized backoff, when
// a concurrent update intervenes. It returns the new version of the object,
// the error returned by fn, the context's error or, if the maximum number of
// attempts is exhausted, an error wrapping ErrConflict.
func Update(ctx context.Context, s Store, key string, fn UpdateFunc, opts ...UpdateOption) (Version, error) {
	o := updateOptions{attempts: DefaultUpdateAttempts}
	for _, fn := range opts {
		fn(&o)
	}
	backoff := minBackoff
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
		data, err := fn(old, exists)
		if err != nil {
			return "", err
		}
		nv, err := s.Put(ctx, key, data, PutOptions{IfMatch: v, IfAbsent: !exists, Perm: o.perm})
		if err == nil {
			return nv, nil
		}
		if !errors.Is(err, ErrConflict) {
			return "", err
		}
		if attempt >= o.attempts {
			return "", fmt.Errorf("objstore: update of %q abandoned after %d attempts: %w", key, attempt, err)
		}
		var serr error
		if backoff, serr = nextBackoff(ctx, backoff); serr != nil {
			return "", serr
		}
	}
}

func nextBackoff(ctx context.Context, backoff time.Duration) (time.Duration, error) {
	if err := sleep(ctx, jitter(backoff)); err != nil {
		return 0, err
	}
	return min(backoff*2, maxBackoff), nil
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
