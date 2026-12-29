// Copyright 2026 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

package lockedfile

import (
	"context"
	"errors"
	"os"

	"cloudeng.io/algo/ratecontrol"
)

// The Backoff functions retry their Try counterparts, waiting for the delays
// of backoff between attempts, which unlike the blocking functions allows
// the wait to be bounded and to be canceled. They return ok=false and a nil
// error if backoff is exhausted before the lock is acquired, and ctx.Err() if
// ctx is done first. Polling is not fair: a caller that arrives later may
// acquire the lock ahead of earlier ones, and the lock may be acquired up to
// one delay after it is released.

// retry calls try, until it succeeds or fails, waiting as per backoff.
func retry[T any](ctx context.Context, backoff ratecontrol.Backoff, try func() (T, bool, error)) (T, bool, error) {
	var (
		zero   T
		result T
	)
	err := ratecontrol.WaitForBackoff(ctx, backoff, func(context.Context) (bool, error) {
		v, ok, err := try()
		if err != nil {
			return true, err
		}
		if ok {
			result = v
		}
		return ok, nil
	})
	switch {
	case err == nil:
		return result, true, nil
	case errors.Is(err, ratecontrol.ErrBackoffExhausted):
		return zero, false, nil
	}
	return zero, false, err
}

// OpenFileBackoff is like TryOpenFile but retries as described above.
func OpenFileBackoff(ctx context.Context, backoff ratecontrol.Backoff, name string, flag int, perm os.FileMode) (*File, bool, error) {
	return retry(ctx, backoff, func() (*File, bool, error) {
		return TryOpenFile(name, flag, perm)
	})
}

// EditBackoff is like TryEdit but retries as described above.
func EditBackoff(ctx context.Context, backoff ratecontrol.Backoff, name string) (*File, bool, error) {
	return OpenFileBackoff(ctx, backoff, name, os.O_RDWR|os.O_CREATE, 0666)
}

// LockBackoff is like TryLock but retries as described above.
func (mu *Mutex) LockBackoff(ctx context.Context, backoff ratecontrol.Backoff) (unlock func(), ok bool, err error) {
	return retry(ctx, backoff, mu.TryLock)
}

// RLockBackoff is like TryRLock but retries as described above.
func (mu *Mutex) RLockBackoff(ctx context.Context, backoff ratecontrol.Backoff) (unlock func(), ok bool, err error) {
	return retry(ctx, backoff, mu.TryRLock)
}

// RLockCreateBackoff is like TryRLockCreate but retries as described above.
func (mu *Mutex) RLockCreateBackoff(ctx context.Context, backoff ratecontrol.Backoff) (unlock func(), ok bool, err error) {
	return retry(ctx, backoff, mu.TryRLockCreate)
}
