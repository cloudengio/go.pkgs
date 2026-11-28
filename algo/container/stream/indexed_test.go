// Copyright 2026 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

package stream_test

import (
	"context"
	"errors"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"cloudeng.io/algo/container/stream"
)

// paged returns a PopAt for the integers [0, total) in pages of at most
// size, with a delay that depends on the page. If exact is set the final page
// reports empty itself, otherwise it is found by a page beyond the end.
func paged(total, size int, exact bool, delay func(seq int) time.Duration) stream.PopAt[int] {
	return func(ctx context.Context, seq int, items []int) (int, bool, error) {
		if delay != nil {
			select {
			case <-time.After(delay(seq)):
			case <-ctx.Done():
				return 0, false, ctx.Err()
			}
		}
		from := seq * size
		if from >= total {
			return 0, true, nil
		}
		n := min(size, total-from)
		for i := range n {
			items[i] = from + i
		}
		return n, exact && from+n >= total, nil
	}
}

func TestIndexedScanner(t *testing.T) {
	ctx := t.Context()
	delay := func(seq int) time.Duration { return time.Duration(seq*7%5) * 100 * time.Microsecond }
	for _, total := range []int{0, 1, 9, 10, 11, 100, 1003} {
		for _, conc := range []int{1, 3, 8} {
			for _, prefetch := range []int{0, 1, 4, 16} {
				for _, exact := range []bool{false, true} {
					sc := stream.NewIndexedScanner(paged(total, 5, exact, delay),
						stream.WithConcurrency(conc), stream.WithPrefetch(prefetch), stream.WithBatchSize(5))
					got := scanAll(ctx, sc)
					if err := sc.Err(); err != nil || !slices.Equal(got, seq(total)) {
						t.Errorf("total %v, conc %v, prefetch %v, exact %v: got %v items, %v", total, conc, prefetch, exact, len(got), err)
					}
					sc.Close()
				}
			}
		}
	}
}

// TestIndexedConcurrent checks that calls are made concurrently and that no
// more than the concurrency, and no further ahead than the prefetch, are in flight.
func TestIndexedConcurrent(t *testing.T) {
	const conc, prefetch, total = 4, 6, 200
	var active, maxActive, maxSeq atomic.Int64
	var consumed atomic.Int64
	var violation atomic.Int64
	popat := func(_ context.Context, seq int, items []int) (int, bool, error) {
		n := active.Add(1)
		defer active.Add(-1)
		for m := maxActive.Load(); n > m && !maxActive.CompareAndSwap(m, n); m = maxActive.Load() {
			continue
		}
		for m := maxSeq.Load(); int64(seq) > m && !maxSeq.CompareAndSwap(m, int64(seq)); m = maxSeq.Load() {
			continue
		}
		// The batch being consumed is consumed, so seq may be at most
		// prefetch ahead of it.
		if int64(seq) > consumed.Load()+prefetch+1 {
			violation.Store(int64(seq))
		}
		time.Sleep(time.Millisecond)
		if seq >= total {
			return 0, true, nil
		}
		items[0] = seq
		return 1, false, nil
	}
	sc := stream.NewIndexedScanner(popat, stream.WithConcurrency(conc), stream.WithPrefetch(prefetch), stream.WithBatchSize(1))
	defer sc.Close()
	for i := 0; sc.Scan(t.Context()); i++ {
		if sc.Data() != i {
			t.Fatalf("item %v is %v", i, sc.Data())
		}
		consumed.Store(int64(i))
	}
	if err := sc.Err(); err != nil {
		t.Fatal(err)
	}
	if m := maxActive.Load(); m != conc {
		t.Errorf("up to %v calls were active, want %v", m, conc)
	}
	if v := violation.Load(); v != 0 {
		t.Errorf("seq %v was requested too far ahead", v)
	}
}

// TestIndexedRendezvous checks that calls really do overlap: each waits for
// all of the others.
func TestIndexedRendezvous(t *testing.T) {
	var arrived atomic.Int64
	popat := func(ctx context.Context, seq int, items []int) (int, bool, error) {
		if seq >= 4 {
			return 0, true, nil
		}
		arrived.Add(1)
		for arrived.Load() < 4 {
			if ctx.Err() != nil {
				return 0, false, ctx.Err()
			}
			time.Sleep(time.Millisecond)
		}
		items[0] = seq
		return 1, false, nil
	}
	sc := stream.NewIndexedScanner(popat, stream.WithConcurrency(4), stream.WithPrefetch(4), stream.WithBatchSize(1))
	defer sc.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	if got := scanAll(ctx, sc); !slices.Equal(got, seq(4)) || sc.Err() != nil {
		t.Errorf("got %v, %v", got, sc.Err())
	}
}

