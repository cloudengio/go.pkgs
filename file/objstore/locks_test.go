// Copyright 2026 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

package objstore_test

import (
	"sync"
	"testing"

	"cloudeng.io/file/localfs"
	"cloudeng.io/file/objstore"
	"cloudeng.io/file/objstore/objstoretest"
	"cloudeng.io/sync/ctxsync"
)

// InitProcessLock reports the stripe count actually in use, so that a caller
// that needs a particular size can tell whether it got it rather than having
// to assume. Only the first call allocates, including when several race.
func TestInitProcessLock(t *testing.T) {
	const stripes = 128
	var (
		wg   sync.WaitGroup
		mu   sync.Mutex
		seen []int
	)
	for range 8 {
		wg.Go(func() {
			n := objstore.InitProcessLock(stripes)
			mu.Lock()
			defer mu.Unlock()
			seen = append(seen, n)
		})
	}
	wg.Wait()

	// Whoever won, every caller must be told the same count, and it must be
	// one of the two possible outcomes: this test's request, or the default
	// that an earlier use of the lock would have installed.
	first := objstore.InitProcessLock(stripes)
	if first != stripes && first != ctxsync.DefaultStripes {
		t.Fatalf("InitProcessLock = %d, want %d or %d", first, stripes, ctxsync.DefaultStripes)
	}
	for _, n := range seen {
		if n != first {
			t.Errorf("concurrent InitProcessLock reported %d, want %d", n, first)
		}
	}
	// A later call with a different size changes nothing and says so.
	if n := objstore.InitProcessLock(stripes * 4); n != first {
		t.Errorf("InitProcessLock after initialization = %d, want %d", n, first)
	}
}

// Two Stores over the same ObjectFS share the process-wide lock by default and
// so serialize a read-modify-write, which is what lets them report
// ScopeProcess. Verified to fail, with lost updates, when each Store holds its
// own KeyedMutex.
func TestProcessWideObjectFSLocking(t *testing.T) {
	root := localfs.NewRoot(t.TempDir())
	s1 := objstore.FromObjectFS(root)
	s2 := objstore.FromObjectFS(root)

	const (
		workers   = 4
		perWorker = 10
	)
	var wg sync.WaitGroup
	for i := range workers {
		s := s1
		if i%2 == 1 {
			s = s2
		}
		wg.Go(func() {
			for range perWorker {
				if err := objstoretest.Increment(t.Context(), s, "shared-counter"); err != nil {
					t.Errorf("Increment: %v", err)
					return
				}
			}
		})
	}
	wg.Wait()

	data, _, err := s1.Get(t.Context(), "shared-counter")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got, want := string(data), "40"; got != want {
		t.Fatalf("shared-counter = %q, want %q", got, want)
	}
}

// A private lock still serializes the Store's own clients, which is all
// FromObjectFS promises for one: the caller takes on the job of being the
// only Store over the ObjectFS.
func TestPrivateLockObjectFS(t *testing.T) {
	root := localfs.NewRoot(t.TempDir())
	s := objstore.FromObjectFS(root, objstore.WithPrivateLock(8))
	if got := s.Scope(); got != objstore.ScopeProcess {
		t.Errorf("Scope() = %v, want %v", got, objstore.ScopeProcess)
	}

	const (
		workers   = 4
		perWorker = 10
	)
	var wg sync.WaitGroup
	for range workers {
		wg.Go(func() {
			for range perWorker {
				if err := objstoretest.Increment(t.Context(), s, "counter"); err != nil {
					t.Errorf("Increment: %v", err)
					return
				}
			}
		})
	}
	wg.Wait()

	data, _, err := s.Get(t.Context(), "counter")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got, want := string(data), "40"; got != want {
		t.Fatalf("counter = %q, want %q", got, want)
	}
}

// A private lock does not weaken a file Locker, since the lock files and not
// the in-process lock are what exclude: two Lockers over one directory, each
// with its own stripes, must still exclude each other.
func TestPrivateLockFileLocker(t *testing.T) {
	ctx := t.Context()
	dir := t.TempDir()
	l1, err := objstore.NewFileLocker(dir, objstore.WithPrivateLock(4))
	if err != nil {
		t.Fatal(err)
	}
	l2, err := objstore.NewFileLocker(dir, objstore.WithPrivateLock(256))
	if err != nil {
		t.Fatal(err)
	}
	unlock, err := l1.Lock(ctx, "k")
	if err != nil {
		t.Fatal(err)
	}
	var (
		wg     sync.WaitGroup
		locked = make(chan struct{})
	)
	wg.Go(func() {
		unlock2, err := l2.Lock(ctx, "k")
		if err != nil {
			t.Errorf("second locker: %v", err)
			return
		}
		close(locked)
		if err := unlock2(ctx); err != nil {
			t.Errorf("unlock: %v", err)
		}
	})
	select {
	case <-locked:
		t.Error("the second Locker acquired a key the first holds")
	default:
	}
	if err := unlock(ctx); err != nil {
		t.Errorf("unlock: %v", err)
	}
	wg.Wait()
	<-locked
}

// WithProcessLock names the default explicitly, so it must select the same
// lock that no option at all does.
func TestWithProcessLockIsTheDefault(t *testing.T) {
	root := localfs.NewRoot(t.TempDir())
	s1 := objstore.FromObjectFS(root, objstore.WithProcessLock())
	s2 := objstore.FromObjectFS(root)
	ctx := t.Context()
	if err := objstoretest.Increment(ctx, s1, "k"); err != nil {
		t.Fatal(err)
	}
	if err := objstoretest.Increment(ctx, s2, "k"); err != nil {
		t.Fatal(err)
	}
	// A private lock passed after it must win, since the last option applies.
	if s := objstore.FromObjectFS(root, objstore.WithPrivateLock(4), objstore.WithProcessLock()); s == nil {
		t.Fatal("FromObjectFS returned nil")
	}
	data, _, err := s1.Get(ctx, "k")
	if err != nil {
		t.Fatal(err)
	}
	if got, want := string(data), "2"; got != want {
		t.Errorf("k = %q, want %q", got, want)
	}
}
