// Copyright 2026 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

package objstore_test

import (
	"context"
	"errors"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"cloudeng.io/file/objstore"
)

// A Lease is extended on a timer whilst it is used, and released, elsewhere:
// the pattern that leases exist for. Run under -race.
func TestLeaseConcurrentUse(t *testing.T) {
	ctx := t.Context()
	for range 20 {
		s := objstore.NewMemory()
		l, err := objstore.TryAcquire(ctx, s, "lock", time.Hour)
		if err != nil {
			t.Fatal(err)
		}
		var wg sync.WaitGroup
		wg.Add(3)
		renew := func() {
			defer wg.Done()
			for range 20 {
				// Serialized by the lease, so each Extend sees the version the
				// previous one wrote and cannot conflict.
				if err := l.Extend(ctx, time.Hour); err != nil {
					t.Errorf("Extend under concurrent use: %v", err)
					return
				}
			}
		}
		go renew()
		go renew()
		go func() {
			defer wg.Done()
			for range 20 {
				_ = l.Expires()
				_ = l.Key()
			}
		}()
		wg.Wait()
		if err := l.Release(ctx); err != nil {
			t.Errorf("Release after concurrent extends: %v", err)
		}
	}
}

// A failed Extend must not advance the expiry that Expires reports: a renewer
// that believes it holds a lease for another ttl, when the store has given
// the key to another owner, is the failure leases exist to prevent.
func TestLeaseExtendFailureDoesNotAdvanceExpiry(t *testing.T) {
	ctx := t.Context()
	s := objstore.NewMemory()
	clock := newFakeClock()
	l, err := objstore.TryAcquire(ctx, s, "lock", time.Minute, objstore.WithLeaseClock(clock.Now))
	if err != nil {
		t.Fatal(err)
	}
	before := l.Expires()

	// Another owner takes the key over.
	if _, err := s.Put(ctx, "lock", []byte(`{"owner":"other","expires":"2099-01-01T00:00:00Z"}`), objstore.PutOptions{}); err != nil {
		t.Fatal(err)
	}
	if err := l.Extend(ctx, time.Hour); !errors.Is(err, objstore.ErrLeaseLost) {
		t.Fatalf("Extend: got %v, want ErrLeaseLost", err)
	}
	if after := l.Expires(); !after.Equal(before) {
		t.Errorf("Expires advanced by %v after a failed Extend: %v -> %v", after.Sub(before), before, after)
	}
}

// TryAcquire must not report ErrLeaseHeld when no lease is held and its
// conditional writes merely lost races: the caller would wait for a holder
// that does not exist.
func TestTryAcquireContentionIsNotLeaseHeld(t *testing.T) {
	ctx := t.Context()
	// Each Put reports a conflict, as it would if another writer always won,
	// and the key never exists, so no lease is ever held.
	cs := newConflictStore(-1)
	_, err := objstore.TryAcquire(ctx, cs, "lock", time.Minute)
	if errors.Is(err, objstore.ErrLeaseHeld) {
		t.Errorf("contention reported as ErrLeaseHeld: %v", err)
	}
	if !errors.Is(err, objstore.ErrConflict) {
		t.Errorf("got %v, want an error wrapping ErrConflict", err)
	}
}

// Expiring.Take must not remove an object whose contents it refuses to
// return: doing so destroys data and hands it to nobody.
func TestExpiringTakePreservesRefusedObjects(t *testing.T) {
	ctx := t.Context()
	for _, tc := range []struct {
		name    string
		write   func(ctx context.Context, s *objstore.Memory, e *objstore.Expiring) error
		advance time.Duration
		want    error
	}{
		{
			name: "not written by Expiring",
			write: func(ctx context.Context, s *objstore.Memory, _ *objstore.Expiring) error {
				_, err := s.Put(ctx, "k", []byte("written by something else"), objstore.PutOptions{})
				return err
			},
			want: objstore.ErrNotExpiring,
		},
		{
			name: "expired",
			write: func(ctx context.Context, _ *objstore.Memory, e *objstore.Expiring) error {
				_, err := e.Put(ctx, "k", []byte("payload"), time.Minute, objstore.PutOptions{})
				return err
			},
			advance: 2 * time.Minute,
			want:    objstore.ErrNotExist,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := objstore.NewMemory()
			clock := newFakeClock()
			e := objstore.NewExpiring(s, clock.Now)
			if err := tc.write(ctx, s, e); err != nil {
				t.Fatal(err)
			}
			clock.Advance(tc.advance)
			data, err := e.Take(ctx, "k")
			if !errors.Is(err, tc.want) {
				t.Fatalf("Take: got %v, want %v", err, tc.want)
			}
			if data != nil {
				t.Errorf("Take returned %q with an error", data)
			}
			// An expired object may be reclaimed, since its contents are
			// never returned to anyone; one that Take refuses to decode must
			// survive, exactly as Expiring.Get leaves it.
			if tc.want == objstore.ErrNotExpiring && s.Len() != 1 {
				t.Errorf("Take destroyed an object it refused: store holds %d objects", s.Len())
			}
		})
	}
}

