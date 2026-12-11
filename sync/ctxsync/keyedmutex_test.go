// Copyright 2026 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

package ctxsync_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"cloudeng.io/sync/ctxsync"
)

func TestKeyedMutexExcludes(t *testing.T) {
	for _, stripes := range []int{0, 1, 7} {
		k := ctxsync.NewKeyedMutex(stripes)
		var wg sync.WaitGroup
		counter := 0 // protected by the key lock; -race verifies.
		for range 50 {
			wg.Add(1)
			go func() {
				defer wg.Done()
				unlock, err := k.Lock(t.Context(), "key")
				if err != nil {
					t.Error(err)
					return
				}
				counter++
				unlock()
			}()
		}
		wg.Wait()
		if got, want := counter, 50; got != want {
			t.Errorf("stripes %v: got %v, want %v", stripes, got, want)
		}
	}
}

func TestKeyedMutexIndependentKeys(t *testing.T) {
	// With many stripes, two keys that hash to different stripes
	// must not block each other; find such a pair.
	k := ctxsync.NewKeyedMutex(1024)
	unlockA, err := k.Lock(t.Context(), "a")
	if err != nil {
		t.Fatal(err)
	}
	defer unlockA()
	free := 0
	for _, key := range []string{"b", "c", "d", "e", "f", "g", "h", "i"} {
		ctx, cancel := context.WithTimeout(t.Context(), 20*time.Millisecond)
		if unlock, err := k.Lock(ctx, key); err == nil {
			free++
			unlock()
		}
		cancel()
	}
	if free == 0 {
		t.Error("distinct keys all blocked on a held key")
	}
}

func TestKeyedMutexContext(t *testing.T) {
	k := ctxsync.NewKeyedMutex(0)
	unlock, err := k.Lock(t.Context(), "key")
	if err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Millisecond)
	defer cancel()
	if _, err := k.Lock(ctx, "key"); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("got %v, want DeadlineExceeded", err)
	}

	done, cancelNow := context.WithCancel(t.Context())
	cancelNow()
	if _, err := k.Lock(done, "other"); !errors.Is(err, context.Canceled) {
		t.Errorf("got %v, want Canceled", err)
	}

	unlock()
	again, err := k.Lock(t.Context(), "key")
	if err != nil {
		t.Fatal(err)
	}
	again()
}

// A KeyedMutex is not a singleton of its own: the zero value allocates
// nothing and reports that, leaving it to users to create and share one.
func TestKeyedMutexUninitialized(t *testing.T) {
	var k ctxsync.KeyedMutex
	unlock, err := k.Lock(context.Background(), "key")
	if !errors.Is(err, ctxsync.ErrUninitialized) {
		t.Errorf("got %v, want ErrUninitialized", err)
	}
	if unlock != nil {
		t.Error("Lock returned an unlock function with an error")
	}
	// The misuse is reported whatever the context's state, rather than being
	// masked by a context that happens to be done.
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := k.Lock(ctx, "key"); !errors.Is(err, ctxsync.ErrUninitialized) {
		t.Errorf("with a canceled context: got %v, want ErrUninitialized", err)
	}
}
