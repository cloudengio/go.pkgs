// Copyright 2026 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

package objstore_test

import (
	"context"
	"errors"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"cloudeng.io/file/objstore"
)

func TestValidateKey(t *testing.T) {
	for _, k := range []string{"a", "a/b", "a.b/c-d_e", "x/y/z."} {
		if err := objstore.ValidateKey(k); err != nil {
			t.Errorf("%q: %v", k, err)
		}
	}
	for _, k := range []string{"", "/", "/a", "a/", "a//b", ".", "..", "a/..", ".a", "a/.b", "a\\b", "a\x00"} {
		if err := objstore.ValidateKey(k); !errors.Is(err, objstore.ErrInvalidKey) {
			t.Errorf("%q: %v", k, err)
		}
	}
}

func TestHashedKey(t *testing.T) {
	seen := map[string]bool{}
	for _, parts := range [][]string{
		{"a-b", "c"}, {"a", "b-c"}, {"a/b"}, {"a b"}, {"a_b"}, {"a", "b"}, {"ab"},
		{".."}, {""}, {}, {"", ""}, {strings.Repeat("x", 200)}, {"émoji🙂"},
	} {
		k := objstore.HashedKey("tokens", parts...)
		if err := objstore.ValidateKey(k); err != nil {
			t.Errorf("%q: invalid key %q: %v", parts, k, err)
		}
		if !strings.HasPrefix(k, "tokens/") || strings.Count(k, "/") != 1 {
			t.Errorf("%q: key %q is not a single segment below the prefix", parts, k)
		}
		if seen[k] {
			t.Errorf("%q: duplicate key %q", parts, k)
		}
		seen[k] = true
	}
	if k := objstore.HashedKey("", "google", "alice"); !strings.HasPrefix(k, "google_alice-") || strings.Contains(k, "/") {
		t.Errorf("unexpected key %q", k)
	}
	if k1, k2 := objstore.HashedKey("p", "x"), objstore.HashedKey("p", "x"); k1 != k2 {
		t.Error("HashedKey is not deterministic")
	}
}

// conflictStore returns ErrConflict from the first refusePuts calls to Put, or
// from every one of them if refusePuts is negative, and from every Delete
// whilst refuseDeletes is set. It drives a retry loop deterministically,
// without needing concurrency to provoke a conflict.
type conflictStore struct {
	*objstore.Memory
	refusePuts    atomic.Int64
	refuseDeletes atomic.Bool
	puts, deletes atomic.Int64
}

// newConflictStore returns a conflictStore that refuses the first refusePuts
// calls to Put, or every one of them if refusePuts is negative.
func newConflictStore(refusePuts int64) *conflictStore {
	s := &conflictStore{Memory: objstore.NewMemory()}
	s.refusePuts.Store(refusePuts)
	return s
}

func (c *conflictStore) Put(ctx context.Context, key string, data []byte, opts objstore.PutOptions) (objstore.Version, error) {
	c.puts.Add(1)
	if n := c.refusePuts.Load(); n < 0 || c.refusePuts.Add(-1) >= 0 {
		return "", objstore.ConflictError(key, "refused by conflictStore")
	}
	return c.Memory.Put(ctx, key, data, opts)
}

func (c *conflictStore) Delete(ctx context.Context, key string, ifMatch objstore.Version) error {
	c.deletes.Add(1)
	if c.refuseDeletes.Load() {
		return objstore.ConflictError(key, "refused by conflictStore")
	}
	return c.Memory.Delete(ctx, key, ifMatch)
}

