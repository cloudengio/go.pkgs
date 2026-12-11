// Copyright 2026 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

package objstore_test

import (
	"context"
	"errors"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"cloudeng.io/algo/ratecontrol"
	"cloudeng.io/file/objstore"
)

// countingBackoff counts the delays taken, delegating the delay and the retry
// limit to the embedded Backoff.
type countingBackoff struct {
	ratecontrol.Backoff
	waits *atomic.Int64
}

func (b countingBackoff) Wait(ctx context.Context, payload any) (bool, error) {
	done, err := b.Backoff.Wait(ctx, payload)
	if !done && err == nil {
		b.waits.Add(1)
	}
	return done, err
}

// counted returns an option-ready factory for a backoff that counts its
// delays, and the counter it adds to. under supplies the delays and the retry
// limit; ratecontrol.NoBackoff makes the retrying unlimited and immediate.
func counted(under func() ratecontrol.Backoff) (func() ratecontrol.Backoff, *atomic.Int64) {
	var waits atomic.Int64
	return func() ratecontrol.Backoff {
		return countingBackoff{Backoff: under(), waits: &waits}
	}, &waits
}

func noBackoff() ratecontrol.Backoff { return ratecontrol.NoBackoff{} }

// twoRetries returns a backoff that allows two retries and then reports that
// it is done, which must end a retry loop early.
func twoRetries() ratecontrol.Backoff {
	return ratecontrol.NewExponentialBackoff(time.Nanosecond, 2)
}

// leasePoll returns a WithLeaseBackoff option that polls at the same rate as
// DefaultLeaseBackoff but with d as its interval, so that a test waiting on a
// lease does not wait 50ms at a time.
func leasePoll(d time.Duration) objstore.LeaseOption {
	return objstore.WithLeaseBackoff(func() ratecontrol.Backoff {
		return ratecontrol.NewExponentialBackoff(d, 1,
			ratecontrol.WithRandomizedDelays(true), ratecontrol.WithUnlimitedRetries(true))
	})
}

func set(_ []byte, _ bool) (objstore.UpdateAction, []byte, error) {
	return objstore.UpdateWrite, []byte("v"), nil
}

// A backoff supplied by the caller must be the one the retry loop uses.
func TestUpdateUsesSuppliedBackoff(t *testing.T) {
	ctx := t.Context()
	s := newConflictStore(3)
	backoff, waits := counted(noBackoff)
	if _, err := objstore.Update(ctx, s, "k", set, objstore.WithUpdateBackoff(backoff)); err != nil {
		t.Fatal(err)
	}
	if got := waits.Load(); got != 3 {
		t.Errorf("took %d delays from the supplied backoff, want 3", got)
	}
	if got := s.puts.Load(); got != 4 {
		t.Errorf("made %d Puts, want 4", got)
	}
}

// A backoff that reaches its own retry limit must end the loop with the same
// error as an exhausted attempt limit, well before that limit is reached.
func TestUpdateStopsAtTheBackoffsLimit(t *testing.T) {
	ctx := t.Context()
	s := newConflictStore(-1)
	backoff, waits := counted(twoRetries)
	_, err := objstore.Update(ctx, s, "k", set,
		objstore.WithUpdateBackoff(backoff),
		objstore.WithUpdateAttempts(1000))
	if !errors.Is(err, objstore.ErrConflict) {
		t.Fatalf("Update: %v, want an error wrapping ErrConflict", err)
	}
	// Three attempts: the first, and one after each of the two retries.
	if !strings.Contains(err.Error(), "abandoned after 3 attempts") {
		t.Errorf("Update: %v, want it to report 3 attempts", err)
	}
	if got := waits.Load(); got != 2 {
		t.Errorf("took %d delays, want the backoff's 2", got)
	}
	if got := s.puts.Load(); got != 3 {
		t.Errorf("made %d Puts, want 3", got)
	}
}

// Expiring.Take retries a conditional delete, and must honour the same
// options.
func TestExpiringTakeUsesSuppliedBackoff(t *testing.T) {
	ctx := t.Context()
	s := newConflictStore(0)
	backoff, waits := counted(twoRetries)
	e := objstore.NewExpiring(s, nil, objstore.WithExpiringBackoff(backoff))
	if _, err := e.Put(ctx, "k", []byte("v"), time.Hour, objstore.PutOptions{}); err != nil {
		t.Fatal(err)
	}
	s.refuseDeletes.Store(true)
	_, err := e.Take(ctx, "k")
	if !errors.Is(err, objstore.ErrConflict) {
		t.Fatalf("Take: %v, want an error wrapping ErrConflict", err)
	}
	if !strings.Contains(err.Error(), "abandoned after 3 attempts") {
		t.Errorf("Take: %v, want it to report 3 attempts", err)
	}
	if got := waits.Load(); got != 2 {
		t.Errorf("took %d delays, want the backoff's 2", got)
	}
}

