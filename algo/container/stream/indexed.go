// Copyright 2026 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

package stream

import "context"

// PopAt fills items, from the start, with batch seq of a stream, where seq
// counts from zero, and is otherwise as per PopN. Unlike a PopN it may be
// called concurrently, for different values of seq, and must therefore
// be able to fetch any batch without the result of the previous one,
// as is the case for pages numbered by the API, offsets or the blocks of a
// file. For a seq that is at or beyond the end of the stream it should return
// no items with empty set, without doing any real work, since calls
// are made speculatively, ahead of knowing where the stream ends.
type PopAt[T any] func(ctx context.Context, seq int, items []T) (n int, empty bool, err error)

// NewIndexedScanner returns a Scanner for the stream implemented by popat
// that calls it WithConcurrency at a time, and returns the batches in the
// order of seq. WithPrefetch bounds how far ahead of the batch being consumed
// calls are made, and so the number of batches held in memory; it is raised to
// the concurrency if it is lower. With a prefetch of zero popat is called
// sequentially, by Scan.
//
// If a batch ends the stream, with empty or an error, then the results for
// later batches are discarded and the calls for them cancelled. If several
// calls fail, the error of the lowest seq, rather than the first to fail, is
// returned.
//
// As per NewScanner, Close must be called if the Scanner is not used to the end,
// and the context passed to Scan is used for the calls it initiates.
func NewIndexedScanner[T any](popat PopAt[T], opts ...Option) *Scanner[T] {
	var seq int
	popn := func(ctx context.Context, items []T) (int, bool, error) {
		n, empty, err := popat(ctx, seq, items)
		seq++
		return n, empty, err
	}
	s := NewScanner(popn, opts...)
	s.popat = popat
	if s.opts.prefetch > 0 {
		s.opts.prefetch = max(s.opts.prefetch, s.opts.concurrency)
	}
	return s
}

// future is the result of a call to a PopAt.
type future[T any] chan batch[T]

// startIndexed starts the goroutines that run the calls to popat: a dispatcher
// that starts a call, for the next seq, whenever it is handed a buffer, and
// an emitter that sends the results to Scan in order of seq. The futures
// for the calls that are in flight are queued, in order, to the emitter.
func (s *Scanner[T]) startIndexed(buffers int) {
	order := make(chan future[T], buffers)
	s.wg.Add(2)
	go s.dispatch(order)
	go s.emit(order)
}

func (s *Scanner[T]) dispatch(order chan<- future[T]) {
	defer s.wg.Done()
	sem := make(chan struct{}, s.opts.concurrency)
	for seq := 0; ; seq++ {
		var r request[T]
		select {
		case r = <-s.reqs:
		case <-s.quit.Done():
			return
		}
		select {
		case sem <- struct{}{}:
		case <-s.quit.Done():
			return
		}
		fut := make(future[T], 1)
		order <- fut // there is room: there is one future per buffer.
		s.wg.Add(1)
		go func() {
			defer s.wg.Done()
			// The call is stopped by either the context of the request or Close.
			ctx, cancel := context.WithCancel(r.ctx)
			stop := context.AfterFunc(s.quit, cancel)
			n, empty, err := s.popat(ctx, seq, r.buf)
			stop()
			cancel()
			<-sem
			fut <- checkBatch(r.buf, n, empty, err)
		}()
	}
}

func (s *Scanner[T]) emit(order <-chan future[T]) {
	defer s.wg.Done()
	defer close(s.out)
	for {
		var fut future[T]
		select {
		case fut = <-order:
		case <-s.quit.Done():
			return
		}
		var b batch[T]
		select {
		case b = <-fut:
		case <-s.quit.Done():
			return
		}
		s.out <- b // there is room: there is one batch per buffer.
		if b.last {
			// Stop the calls that are ahead of the end of the stream.
			s.cancel()
			return
		}
	}
}