func TestUpdateErrors(t *testing.T) {
	ctx := t.Context()
	s := objstore.NewMemory()
	abort := errors.New("abort")
	if _, err := objstore.Update(ctx, s, "k", func([]byte, bool) (objstore.UpdateAction, []byte, error) {
		return objstore.UpdateNone, nil, abort
	}); !errors.Is(err, abort) {
		t.Errorf("fn error: %v", err)
	}
	if _, _, err := s.Get(ctx, "k"); !errors.Is(err, objstore.ErrNotExist) {
		t.Errorf("aborted update wrote the object: %v", err)
	}
	cs := newConflictStore(-1)
	write := func([]byte, bool) (objstore.UpdateAction, []byte, error) {
		return objstore.UpdateWrite, []byte("x"), nil
	}
	if _, err := objstore.Update(ctx, cs, "k", write, objstore.WithUpdateAttempts(3)); !errors.Is(err, objstore.ErrConflict) || cs.puts.Load() != 3 {
		t.Errorf("exhausted attempts: %v after %d Puts", err, cs.puts.Load())
	}
	cctx, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := objstore.Update(cctx, cs, "k", write); !errors.Is(err, context.Canceled) {
		t.Errorf("canceled context: %v", err)
	}
	if _, err := objstore.Update(ctx, s, "../k", write); !errors.Is(err, objstore.ErrInvalidKey) {
		t.Errorf("invalid key: %v", err)
	}
}

type fakeClock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *fakeClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *fakeClock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}

func newFakeClock() *fakeClock {
	return &fakeClock{now: time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC)}
}

func TestLease(t *testing.T) {
	ctx := t.Context()
	s := objstore.NewMemory()
	clock := newFakeClock()
	opt := objstore.WithLeaseClock(clock.Now)

	l1, err := objstore.TryAcquire(ctx, s, "leases/x", time.Minute, opt)
	if err != nil {
		t.Fatal(err)
	}
	if l1.Key() != "leases/x" || !l1.Expires().Equal(clock.Now().Add(time.Minute)) {
		t.Errorf("lease %q expires %v", l1.Key(), l1.Expires())
	}
	if _, err := objstore.TryAcquire(ctx, s, "leases/x", time.Minute, opt); !errors.Is(err, objstore.ErrLeaseHeld) {
		t.Fatalf("second TryAcquire: %v", err)
	}
	if err := l1.Extend(ctx, 2*time.Minute); err != nil {
		t.Fatal(err)
	}
	clock.Advance(90 * time.Second)
	if _, err := objstore.TryAcquire(ctx, s, "leases/x", time.Minute, opt); !errors.Is(err, objstore.ErrLeaseHeld) {
		t.Fatalf("TryAcquire of extended lease: %v", err)
	}
	// Once expired, the lease is taken over and the original owner has
	// lost it.
	clock.Advance(time.Minute)
	l2, err := objstore.TryAcquire(ctx, s, "leases/x", time.Minute, opt)
	if err != nil {
		t.Fatalf("TryAcquire of expired lease: %v", err)
	}
	if err := l1.Extend(ctx, time.Minute); !errors.Is(err, objstore.ErrLeaseLost) {
		t.Errorf("Extend of lost lease: %v", err)
	}
	if err := l1.Release(ctx); !errors.Is(err, objstore.ErrLeaseLost) {
		t.Errorf("Release of lost lease: %v", err)
	}
	if err := l2.Release(ctx); err != nil {
		t.Fatal(err)
	}
	if err := l2.Release(ctx); !errors.Is(err, objstore.ErrLeaseLost) {
		t.Errorf("second Release: %v", err)
	}
	// An unreadable lease record does not block acquisition.
	if _, err := s.Put(ctx, "leases/bad", []byte("not json"), objstore.PutOptions{}); err != nil {
		t.Fatal(err)
	}
	if _, err := objstore.TryAcquire(ctx, s, "leases/bad", time.Minute, opt); err != nil {
		t.Errorf("TryAcquire over corrupt record: %v", err)
	}
}

func TestAcquireExcludes(t *testing.T) {
	ctx := t.Context()
	s := objstore.NewMemory()
	var (
		wg     sync.WaitGroup
		inside atomic.Int32
		total  atomic.Int32
	)
	for range 8 {
		wg.Go(func() {
			for range 5 {
				l, err := objstore.Acquire(ctx, s, "lease", time.Minute, objstore.WithLeasePollInterval(time.Millisecond))
				if err != nil {
					t.Error(err)
					return
				}
				if n := inside.Add(1); n != 1 {
					t.Errorf("%d holders of the lease", n)
				}
				total.Add(1)
				inside.Add(-1)
				if err := l.Release(ctx); err != nil {
					t.Error(err)
					return
				}
			}
		})
	}
	wg.Wait()
	if total.Load() != 40 {
		t.Errorf("lease acquired %d times, want 40", total.Load())
	}
	l, err := objstore.TryAcquire(ctx, s, "lease", time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	defer l.Release(ctx) //nolint:errcheck
	cctx, cancel := context.WithTimeout(ctx, 20*time.Millisecond)
	defer cancel()
	if _, err := objstore.Acquire(cctx, s, "lease", time.Minute); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("Acquire of held lease: %v", err)
	}
}