// TestIndexedLowestError checks that the error of the lowest seq wins even if a
// later one fails first, and that the items before it are delivered.
func TestIndexedLowestError(t *testing.T) {
	errLow, errHigh := errors.New("low"), errors.New("high")
	popat := func(_ context.Context, seq int, items []int) (int, bool, error) {
		switch seq {
		case 3:
			time.Sleep(50 * time.Millisecond)
			return 0, false, errLow
		case 6:
			return 0, false, errHigh
		}
		items[0] = seq
		return 1, false, nil
	}
	sc := stream.NewIndexedScanner(popat, stream.WithConcurrency(8), stream.WithPrefetch(8), stream.WithBatchSize(1))
	defer sc.Close()
	got := scanAll(t.Context(), sc)
	if !slices.Equal(got, seq(3)) || !errors.Is(sc.Err(), errLow) {
		t.Errorf("got %v, %v", got, sc.Err())
	}
}

// TestIndexedEndCancels checks that the end of the stream cancels the calls
// that were made beyond it, so that they cannot delay Close.
func TestIndexedEndCancels(t *testing.T) {
	var blocked sync.WaitGroup
	var cancelled atomic.Int64
	popat := func(ctx context.Context, seq int, items []int) (int, bool, error) {
		if seq >= 3 {
			blocked.Add(1)
			defer blocked.Done()
			<-ctx.Done()
			cancelled.Add(1)
			return 0, false, ctx.Err()
		}
		items[0] = seq
		return 1, seq == 2, nil
	}
	sc := stream.NewIndexedScanner(popat, stream.WithConcurrency(4), stream.WithPrefetch(6), stream.WithBatchSize(1))
	done := make(chan struct{})
	go func() {
		defer close(done)
		if got := scanAll(t.Context(), sc); !slices.Equal(got, seq(3)) || sc.Err() != nil {
			t.Errorf("got %v, %v", got, sc.Err())
		}
		sc.Close()
	}()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("the scan did not finish")
	}
	if cancelled.Load() == 0 {
		t.Errorf("no calls beyond the end were cancelled")
	}
}

func TestIndexedClose(t *testing.T) {
	var exited atomic.Int64
	var started atomic.Int64
	popat := func(ctx context.Context, seq int, items []int) (int, bool, error) {
		if seq == 0 {
			items[0] = 0
			return 1, false, nil
		}
		started.Add(1)
		<-ctx.Done()
		exited.Add(1)
		return 0, false, ctx.Err()
	}
	sc := stream.NewIndexedScanner(popat, stream.WithConcurrency(3), stream.WithPrefetch(3), stream.WithBatchSize(1))
	if !sc.Scan(t.Context()) {
		t.Fatal(sc.Err())
	}
	for started.Load() < 3 {
		time.Sleep(time.Millisecond)
	}
	sc.Close()
	if s, e := started.Load(), exited.Load(); s != e {
		t.Errorf("%v calls started, %v had exited when Close returned", s, e)
	}
	if sc.Scan(t.Context()) || sc.Err() != nil {
		t.Errorf("unexpected state after Close: %v", sc.Err())
	}
}

func TestIndexedContext(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	sc := stream.NewIndexedScanner(paged(1000000, 8, false, nil), stream.WithConcurrency(4), stream.WithBatchSize(8))
	defer sc.Close()
	for range 20 {
		if !sc.Scan(ctx) {
			t.Fatal(sc.Err())
		}
	}
	cancel()
	for sc.Scan(ctx) {
	}
	if err := sc.Err(); !errors.Is(err, context.Canceled) {
		t.Errorf("got %v", err)
	}
}

func TestIndexedInvalid(t *testing.T) {
	popat := func(context.Context, int, []int) (int, bool, error) { return 0, false, nil }
	sc := stream.NewIndexedScanner(popat, stream.WithBatchSize(2))
	defer sc.Close()
	if sc.Scan(t.Context()) || sc.Err() == nil {
		t.Errorf("expected an error")
	}
}
