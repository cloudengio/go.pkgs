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
)

func TestInitLocksAndProcessWideObjectFS(t *testing.T) {
	// Calling InitLocks multiple times (including concurrently) must be safe.
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			objstore.InitLocks(128)
		})
	}
	wg.Wait()

	// Two FromObjectFS instances over the same ObjectFS share the process-wide
	// KeyedMutex and therefore serialize concurrent updates to the same key.
	root := localfs.NewRoot(t.TempDir())
	s1 := objstore.FromObjectFS(root)
	s2 := objstore.FromObjectFS(root)

	const workers = 4
	const perWorker = 10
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