func TestExpiring(t *testing.T) {
	ctx := t.Context()
	s := objstore.NewMemory()
	clock := newFakeClock()
	e := objstore.NewExpiring(s, clock.Now)
	if e.Store() != s {
		t.Error("Store() does not return the underlying store")
	}

	if _, err := e.Put(ctx, "st/a", []byte("a"), time.Minute, objstore.PutOptions{IfAbsent: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := e.Put(ctx, "st/a", []byte("a2"), time.Minute, objstore.PutOptions{IfAbsent: true}); !errors.Is(err, objstore.ErrConflict) {
		t.Errorf("IfAbsent over live object: %v", err)
	}
	if _, err := e.Put(ctx, "st/forever", []byte("f"), 0, objstore.PutOptions{}); err != nil {
		t.Fatal(err)
	}
	data, _, expires, err := e.Get(ctx, "st/a")
	if err != nil || string(data) != "a" || !expires.Equal(clock.Now().Add(time.Minute)) {
		t.Fatalf("Get: %q, %v, %v", data, expires, err)
	}

	clock.Advance(time.Minute)
	if _, _, _, err := e.Get(ctx, "st/a"); !errors.Is(err, objstore.ErrNotExist) {
		t.Errorf("Get of expired object: %v", err)
	}
	if s.Len() != 1 {
		t.Errorf("expired object not deleted by Get: %d objects", s.Len())
	}
	if data, _, expires, err := e.Get(ctx, "st/forever"); err != nil || string(data) != "f" || !expires.IsZero() {
		t.Errorf("Get of object without expiry: %q, %v, %v", data, expires, err)
	}

}

func TestExpiringTakeAndIfAbsent(t *testing.T) {
	ctx := t.Context()
	clock := newFakeClock()
	e := objstore.NewExpiring(objstore.NewMemory(), clock.Now)
	// IfAbsent replaces expired objects; Take ignores them.
	if _, err := e.Put(ctx, "st/b", []byte("b"), time.Second, objstore.PutOptions{}); err != nil {
		t.Fatal(err)
	}
	clock.Advance(time.Second)
	if _, err := e.Put(ctx, "st/b", []byte("b2"), time.Minute, objstore.PutOptions{IfAbsent: true}); err != nil {
		t.Errorf("IfAbsent over expired object: %v", err)
	}
	if data, err := e.Take(ctx, "st/b"); err != nil || string(data) != "b2" {
		t.Errorf("Take: %q, %v", data, err)
	}
	if _, err := e.Put(ctx, "st/c", []byte("c"), time.Second, objstore.PutOptions{}); err != nil {
		t.Fatal(err)
	}
	clock.Advance(time.Second)
	if _, err := e.Take(ctx, "st/c"); !errors.Is(err, objstore.ErrNotExist) {
		t.Errorf("Take of expired object: %v", err)
	}

}

func TestExpiringSweep(t *testing.T) {
	ctx := t.Context()
	s := objstore.NewMemory()
	clock := newFakeClock()
	e := objstore.NewExpiring(s, clock.Now)
	if _, err := e.Put(ctx, "st/forever", []byte("f"), 0, objstore.PutOptions{}); err != nil {
		t.Fatal(err)
	}
	// Sweep deletes only expired objects written by Expiring.
	for _, k := range []string{"st/d", "st/e", "other/f"} {
		if _, err := e.Put(ctx, k, nil, time.Second, objstore.PutOptions{}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.Put(ctx, "st/raw", []byte("raw"), objstore.PutOptions{}); err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := e.Get(ctx, "st/raw"); !errors.Is(err, objstore.ErrNotExpiring) {
		t.Errorf("Get of object not written by Expiring: %v", err)
	}
	clock.Advance(time.Second)
	if n, err := e.Sweep(ctx, "st/"); err != nil || n != 2 {
		t.Errorf("Sweep: %d, %v, want 2", n, err)
	}
	if n := s.Len(); n != 3 { // st/forever, st/raw, other/f
		t.Errorf("%d objects remain, want 3", n)
	}
	if err := e.Delete(ctx, "st/forever", ""); err != nil {
		t.Error(err)
	}
	if _, err := objstore.NewExpiring(objstore.FromObjectFS(nil), nil).Sweep(ctx, ""); err == nil {
		t.Error("Sweep without a Lister succeeded")
	}
}

func TestScopeString(t *testing.T) {
	for s, want := range map[objstore.Scope]string{
		objstore.ScopeProcess: "process", objstore.ScopeHost: "host",
		objstore.ScopeGlobal: "global", objstore.Scope(9): "Scope(9)",
	} {
		if got := s.String(); got != want {
			t.Errorf("%d: %q, want %q", int(s), got, want)
		}
	}
	if objstore.NewMemory().Scope() != objstore.ScopeProcess || objstore.FromObjectFS(nil).Scope() != objstore.ScopeProcess {
		t.Error("unexpected scope")
	}
}

// hookStore runs beforeGet before each Get and beforeIfMatch before each
// Put with IfMatch set.
type hookStore struct {
	*objstore.Memory
	beforeGet, beforeIfMatch func()
}

func (h *hookStore) Put(ctx context.Context, key string, data []byte, opts objstore.PutOptions) (objstore.Version, error) {
	if h.beforeIfMatch != nil && opts.IfMatch != "" {
		h.beforeIfMatch()
	}
	return h.Memory.Put(ctx, key, data, opts)
}

func (h *hookStore) Get(ctx context.Context, key string) ([]byte, objstore.Version, error) {
	if h.beforeGet != nil {
		h.beforeGet()
	}
	return h.Memory.Get(ctx, key)
}

func TestExpiringPutIfAbsentRaces(t *testing.T) {
	ctx := t.Context()
	clock := newFakeClock()
	hs := &hookStore{Memory: objstore.NewMemory()}
	e := objstore.NewExpiring(hs, clock.Now)
	if _, err := e.Put(ctx, "k", []byte("old"), time.Second, objstore.PutOptions{}); err != nil {
		t.Fatal(err)
	}
	clock.Advance(time.Second)

	// The expired object is deleted, eg. by a concurrent Sweep, between
	// the conflicting Put and the Get.
	hs.beforeGet = func() {
		hs.beforeGet = nil
		_ = hs.Delete(ctx, "k", "")
	}
	if _, err := e.Put(ctx, "k", []byte("new"), time.Minute, objstore.PutOptions{IfAbsent: true}); err != nil {
		t.Fatalf("IfAbsent after concurrent delete: %v", err)
	}

	// The expired object is deleted between the Get and the conditional
	// Put that would replace it.
	clock.Advance(time.Minute)
	hs.beforeIfMatch = func() {
		hs.beforeIfMatch = nil
		_ = hs.Delete(ctx, "k", "")
	}
	if _, err := e.Put(ctx, "k", []byte("newer"), time.Minute, objstore.PutOptions{IfAbsent: true}); err != nil {
		t.Fatalf("IfAbsent after concurrent replacement: %v", err)
	}
	if data, _, _, err := e.Get(ctx, "k"); err != nil || string(data) != "newer" {
		t.Fatalf("Get: %q, %v", data, err)
	}

	// Of many concurrent IfAbsent Puts over an expired object exactly one
	// succeeds.
	clock.Advance(time.Hour)
	var (
		wg      sync.WaitGroup
		won     atomic.Int32
		badErrs atomic.Int32
	)
	for range 16 {
		wg.Go(func() {
			_, err := e.Put(ctx, "k", []byte("x"), time.Minute, objstore.PutOptions{IfAbsent: true})
			switch {
			case err == nil:
				won.Add(1)
			case !errors.Is(err, objstore.ErrConflict):
				badErrs.Add(1)
			}
		})
	}
	wg.Wait()
	if won.Load() != 1 || badErrs.Load() != 0 {
		t.Errorf("%d successful IfAbsent Puts, %d unexpected errors", won.Load(), badErrs.Load())
	}
}
