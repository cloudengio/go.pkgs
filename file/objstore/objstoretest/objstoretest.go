// Copyright 2026 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

// Package objstoretest provides a conformance test suite for
// objstore.Store implementations.
package objstoretest

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"sync"
	"testing"

	"cloudeng.io/file/objstore"
)

// Run runs the conformance tests against stores created by newStore, which
// is called once per sub-test and must return an empty store.
func Run(t *testing.T, newStore func(t *testing.T) objstore.Store) {
	t.Helper()
	for _, tc := range []struct {
		name string
		fn   func(*testing.T, objstore.Store)
	}{
		{"GetPut", testGetPut},
		{"Preconditions", testPreconditions},
		{"Delete", testDelete},
		{"Take", testTake},
		{"InvalidKeys", testInvalidKeys},
		{"Copies", testCopies},
		{"Scope", testScope},
		{"Context", testContext},
		{"ConcurrentTake", testConcurrentTake},
		{"ConcurrentUpdate", testConcurrentUpdate},
		{"List", testList},
		{"ListDuringMutation", testListDuringMutation},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tc.fn(t, newStore(t))
		})
	}
}

func testGetPut(t *testing.T, s objstore.Store) {
	ctx := t.Context()
	if _, _, err := s.Get(ctx, "a/b"); !errors.Is(err, objstore.ErrNotExist) {
		t.Fatalf("Get of missing key: %v", err)
	}
	v, err := s.Put(ctx, "a/b", []byte("one"), objstore.PutOptions{})
	if err != nil || v == "" {
		t.Fatalf("Put: %q, %v", v, err)
	}
	data, gv, err := s.Get(ctx, "a/b")
	if err != nil || string(data) != "one" || gv != v {
		t.Fatalf("Get: %q, %q, %v, want one, %q", data, gv, err, v)
	}
	v2, err := s.Put(ctx, "a/b", []byte("two"), objstore.PutOptions{})
	if err != nil || v2 == v {
		t.Fatalf("unconditional Put: %q, %v", v2, err)
	}
	if v, err := s.Put(ctx, "a/empty", nil, objstore.PutOptions{}); err != nil || v == "" {
		t.Fatalf("Put of empty object: %q, %v", v, err)
	}
	if data, _, err := s.Get(ctx, "a/empty"); err != nil || len(data) != 0 {
		t.Fatalf("Get of empty object: %q, %v", data, err)
	}
}

func testPreconditions(t *testing.T, s objstore.Store) {
	ctx := t.Context()
	if _, err := s.Put(ctx, "k", []byte("x"), objstore.PutOptions{IfMatch: "nope"}); !errors.Is(err, objstore.ErrConflict) {
		t.Errorf("IfMatch on missing key: %v", err)
	}
	v1, err := s.Put(ctx, "k", []byte("one"), objstore.PutOptions{IfAbsent: true})
	if err != nil {
		t.Fatalf("IfAbsent on missing key: %v", err)
	}
	if _, err := s.Put(ctx, "k", []byte("two"), objstore.PutOptions{IfAbsent: true}); !errors.Is(err, objstore.ErrConflict) {
		t.Errorf("IfAbsent on existing key: %v", err)
	}
	v2, err := s.Put(ctx, "k", []byte("two"), objstore.PutOptions{IfMatch: v1})
	if err != nil {
		t.Fatalf("IfMatch with current version: %v", err)
	}
	if _, err := s.Put(ctx, "k", []byte("three"), objstore.PutOptions{IfMatch: v1}); !errors.Is(err, objstore.ErrConflict) {
		t.Errorf("IfMatch with stale version: %v", err)
	}
	if data, v, err := s.Get(ctx, "k"); err != nil || string(data) != "two" || v != v2 {
		t.Errorf("Get after failed Puts: %q, %q, %v", data, v, err)
	}
	if _, err := s.Put(ctx, "k", []byte("x"), objstore.PutOptions{IfMatch: v2, IfAbsent: true}); !errors.Is(err, objstore.ErrInvalidOptions) {
		t.Errorf("IfMatch and IfAbsent: %v", err)
	}
}