// Expiring.Put's retry loop takes its backoff at the top, so its count of
// attempts must still agree with the number of Puts it made.
func TestExpiringPutStopsAtTheBackoffsLimit(t *testing.T) {
	ctx := t.Context()
	s := newConflictStore(-1)
	backoff, waits := counted(twoRetries)
	e := objstore.NewExpiring(s, nil, objstore.WithExpiringBackoff(backoff))
	// IfAbsent is what makes Put retry; Get sees no object, so each attempt
	// is a single refused Put.
	_, err := e.Put(ctx, "k", []byte("v"), time.Hour, objstore.PutOptions{IfAbsent: true})
	if !errors.Is(err, objstore.ErrConflict) {
		t.Fatalf("Put: %v, want an error wrapping ErrConflict", err)
	}
	if !strings.Contains(err.Error(), "abandoned after 3 attempts") {
		t.Errorf("Put: %v, want it to report 3 attempts", err)
	}
	if got := waits.Load(); got != 2 {
		t.Errorf("took %d delays, want the backoff's 2", got)
	}
}

// A nil option, or one whose function returns nil, must select the default
// rather than panicking or disabling the backoff.
func TestNilBackoffOptionUsesTheDefault(t *testing.T) {
	ctx := t.Context()
	for _, tc := range []struct {
		name   string
		option objstore.UpdateOption
	}{
		{"NoOption", nil},
		{"NilFunc", objstore.WithUpdateBackoff(nil)},
		{"NilBackoff", objstore.WithUpdateBackoff(func() ratecontrol.Backoff { return nil })},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := newConflictStore(2)
			var opts []objstore.UpdateOption
			if tc.option != nil {
				opts = append(opts, tc.option)
			}
			if _, err := objstore.Update(ctx, s, "k", set, opts...); err != nil {
				t.Fatal(err)
			}
			if got := s.puts.Load(); got != 3 {
				t.Errorf("made %d Puts, want 3", got)
			}
		})
	}
}

// DefaultBackoff must be unlimited, so that the attempt limits of Update and
// Expiring, rather than the backoff, are what bound their loops.
func TestDefaultBackoffIsUnlimited(t *testing.T) {
	ctx := t.Context()
	b := objstore.DefaultBackoff()
	// More retries than DefaultBackoffSteps, with a context that is not done.
	for i := range objstore.DefaultBackoffSteps * 2 {
		done, err := b.Wait(ctx, nil)
		if done || err != nil {
			t.Fatalf("retry %d: Wait = %v, %v, want false, nil", i, done, err)
		}
	}
	if b.Done() {
		t.Error("DefaultBackoff reported that it is done")
	}
}

// DefaultBackoff must rerandomize every delay rather than only the first, so
// that contenders which draw similar first delays do not then retry in step.
// The delays themselves cannot be observed through the Backoff interface, so
// this asserts the implementation that ratecontrol documents as providing
// them: ratecontrol.WithRandomizedOffset alone would satisfy every other test
// here whilst leaving the delays after the first in lockstep.
func TestDefaultBackoffRerandomizesEveryDelay(t *testing.T) {
	if _, ok := objstore.DefaultBackoff().(*ratecontrol.ExponentialBackoffJitter); !ok {
		t.Errorf("DefaultBackoff returned %T, want a *ratecontrol.ExponentialBackoffJitter", objstore.DefaultBackoff())
	}
}

// Acquire must take its wait from the supplied backoff, and a backoff that
// limits its own retries must bound the wait and report why it gave up rather
// than waiting for the context.
func TestAcquireUsesSuppliedBackoff(t *testing.T) {
	ctx := t.Context()
	s := objstore.NewMemory()
	held, err := objstore.TryAcquire(ctx, s, "lease", time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	defer held.Release(ctx) //nolint:errcheck // the lease is only held to be waited on.
	backoff, waits := counted(twoRetries)
	// ctx has no deadline, so only the backoff can end this.
	_, err = objstore.Acquire(ctx, s, "lease", time.Minute, objstore.WithLeaseBackoff(backoff))
	if !errors.Is(err, objstore.ErrLeaseHeld) {
		t.Errorf("Acquire: got %v, want an error wrapping ErrLeaseHeld", err)
	}
	if got := waits.Load(); got != 2 {
		t.Errorf("took %d delays, want 2", got)
	}
}

// A nil option, or one whose function returns nil, must select the default,
// which is unlimited: the wait then ends only with the context.
func TestNilLeaseBackoffUsesTheDefault(t *testing.T) {
	ctx := t.Context()
	for _, tc := range []struct {
		name   string
		option objstore.LeaseOption
	}{
		{"NoOption", nil},
		{"NilFunc", objstore.WithLeaseBackoff(nil)},
		{"NilBackoff", objstore.WithLeaseBackoff(func() ratecontrol.Backoff { return nil })},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := objstore.NewMemory()
			held, err := objstore.TryAcquire(ctx, s, "lease", time.Minute)
			if err != nil {
				t.Fatal(err)
			}
			defer held.Release(ctx) //nolint:errcheck // as above.
			opts := []objstore.LeaseOption{}
			if tc.option != nil {
				opts = append(opts, tc.option)
			}
			cctx, cancel := context.WithTimeout(ctx, 20*time.Millisecond)
			defer cancel()
			if _, err := objstore.Acquire(cctx, s, "lease", time.Minute, opts...); !errors.Is(err, context.DeadlineExceeded) {
				t.Errorf("Acquire: got %v, want DeadlineExceeded", err)
			}
		})
	}
}

