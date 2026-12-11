// Copyright 2026 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

package objstoretest

import (
	"errors"
	"fmt"
	"sync"
	"testing"

	"cloudeng.io/file/objstore"
)

// RunScope checks that a Store honours the Scope it reports across two
// separate Store values over the same underlying storage. newStores is called
// once per sub-test and must return two empty Stores that share their
// storage, as two Stores opened over one directory, keychain or bucket do.
//
// Run cannot check this, since it is given a single Store: an implementation
// that serializes operations using state held in the Store value — a mutex,
// or a set of lock stripes — passes the whole of Run whilst two of its Stores
// in one process still interleave a read-modify-write. A Store that reports
// [objstore.ScopeProcess] is permitted to do exactly that, so the
// cross-instance checks are skipped for one; they are run for
// [objstore.ScopeHost] and [objstore.ScopeGlobal], whose guarantees cover any
// client of the same storage.
func RunScope(t *testing.T, newStores func(t *testing.T) (objstore.Store, objstore.Store)) {
	t.Helper()
	for _, tc := range []struct {
		name string
		fn   func(*testing.T, objstore.Store, objstore.Store)
	}{
		{"Agree", testScopesAgree},
		{"Visible", testCrossInstanceVisible},
		{"Take", testCrossInstanceTake},
		{"Update", testCrossInstanceUpdate},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s1, s2 := newStores(t)
			tc.fn(t, s1, s2)
		})
	}
}

func testScopesAgree(t *testing.T, s1, s2 objstore.Store) {
	if s1.Scope() != s2.Scope() {
		t.Errorf("two stores over the same storage report %v and %v", s1.Scope(), s2.Scope())
	}
}

// requireCrossInstanceScope skips the test unless s reports a Scope whose
// guarantees cover clients beyond the Store value itself.
func requireCrossInstanceScope(t *testing.T, s objstore.Store) {
	t.Helper()
	if s.Scope() == objstore.ScopeProcess {
		t.Skipf("%T reports %v, whose guarantees need not hold across two Stores", s, s.Scope())
	}
}

func testCrossInstanceVisible(t *testing.T, s1, s2 objstore.Store) {
	requireCrossInstanceScope(t, s1)
	ctx := t.Context()
	if _, err := s1.Put(ctx, "k", []byte("written by s1"), objstore.PutOptions{}); err != nil {
		t.Fatal(err)
	}
	data, gv, err := s2.Get(ctx, "k")
	if err != nil || string(data) != "written by s1" {
		t.Fatalf("Get from the second store: %q, %v", data, err)
	}
	// Version is opaque and implementations need not render it identically in
	// two Store values, so what is required is that the one reported by the
	// second store works as a precondition against the first.
	if _, err := s1.Put(ctx, "k", []byte("written via the other store's version"), objstore.PutOptions{IfMatch: gv}); err != nil {
		t.Errorf("IfMatch with the version reported by the other store: %v", err)
	}
	// A precondition set by one store must be enforced against the other.
	if _, err := s2.Put(ctx, "k", []byte("x"), objstore.PutOptions{IfAbsent: true}); !errors.Is(err, objstore.ErrConflict) {
		t.Errorf("IfAbsent against an object written by the other store: %v", err)
	}
	if _, err := s2.Put(ctx, "k", []byte("x"), objstore.PutOptions{IfMatch: "stale"}); !errors.Is(err, objstore.ErrConflict) {
		t.Errorf("IfMatch with a stale version: %v", err)
	}
}

// testCrossInstanceTake is the check that a Store whose exclusion is held in
// the Store value fails: two instances must not both be given one object.
func testCrossInstanceTake(t *testing.T, s1, s2 objstore.Store) {
	requireCrossInstanceScope(t, s1)
	ctx := t.Context()
	for round := range 10 {
		key := fmt.Sprintf("take/%d", round)
		if _, err := s1.Put(ctx, key, []byte("v"), objstore.PutOptions{}); err != nil {
			t.Fatal(err)
		}
		var (
			wg   sync.WaitGroup
			mu   sync.Mutex
			won  int
			errs []error
		)
		for i := range concurrency {
			s := s1
			if i%2 == 1 {
				s = s2
			}
			wg.Go(func() {
				_, err := s.Take(ctx, key)
				mu.Lock()
				defer mu.Unlock()
				switch {
				case err == nil:
					won++
				case !errors.Is(err, objstore.ErrNotExist):
					errs = append(errs, err)
				}
			})
		}
		wg.Wait()
		if won != 1 || len(errs) != 0 {
			t.Fatalf("round %d: %d of %d Takes across two stores succeeded, errors %v", round, won, concurrency, errs)
		}
	}
}

func testCrossInstanceUpdate(t *testing.T, s1, s2 objstore.Store) {
	requireCrossInstanceScope(t, s1)
	ctx := t.Context()
	const perWorker = 20
	var wg sync.WaitGroup
	for i := range concurrency {
		s := s1
		if i%2 == 1 {
			s = s2
		}
		wg.Go(func() {
			for range perWorker {
				if err := Increment(ctx, s, "counter"); err != nil {
					t.Errorf("Increment: %v", err)
					return
				}
			}
		})
	}
	wg.Wait()
	data, _, err := s1.Get(ctx, "counter")
	if err != nil || string(data) != fmt.Sprint(concurrency*perWorker) {
		t.Fatalf("counter = %q, %v, want %d", data, err, concurrency*perWorker)
	}
}
