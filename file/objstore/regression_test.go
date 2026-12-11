// Copyright 2026 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

package objstore_test

import (
	"context"
	"errors"
	"path/filepath"
	"sync"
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
				_ = l.Extend(ctx, time.Hour)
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
	cs := &conflictStore{Memory: objstore.NewMemory()}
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
