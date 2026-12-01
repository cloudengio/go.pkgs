// Copyright 2026 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

package stream

import (
	"context"
	"io"
	"os"
)

// DefaultChunkSize is the number of bytes that NewReader reads at a time
// unless WithBatchSize is used.
const DefaultChunkSize = 256 * 1024

// reader implements io.ReadCloser and io.WriterTo over a Scanner of bytes,
// working with whole batches rather than a byte at a time.
type reader struct {
	sc *Scanner[byte]
}

// NewReader returns an io.ReadCloser that reads r ahead of its caller, in
// chunks of WithBatchSize bytes (DefaultChunkSize if not set), using a
// goroutine, so that reading r overlaps with the caller's use of the data.
// At most WithPrefetch+1 chunks (DefaultPrefetch if not set) are held,
// regardless of the size of the stream. The data read before an error is
// returned before that error. Data is returned in chunks by WriteTo, as used
// by io.Copy, without being copied.
//
// There are two ways to use NewReader with a decompressor:
//
//	// 1. Wrap the decompressor to overlap decompression with the
//	// processing of its output.
//	zr, _ := gzip.NewReader(src)
//	rd := stream.NewReader(zr)
//
//	// 2. Wrap the source to overlap reading it, from disk or the network,
//	// with decompression.
//	zr, _ := gzip.NewReader(stream.NewReader(src))
//
// Both can be used together. Each adds a goroutine that runs one stage of
// the pipeline, so the elapsed time approaches that of the slowest stage
// rather than the sum of them all, provided that there are cores for them
// to run on. A decompressor is not itself parallelised, so, for example, if
// decompression is the slowest stage the elapsed time is still that of
// decompression, plus the processing of the final chunk.
//
// Close stops the prefetching and waits for the goroutine doing it, which
// may be blocked in a call to r.Read, to exit. If r can block indefinitely,
// close it first, or concurrently, to unblock it. Close does not close r,
// which can be used again once Close returns. A Reader is not safe for
// concurrent use.
func NewReader(r io.Reader, opts ...Option) io.ReadCloser {
	o := newOptionsFrom(options{batchSize: DefaultChunkSize, prefetch: DefaultPrefetch, concurrency: DefaultConcurrency}, opts)
	popn := func(_ context.Context, chunk []byte) (int, bool, error) {
		n := 0
		for n < len(chunk) {
			nn, err := r.Read(chunk[n:])
			n += nn
			if err == io.EOF {
				return n, true, nil
			}
			if err != nil {
				return n, false, err
			}
		}
		return n, false, nil
	}
	return &reader{sc: newScanner(popn, o)}
}

// end returns the error for a Read that finds no more data.
func (r *reader) end() error {
	if r.sc.closed {
		return os.ErrClosed
	}
	if err := r.sc.Err(); err != nil {
		return err
	}
	return io.EOF
}

// Read implements io.Reader.
func (r *reader) Read(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	if !r.sc.advance(context.Background()) {
		return 0, r.end()
	}
	n := copy(p, r.sc.cur[r.sc.pos:])
	r.sc.pos += n
	return n, nil
}

// WriteTo implements io.WriterTo.
func (r *reader) WriteTo(w io.Writer) (int64, error) {
	var total int64
	for r.sc.advance(context.Background()) {
		rest := r.sc.cur[r.sc.pos:]
		n, err := w.Write(rest)
		r.sc.pos += n
		total += int64(n)
		if err != nil {
			return total, err
		}
		if n < len(rest) {
			return total, io.ErrShortWrite
		}
	}
	if err := r.end(); err != io.EOF {
		return total, err
	}
	return total, nil
}

// Close implements io.Closer.
func (r *reader) Close() error {
	return r.sc.Close()
}
