// Copyright 2026 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

package objstore_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"cloudeng.io/file/objstore"
)

// A keyed locker excludes concurrent holders of one key. Verified to fail,
// reporting overlap, when Lock returns without taking the mutex.
func TestKeyedLockerExcludesConcurrentHolders(t *testing.T) {
	ctx := t.Context()
	l := objstore.NewKeyedLocker(objstore.WithPrivateLock(0))

	var (
		mu      sync.Mutex
		held    bool
		overlap bool
	)
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			for range 20 {
				unlock, err := l.Lock(ctx, "key")
				if err != nil {
					t.Error(err)
					return
				}
				mu.Lock()
				if held {
					overlap = true
				}
				held = true
				mu.Unlock()

				mu.Lock()
				held = false
				mu.Unlock()
				if err := unlock(ctx); err != nil {
					t.Error(err)
					return
				}
			}
		})
	}
	wg.Wait()
	if overlap {
		t.Error("two holders of the same key at once")
	}
}

// Lock waits for the key rather than failing, and gives up when its context is
// done rather than waiting forever. Verified to fail, by timing out, when Lock
// is passed a context that cannot be cancelled.
func TestKeyedLockerContext(t *testing.T) {
	l := objstore.NewKeyedLocker(objstore.WithPrivateLock(0))

	unlock, err := l.Lock(t.Context(), "key")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = unlock(context.Background()) }()

	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() {
		_, err := l.Lock(ctx, "key")
		done <- err
	}()

	// The waiter must still be waiting: the lock is held.
	select {
	case err := <-done:
		t.Fatalf("Lock returned %v whilst the key was held", err)
	case <-time.After(50 * time.Millisecond):
	}

	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Errorf("got %v, want context.Canceled", err)
		}
	case <-time.After(time.Minute):
		t.Error("Lock did not return when its context was cancelled")
	}
}

// Releasing uses a context of its own, so a lock taken with a context that is
// now done can still be released.
func TestKeyedLockerUnlockAfterContextDone(t *testing.T) {
	l := objstore.NewKeyedLocker(objstore.WithPrivateLock(0))

	ctx, cancel := context.WithCancel(t.Context())
	unlock, err := l.Lock(ctx, "key")
	if err != nil {
		t.Fatal(err)
	}
	cancel()
	if err := unlock(context.Background()); err != nil {
		t.Errorf("unlock after the lock's context was done: %v", err)
	}
	// The key must be free again.
	unlock, err = l.Lock(t.Context(), "key")
	if err != nil {
		t.Fatalf("relocking after release: %v", err)
	}
	_ = unlock(context.Background())
}