func testDelete(t *testing.T, s objstore.Store) {
	ctx := t.Context()
	if err := s.Delete(ctx, "k", ""); !errors.Is(err, objstore.ErrNotExist) {
		t.Errorf("Delete of missing key: %v", err)
	}
	v1, err := s.Put(ctx, "k", []byte("one"), objstore.PutOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Put(ctx, "k", []byte("two"), objstore.PutOptions{}); err != nil {
		t.Fatal(err)
	}
	if err := s.Delete(ctx, "k", v1); !errors.Is(err, objstore.ErrConflict) {
		t.Errorf("Delete with stale version: %v", err)
	}
	_, v2, err := s.Get(ctx, "k")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Delete(ctx, "k", v2); err != nil {
		t.Errorf("Delete with current version: %v", err)
	}
	if _, _, err := s.Get(ctx, "k"); !errors.Is(err, objstore.ErrNotExist) {
		t.Errorf("Get after Delete: %v", err)
	}
	if _, err := s.Put(ctx, "k", []byte("three"), objstore.PutOptions{}); err != nil {
		t.Fatal(err)
	}
	if err := s.Delete(ctx, "k", ""); err != nil {
		t.Errorf("unconditional Delete: %v", err)
	}
}

func testTake(t *testing.T, s objstore.Store) {
	ctx := t.Context()
	if _, err := s.Take(ctx, "k"); !errors.Is(err, objstore.ErrNotExist) {
		t.Errorf("Take of missing key: %v", err)
	}
	if _, err := s.Put(ctx, "k", []byte("value"), objstore.PutOptions{}); err != nil {
		t.Fatal(err)
	}
	if data, err := s.Take(ctx, "k"); err != nil || string(data) != "value" {
		t.Errorf("Take: %q, %v", data, err)
	}
	if _, err := s.Take(ctx, "k"); !errors.Is(err, objstore.ErrNotExist) {
		t.Errorf("second Take: %v", err)
	}
}

func testInvalidKeys(t *testing.T, s objstore.Store) {
	ctx := t.Context()
	for _, key := range []string{"", "/abs", "a//b", "a/", "../x", "a/../b", ".hidden", "a/.b", "a\\b", "a\x00b"} {
		if _, _, err := s.Get(ctx, key); !errors.Is(err, objstore.ErrInvalidKey) {
			t.Errorf("Get(%q): %v", key, err)
		}
		if _, err := s.Put(ctx, key, nil, objstore.PutOptions{}); !errors.Is(err, objstore.ErrInvalidKey) {
			t.Errorf("Put(%q): %v", key, err)
		}
		if err := s.Delete(ctx, key, ""); !errors.Is(err, objstore.ErrInvalidKey) {
			t.Errorf("Delete(%q): %v", key, err)
		}
		if _, err := s.Take(ctx, key); !errors.Is(err, objstore.ErrInvalidKey) {
			t.Errorf("Take(%q): %v", key, err)
		}
	}
}

func testCopies(t *testing.T, s objstore.Store) {
	ctx := t.Context()
	in := []byte("original")
	if _, err := s.Put(ctx, "k", in, objstore.PutOptions{}); err != nil {
		t.Fatal(err)
	}
	clear(in)
	out, _, err := s.Get(ctx, "k")
	if err != nil || string(out) != "original" {
		t.Fatalf("Get after clearing Put's input: %q, %v", out, err)
	}
	clear(out)
	if again, _, err := s.Get(ctx, "k"); err != nil || string(again) != "original" {
		t.Fatalf("Get after clearing Get's output: %q, %v", again, err)
	}
	// Take's result is owned by the caller too: clearing it must not reach
	// the store, including any other object it holds.
	if _, err := s.Put(ctx, "other", []byte("untouched"), objstore.PutOptions{}); err != nil {
		t.Fatal(err)
	}
	taken, err := s.Take(ctx, "k")
	if err != nil || string(taken) != "original" {
		t.Fatalf("Take: %q, %v", taken, err)
	}
	clear(taken)
	if data, _, err := s.Get(ctx, "other"); err != nil || string(data) != "untouched" {
		t.Fatalf("Get after clearing Take's output: %q, %v", data, err)
	}
	if _, err := s.Put(ctx, "k", []byte("rewritten"), objstore.PutOptions{}); err != nil {
		t.Fatal(err)
	}
	if data, _, err := s.Get(ctx, "k"); err != nil || string(data) != "rewritten" {
		t.Fatalf("Get after clearing Take's output and re-Putting: %q, %v", data, err)
	}
}

func testScope(t *testing.T, s objstore.Store) {
	switch scope := s.Scope(); scope {
	case objstore.ScopeProcess, objstore.ScopeHost, objstore.ScopeGlobal:
		if again := s.Scope(); again != scope {
			t.Errorf("Scope is not stable: %v then %v", scope, again)
		}
	default:
		t.Errorf("Scope() = %v, which is not one of process, host or global", scope)
	}
}

// testContext checks that a context which is already done is reported rather
// than the operation being attempted, which is what lets a caller rely on
// cancellation reaching a Store at all.
func testContext(t *testing.T, s objstore.Store) {
	ctx, cancel := context.WithCancel(t.Context())
	if _, err := s.Put(ctx, "ctx", []byte("v"), objstore.PutOptions{}); err != nil {
		t.Fatal(err)
	}
	cancel()
	if _, _, err := s.Get(ctx, "ctx"); !errors.Is(err, context.Canceled) {
		t.Errorf("Get with a canceled context: got %v, want context.Canceled", err)
	}
	if _, err := s.Put(ctx, "ctx", []byte("v"), objstore.PutOptions{}); !errors.Is(err, context.Canceled) {
		t.Errorf("Put with a canceled context: got %v, want context.Canceled", err)
	}
	if err := s.Delete(ctx, "ctx", ""); !errors.Is(err, context.Canceled) {
		t.Errorf("Delete with a canceled context: got %v, want context.Canceled", err)
	}
	if _, err := s.Take(ctx, "ctx"); !errors.Is(err, context.Canceled) {
		t.Errorf("Take with a canceled context: got %v, want context.Canceled", err)
	}
}

// testListDuringMutation checks the one thing that Lister promises about
// concurrent change: keys created or deleted whilst a listing is in progress
// may or may not be returned, but iterating must neither fail nor yield a
// key that was never written.
func testListDuringMutation(t *testing.T, s objstore.Store) {
	lister, ok := s.(objstore.Lister)
	if !ok {
		t.Skipf("%T does not implement objstore.Lister", s)
	}
	ctx := t.Context()
	written := map[string]bool{}
	for i := range 10 {
		k := fmt.Sprintf("m/%02d", i)
		if _, err := s.Put(ctx, k, []byte(k), objstore.PutOptions{}); err != nil {
			t.Fatal(err)
		}
		written[k] = true
	}
	deleted := 0
	for k, err := range lister.List(ctx, "m/") {
		if err != nil {
			t.Fatalf("List whilst deleting: %v", err)
		}
		if !written[k] {
			t.Errorf("List yielded %q, which was never written", k)
			continue
		}
		if err := s.Delete(ctx, k, ""); err != nil && !errors.Is(err, objstore.ErrNotExist) {
			t.Fatalf("Delete(%q) during List: %v", k, err)
		}
		deleted++
	}
	if deleted == 0 {
		t.Error("List yielded no keys")
	}
}

const concurrency = 8

func testConcurrentTake(t *testing.T, s objstore.Store) {
	ctx := t.Context()
	for round := range 10 {
		key := fmt.Sprintf("take/%d", round)
		if _, err := s.Put(ctx, key, []byte("v"), objstore.PutOptions{}); err != nil {
			t.Fatal(err)
		}
		var (
			wg   sync.WaitGroup
			mu   sync.Mutex
			won  int
			errs []error
		)
		for range concurrency {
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
			t.Fatalf("round %d: %d successful Takes, errors %v", round, won, errs)
		}
	}
}

// Increment atomically increments the decimal counter stored in key.
func Increment(ctx context.Context, s objstore.Store, key string) error {
	_, err := objstore.Update(ctx, s, key, func(old []byte, exists bool) (objstore.UpdateAction, []byte, error) {
		n := 0
		if exists {
			var err error
			if n, err = strconv.Atoi(string(old)); err != nil {
				return objstore.UpdateNone, nil, err
			}
		}
		return objstore.UpdateWrite, []byte(strconv.Itoa(n + 1)), nil
	}, objstore.WithUpdateAttempts(1000))
	return err
}

func testConcurrentUpdate(t *testing.T, s objstore.Store) {
	const perWorker = 20
	var wg sync.WaitGroup
	for range concurrency {
		wg.Go(func() {
			for range perWorker {
				if err := Increment(t.Context(), s, "counter"); err != nil {
					t.Errorf("Increment: %v", err)
					return
				}
			}
		})
	}
	wg.Wait()
	data, _, err := s.Get(t.Context(), "counter")
	if err != nil || string(data) != strconv.Itoa(concurrency*perWorker) {
		t.Fatalf("counter = %q, %v, want %d", data, err, concurrency*perWorker)
	}
}

func testList(t *testing.T, s objstore.Store) {
	lister, ok := s.(objstore.Lister)
	if !ok {
		t.Skipf("%T does not implement objstore.Lister", s)
	}
	ctx := t.Context()
	keys := []string{"a/x", "a/y", "a/b/z", "ab", "b/x"}
	for _, k := range keys {
		if _, err := s.Put(ctx, k, []byte(k), objstore.PutOptions{}); err != nil {
			t.Fatal(err)
		}
	}
	list := func(prefix string) []string {
		var out []string
		for k, err := range lister.List(ctx, prefix) {
			if err != nil {
				t.Fatalf("List(%q): %v", prefix, err)
			}
			out = append(out, k)
		}
		slices.Sort(out)
		return out
	}
	for prefix, want := range map[string][]string{
		"":     {"a/b/z", "a/x", "a/y", "ab", "b/x"},
		"a":    {"a/b/z", "a/x", "a/y", "ab"},
		"a/":   {"a/b/z", "a/x", "a/y"},
		"a/b":  {"a/b/z"},
		"a/x":  {"a/x"},
		"c/":   nil,
		"b/x/": nil,
	} {
		if got := list(prefix); !slices.Equal(got, want) {
			t.Errorf("List(%q) = %v, want %v", prefix, got, want)
		}
	}
	// Stopping early must not fail.
	for _, err := range lister.List(ctx, "") {
		if err != nil {
			t.Errorf("List: %v", err)
		}
		break
	}
}
