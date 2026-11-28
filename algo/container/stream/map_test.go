// Copyright 2026 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

package stream_test

import (
	"context"
	"errors"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"cloudeng.io/algo/container/stream"
)

func double(_ context.Context, v int) (int, error) { return v * 2, nil }

func TestMap(t *testing.T) {
	for _, total := range []int{0, 1, 7, 64, 1000} {
		for _, conc := range []int{1, 3, 16} {
			for _, batch := range []int{1, 5, 64} {
				testMap(t, total, conc, batch)
			}
		}
	}
}

func testMap(t *testing.T, total, conc, batch int) {
	c := &counting{total: total}
	in := stream.NewScanner(c.popn, stream.WithBatchSize(3))
	var active, maxActive atomic.Int64
	fn := func(_ context.Context, v int) (int, error) {
		n := active.Add(1)
		defer active.Add(-1)
		for m := maxActive.Load(); n > m && !maxActive.CompareAndSwap(m, n); m = maxActive.Load() {
			continue
		}
		time.Sleep(time.Duration(v%7) * 30 * time.Microsecond)
		return v * 2, nil
	}
	sc := stream.Map(in, fn, stream.WithConcurrency(conc), stream.WithBatchSize(batch))
	defer sc.Close()
	got := scanAll(t.Context(), sc)
	if err := sc.Err(); err != nil {
		t.Errorf("total %v, conc %v, batch %v: %v", total, conc, batch, err)
	}
	want := make([]int, total)
	for i := range want {
		want[i] = i * 2
	}
	if !slices.Equal(got, want) {
		t.Errorf("total %v, conc %v, batch %v: results are wrong or out of order", total, conc, batch)
	}
	if m := int(maxActive.Load()); m > conc {
		t.Errorf("conc %v: %v calls were active at once", conc, m)
	}
}

func TestMapConcurrent(t *testing.T) {
	// Every call waits for the others, which can only complete if
	// they are run concurrently.
	var arrived atomic.Int64
	fn := func(ctx context.Context, v int) (int, error) {
		arrived.Add(1)
		for arrived.Load() < 4 {
			if ctx.Err() != nil {
				return 0, ctx.Err()
			}
			time.Sleep(time.Millisecond)
		}
		return v, nil
	}
	c := &counting{total: 4}
	sc := stream.Map(stream.NewScanner(c.popn), fn, stream.WithConcurrency(4), stream.WithBatchSize(4))
	defer sc.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	if got := scanAll(ctx, sc); !slices.Equal(got, seq(4)) || sc.Err() != nil {
		t.Errorf("got %v, %v", got, sc.Err())
	}
}

// TestMapError checks that the results before a failed item are delivered
// and that no item after it is processed.
func TestMapError(t *testing.T) {
	ctx := t.Context()
	errFail := errors.New("failed")
	c := &counting{total: 100}
	var after atomic.Int64
	fn := func(_ context.Context, v int) (int, error) {
		switch {
		case v == 37:
			return 0, errFail
		case v > 37:
			after.Add(1)
		}
		return v, nil
	}
	sc := stream.Map(stream.NewScanner(c.popn), fn, stream.WithConcurrency(1), stream.WithBatchSize(10))
	got := scanAll(ctx, sc)
	if !slices.Equal(got, seq(37)) {
		t.Errorf("got %v", got)
	}
	if err := sc.Err(); !errors.Is(err, errFail) {
		t.Errorf("got %v, want %v", err, errFail)
	}
	if n := after.Load(); n != 0 {
		t.Errorf("%v items after the error were processed", n)
	}
	sc.Close()
}

// TestMapLowestError checks that the error of the first item in the stream,
// not the first to fail, is reported.
func TestMapLowestError(t *testing.T) {
	errLow, errHigh := errors.New("low"), errors.New("high")
	fn := func(_ context.Context, v int) (int, error) {
		switch v {
		case 2:
			time.Sleep(50 * time.Millisecond)
			return 0, errLow
		case 5:
			return 0, errHigh
		}
		return v, nil
	}
	c := &counting{total: 10}
	sc := stream.Map(stream.NewScanner(c.popn), fn, stream.WithConcurrency(8), stream.WithBatchSize(10))
	defer sc.Close()
	got := scanAll(t.Context(), sc)
	if !slices.Equal(got, seq(2)) || !errors.Is(sc.Err(), errLow) {
		t.Errorf("got %v, %v", got, sc.Err())
	}
}

// TestMapInputError checks that an error from the input is reported
// after the results for the items before it.
func TestMapInputError(t *testing.T) {
	errFail := errors.New("input failed")
	c := &counting{total: 100, failAt: 10, failWith: errFail}
	sc := stream.Map(stream.NewScanner(c.popn, stream.WithBatchSize(4)), double, stream.WithBatchSize(8))
	defer sc.Close()
	got := scanAll(t.Context(), sc)
	want := slices.Collect(func(yield func(int) bool) {
		for i := range 10 {
			if !yield(i * 2) {
				return
			}
		}
	})
	if !slices.Equal(got, want) || !errors.Is(sc.Err(), errFail) {
		t.Errorf("got %v, %v", got, sc.Err())
	}
}

func TestMapContext(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	c := &counting{total: 1000000}
	fn := func(ctx context.Context, v int) (int, error) {
		return v, ctx.Err()
	}
	sc := stream.Map(stream.NewScanner(c.popn), fn, stream.WithBatchSize(8))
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

// TestMapClose checks that closing the Scanner closes its input.
func TestMapClose(t *testing.T) {
	exited := make(chan struct{})
	var calls atomic.Int64
	popn := func(ctx context.Context, items []int) (int, bool, error) {
		if calls.Add(1) == 1 {
			items[0] = 1
			return 1, false, nil
		}
		<-ctx.Done()
		close(exited)
		return 0, false, ctx.Err()
	}
	sc := stream.Map(stream.NewScanner(popn, stream.WithBatchSize(2)), double, stream.WithBatchSize(1))
	if !sc.Scan(t.Context()) || sc.Data() != 2 {
		t.Fatalf("expected the first item")
	}
	time.Sleep(10 * time.Millisecond)
	sc.Close()
	select {
	case <-exited:
	default:
		t.Errorf("Close returned before the input was closed")
	}
}

func TestMapFromSlice(t *testing.T) {
	sc := stream.Map(stream.FromSlice(seq(100)), double, stream.WithBatchSize(16))
	defer sc.Close()
	got := scanAll(t.Context(), sc)
	for i, v := range got {
		if v != i*2 {
			t.Fatalf("item %v is %v", i, v)
		}
	}
	if len(got) != 100 || sc.Err() != nil {
		t.Errorf("got %v items, %v", len(got), sc.Err())
	}
}
