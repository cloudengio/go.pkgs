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

func TestLeaseLocker(t *testing.T) {
	ctx := t.Context()
	store := objstore.NewMemory()
	l := objstore.NewLeaseLocker(store, "locks/", time.Minute,
		objstore.WithLeasePollInterval(2*time.Millisecond))

	var wg sync.WaitGroup
	counter := 0 // protected by the lock; -race verifies.
	for range 20 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			unlock, err := l.Lock(ctx, "k")
			if err != nil {
				t.Error(err)
				return
			}
			counter++
			if err := unlock(ctx); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	if got, want := counter, 20; got != want {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestLeaseLockerContextAndLoss(t *testing.T) {
	ctx := t.Context()
	store := objstore.NewMemory()
	l := objstore.NewLeaseLocker(store, "locks/", time.Minute,
		objstore.WithLeasePollInterval(2*time.Millisecond))

	unlock, err := l.Lock(ctx, "k")
	if err != nil {
		t.Fatal(err)
	}
	wctx, cancel := context.WithTimeout(ctx, 30*time.Millisecond)
	defer cancel()
	if _, err := l.Lock(wctx, "k"); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("got %v, want DeadlineExceeded", err)
	}

	// The lease is stolen: unlock must report it was lost.
	if err := store.Delete(ctx, "locks/k", ""); err != nil {
		t.Fatal(err)
	}
	if err := unlock(ctx); !errors.Is(err, objstore.ErrLeaseLost) {
		t.Errorf("got %v, want ErrLeaseLost", err)
	}
}