// DefaultLeaseBackoff must be unlimited, so that Acquire waits until it holds
// the lease or its context is done.
func TestDefaultLeaseBackoffIsUnlimited(t *testing.T) {
	ctx := t.Context()
	b := objstore.DefaultLeaseBackoff()
	for i := range 4 {
		done, err := b.Wait(ctx, nil)
		if done || err != nil {
			t.Fatalf("retry %d: Wait = %v, %v, want false, nil", i, done, err)
		}
	}
	if b.Done() {
		t.Error("DefaultLeaseBackoff reported that it is done")
	}
}

// UpdateNone must end the update successfully without writing, returning the
// version that was read.
func TestUpdateNone(t *testing.T) {
	ctx := t.Context()
	s := newConflictStore(0)
	v, err := objstore.Update(ctx, s, "k", set)
	if err != nil {
		t.Fatal(err)
	}
	again, err := objstore.Update(ctx, s, "k", func(old []byte, exists bool) (objstore.UpdateAction, []byte, error) {
		if !exists || string(old) != "v" {
			t.Errorf("fn saw %q, exists=%v", old, exists)
		}
		return objstore.UpdateNone, nil, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if again != v {
		t.Errorf("UpdateNone returned version %q, want the one read, %q", again, v)
	}
	if got := s.puts.Load(); got != 1 {
		t.Errorf("made %d Puts, want the 1 from the first update", got)
	}
	// On an object that does not exist it reports an empty Version.
	if v, err := objstore.Update(ctx, s, "absent", func([]byte, bool) (objstore.UpdateAction, []byte, error) {
		return objstore.UpdateNone, nil, nil
	}); err != nil || v != "" {
		t.Errorf("UpdateNone on a missing object: %q, %v", v, err)
	}
}

// UpdateDelete must remove the object conditionally, and report ErrNotExist
// rather than removing anything when there is nothing there.
func TestUpdateDelete(t *testing.T) {
	ctx := t.Context()
	s := newConflictStore(0)
	if _, err := objstore.Update(ctx, s, "k", set); err != nil {
		t.Fatal(err)
	}
	remove := func([]byte, bool) (objstore.UpdateAction, []byte, error) {
		return objstore.UpdateDelete, nil, nil
	}
	if v, err := objstore.Update(ctx, s, "k", remove); err != nil || v != "" {
		t.Fatalf("UpdateDelete: %q, %v", v, err)
	}
	if _, _, err := s.Get(ctx, "k"); !errors.Is(err, objstore.ErrNotExist) {
		t.Errorf("object survived UpdateDelete: %v", err)
	}
	if _, err := objstore.Update(ctx, s, "k", remove); !errors.Is(err, objstore.ErrNotExist) {
		t.Errorf("UpdateDelete on a missing object: %v", err)
	}
}

// An error from the UpdateFunc must reach the caller unwrapped, so that a
// sentinel of its own survives, and must abandon the update without writing.
func TestUpdateFuncErrorIsNotWrapped(t *testing.T) {
	ctx := t.Context()
	s := newConflictStore(0)
	refuse := errors.New("refused")
	for _, action := range []objstore.UpdateAction{objstore.UpdateNone, objstore.UpdateWrite, objstore.UpdateDelete} {
		err := func() error {
			_, err := objstore.Update(ctx, s, "k", func([]byte, bool) (objstore.UpdateAction, []byte, error) {
				return action, []byte("x"), refuse
			})
			return err
		}()
		if !errors.Is(err, refuse) {
			t.Errorf("action %v: %v, want the fn's error", action, err)
		}
	}
	if got := s.puts.Load(); got != 0 {
		t.Errorf("made %d Puts despite the fn refusing", got)
	}
}

// An action Update does not know must be reported rather than silently
// treated as one it does.
func TestUpdateUnknownAction(t *testing.T) {
	ctx := t.Context()
	s := newConflictStore(0)
	_, err := objstore.Update(ctx, s, "k", func([]byte, bool) (objstore.UpdateAction, []byte, error) {
		return objstore.UpdateAction(99), nil, nil
	})
	if !errors.Is(err, objstore.ErrInvalidOptions) {
		t.Errorf("unknown action: %v, want an error wrapping ErrInvalidOptions", err)
	}
	if got := s.puts.Load(); got != 0 {
		t.Errorf("made %d Puts for an unknown action", got)
	}
}
