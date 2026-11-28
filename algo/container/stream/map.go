// Copyright 2026 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

package stream

import (
	"context"
	"sync"
	"sync/atomic"
)

// Map returns a Scanner for the stream obtained by calling fn on each of the
// items of in, which is typically a listing of the things to be fetched or
// processed by fn. fn is called concurrently, WithConcurrency at a time, but
// the results are returned in the order of the items of in. in is consumed
// by the Scanner returned, which closes it when closed or once the stream has
// ended; it must not otherwise be used.
//
// If fn returns an error the stream ends with that error, after the results
// for the items that preceded it; fn is not called for any item after it.
// The context passed to fn is that of the Scan that requested the batch.
// WithBatchSize and WithPrefetch apply to the Scanner returned and the batch
// size should be several times the concurrency, since the calls to fn for
// one batch complete before the next batch is started.
func Map[K, V any](in *Scanner[K], fn func(context.Context, K) (V, error), opts ...Option) *Scanner[V] {
	m := &mapper[K, V]{in: in, fn: fn, concurrency: newOptions(opts).concurrency}
	out := NewScanner(m.pop, opts...)
	m.quit = out.quit
	out.closers = append(out.closers, in)
	return out
}

type mapper[K, V any] struct {
	in          *Scanner[K]
	fn          func(context.Context, K) (V, error)
	concurrency int
	quit        context.Context // outlives the calls to pop, unlike their ctx.
	inputs      []K
	errs        []error
}

// pop implements PopN. It is only called by one goroutine at a time.
func (m *mapper[K, V]) pop(ctx context.Context, items []V) (int, bool, error) {
	if len(m.inputs) < len(items) {
		m.inputs = make([]K, len(items))
		m.errs = make([]error, len(items))
	}
	n := 0
	// in prefetches using the context that it is scanned with, which must
	// outlive this call, since it is cancelled when it returns.
	for n < len(items) && m.in.Scan(m.quit) {
		m.inputs[n] = m.in.Data()
		n++
	}
	ended := n < len(items)
	n, err := m.run(ctx, n, items)
	if err == nil && ended {
		err = m.in.Err()
	}
	if err != nil || ended {
		m.in.Close() //nolint:errcheck
	}
	return n, ended, err
}

// run calls fn for the first n inputs, storing the results in items. It
// returns the number of results that precede the first error, and that error.
func (m *mapper[K, V]) run(ctx context.Context, n int, items []V) (int, error) {
	var next atomic.Int64
	var first atomic.Int64 // index of the lowest failed input, or n.
	first.Store(int64(n))
	var wg sync.WaitGroup
	for range min(m.concurrency, n) {
		wg.Go(func() {
			for {
				i := int(next.Add(1) - 1)
				if i >= n || i >= int(first.Load()) {
					return
				}
				v, err := m.fn(ctx, m.inputs[i])
				if err == nil {
					items[i] = v
					continue
				}
				m.errs[i] = err
				lowerTo(&first, int64(i))
			}
		})
	}
	wg.Wait()
	clear(m.inputs[:n])
	f := int(first.Load())
	if f == n {
		return n, nil
	}
	err := m.errs[f]
	clear(m.errs[:n])
	return f, err
}

// lowerTo lowers v to n if it is currently higher.
func lowerTo(v *atomic.Int64, n int64) {
	for cur := v.Load(); n < cur; cur = v.Load() {
		if v.CompareAndSwap(cur, n) {
			return
		}
	}
}