// Two callers taking the same object must not both be given it.
func TestExpiringTakeIsExclusive(t *testing.T) {
	ctx := t.Context()
	s := objstore.NewMemory()
	e := objstore.NewExpiring(s, nil)
	if _, err := e.Put(ctx, "k", []byte("payload"), time.Hour, objstore.PutOptions{}); err != nil {
		t.Fatal(err)
	}
	var (
		mu    sync.Mutex
		taken int
		wg    sync.WaitGroup
	)
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			data, err := e.Take(ctx, "k")
			if err != nil {
				return
			}
			mu.Lock()
			defer mu.Unlock()
			taken++
			if string(data) != "payload" {
				t.Errorf("Take returned %q", data)
			}
		}()
	}
	wg.Wait()
	if taken != 1 {
		t.Errorf("object taken %d times, want 1", taken)
	}
}

func TestFileLocker(t *testing.T) {
	ctx := t.Context()
	dir := filepath.Join(t.TempDir(), "locks")
	l, err := objstore.NewFileLocker(dir)
	if err != nil {
		t.Fatal(err)
	}
	// A key that is neither a valid Store key nor a usable file name.
	const key = "../../not/a/path\x00"
	unlock, err := l.Lock(ctx, key)
	if err != nil {
		t.Fatal(err)
	}

	// A second Locker over the same directory excludes the first, and gives
	// up when its context is done rather than blocking forever.
	other, err := objstore.NewFileLocker(dir)
	if err != nil {
		t.Fatal(err)
	}
	cctx, cancel := context.WithTimeout(ctx, 50*time.Millisecond)
	defer cancel()
	if _, err := other.Lock(cctx, key); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("Lock whilst held: got %v, want DeadlineExceeded", err)
	}

	if err := unlock(ctx); err != nil {
		t.Errorf("unlock: %v", err)
	}
	unlock2, err := other.Lock(ctx, key)
	if err != nil {
		t.Fatalf("Lock after release: %v", err)
	}
	if err := unlock2(ctx); err != nil {
		t.Errorf("unlock: %v", err)
	}
}

func TestFileLockerExcludesConcurrentHolders(t *testing.T) {
	ctx := t.Context()
	l, err := objstore.NewFileLocker(filepath.Join(t.TempDir(), "locks"))
	if err != nil {
		t.Fatal(err)
	}
	var (
		wg      sync.WaitGroup
		mu      sync.Mutex
		held    int
		maxHeld int
	)
	for range 16 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			unlock, err := l.Lock(ctx, "k")
			if err != nil {
				t.Error(err)
				return
			}
			mu.Lock()
			held++
			maxHeld = max(maxHeld, held)
			mu.Unlock()
			time.Sleep(time.Millisecond)
			mu.Lock()
			held--
			mu.Unlock()
			if err := unlock(ctx); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	if maxHeld != 1 {
		t.Errorf("%d holders at once, want 1", maxHeld)
	}
}

// slowClockStore advances a fake clock on every store operation, standing in
// for a store whose round-trips take real time. Leases must measure their ttl
// from the write that commits them, not from before the operations that lead
// up to it, so a lease taken or extended through this store must still have
// time left on it.
type slowClockStore struct {
	*objstore.Memory
	clock *fakeClock
	delay time.Duration
}

func (s *slowClockStore) tick() { s.clock.Advance(s.delay) }

func (s *slowClockStore) Get(ctx context.Context, key string) ([]byte, objstore.Version, error) {
	defer s.tick()
	return s.Memory.Get(ctx, key)
}

func (s *slowClockStore) Put(ctx context.Context, key string, data []byte, opts objstore.PutOptions) (objstore.Version, error) {
	defer s.tick()
	return s.Memory.Put(ctx, key, data, opts)
}

func (s *slowClockStore) Delete(ctx context.Context, key string, ifMatch objstore.Version) error {
	defer s.tick()
	return s.Memory.Delete(ctx, key, ifMatch)
}

// A lease's ttl must run from the instant the store accepts the record, not
// from before the operations that lead up to it: a ttl shorter than those take
// used to be recorded as already expired.
func TestLeaseExpiryMeasuredFromTheCommittingWrite(t *testing.T) {
	ctx := t.Context()
	clock := newFakeClock()
	// Each operation consumes a third of the ttl, so the operations an
	// acquisition needs would exhaust it if the expiry were stamped up front.
	const ttl = 300 * time.Millisecond
	s := &slowClockStore{Memory: objstore.NewMemory(), clock: clock, delay: ttl / 3}
	opt := objstore.WithLeaseClock(clock.Now)

	// An expired lease held by somebody else, so that acquiring it takes the
	// read-then-conditional-write path rather than a plain create.
	if _, err := objstore.TryAcquire(ctx, s, "lock", time.Nanosecond, opt); err != nil {
		t.Fatal(err)
	}
	clock.Advance(time.Second)

	before := clock.Now()
	l, err := objstore.TryAcquire(ctx, s, "lock", ttl, opt)
	if err != nil {
		t.Fatal(err)
	}
	expires := l.Expires()
	if !expires.After(clock.Now()) {
		t.Errorf("TryAcquire returned a lease expiring at %v, already past %v", expires, clock.Now())
	}
	// The exact invariant, rather than merely that some time is left: the ttl
	// must have been added to a clock read after the store operations that
	// precede the write, so the expiry is strictly later than it would be had
	// it been computed on entry. This is what fails if the record is encoded
	// once up front rather than once per attempt, immediately before the Put.
	if deadline := before.Add(ttl); !expires.After(deadline) {
		t.Errorf("lease expires at %v, not after %v: the ttl was measured from before the read, not from the committing write", expires, deadline)
	}

	// The same for Extend, which costs one operation.
	if err := l.Extend(ctx, ttl); err != nil {
		t.Fatal(err)
	}
	if expires := l.Expires(); !expires.After(clock.Now()) {
		t.Errorf("Extend left the lease expiring at %v, already past %v", expires, clock.Now())
	}
}

// Expires must not block on the store, so that it is safe to call from a
// renewal timer whilst another goroutine is extending the lease.
func TestLeaseExpiresDoesNotBlockOnTheStore(t *testing.T) {
	ctx := t.Context()
	release := make(chan struct{})
	s := &blockingStore{Memory: objstore.NewMemory(), release: release, entered: make(chan struct{}, 1)}
	l, err := objstore.TryAcquire(ctx, s, "lock", time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	s.block.Store(true)
	extended := make(chan error, 1)
	go func() { extended <- l.Extend(ctx, time.Hour) }()
	// Wait until Extend is inside the store, then read the expiry: it must
	// come back rather than waiting for the Put to finish.
	<-s.entered
	done := make(chan time.Time, 1)
	go func() { done <- l.Expires() }()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Error("Expires blocked while a concurrent Extend was in the store")
	}
	close(release)
	if err := <-extended; err != nil {
		t.Errorf("Extend: %v", err)
	}
}

// blockingStore holds Put inside the store until released.
type blockingStore struct {
	*objstore.Memory
	block   atomic.Bool
	entered chan struct{}
	release chan struct{}
}

func (s *blockingStore) Put(ctx context.Context, key string, data []byte, opts objstore.PutOptions) (objstore.Version, error) {
	if s.block.Load() {
		s.entered <- struct{}{}
		<-s.release
	}
	return s.Memory.Put(ctx, key, data, opts)
}
