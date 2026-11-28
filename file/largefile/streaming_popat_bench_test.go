// Copyright 2026 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

package largefile_test

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"testing"
	"time"

	"cloudeng.io/algo/container/stream"
	"cloudeng.io/algo/digests"
	"cloudeng.io/file/largefile"
)

// latencyReader serves a zero filled file, delaying each GetReader by
// a deterministic, per-block jitter of between latency and 2*latency.
type latencyReader struct {
	size      int64
	blockSize int
	latency   time.Duration
}

func (r *latencyReader) Name() string { return "bench" }
func (r *latencyReader) ContentLengthAndBlockSize() (int64, int) {
	return r.size, r.blockSize
}
func (r *latencyReader) Digest() digests.Hash { return digests.Hash{} }
func (r *latencyReader) GetReader(ctx context.Context, from, to int64) (io.ReadCloser, largefile.RetryResponse, error) {
	if r.latency > 0 {
		jitter := time.Duration((from/int64(r.blockSize))*7%11) * r.latency / 10
		select {
		case <-time.After(r.latency + jitter):
		case <-ctx.Done():
			return nil, nil, ctx.Err()
		}
	}
	return io.NopCloser(bytes.NewReader(make([]byte, to-from+1))), nil, nil
}

// streamIndexed is a prototype of Stream built on stream.NewIndexedScanner.
// It has no retries; it is intended for comparing throughput only.
func streamIndexed(ctx context.Context, src largefile.Reader, w io.Writer, concurrency, window int) (int64, error) {
	size, blockSize := src.ContentLengthAndBlockSize()
	popat := func(ctx context.Context, seq int, items [][]byte) (int, bool, error) {
		from := int64(seq) * int64(blockSize)
		if from >= size {
			return 0, true, nil
		}
		to := min(from+int64(blockSize), size) - 1
		rd, _, err := src.GetReader(ctx, from, to)
		if err != nil {
			return 0, false, err
		}
		defer rd.Close()
		buf := make([]byte, to-from+1)
		if _, err := io.ReadFull(rd, buf); err != nil {
			return 0, false, err
		}
		items[0] = buf
		return 1, to+1 >= size, nil
	}
	sc := stream.NewIndexedScanner(popat,
		stream.WithBatchSize(1),
		stream.WithConcurrency(concurrency),
		stream.WithPrefetch(window))
	defer sc.Close()
	var total int64
	for sc.Scan(ctx) {
		n, err := w.Write(sc.Data())
		total += int64(n)
		if err != nil {
			return total, err
		}
	}
	return total, sc.Err()
}

func BenchmarkStreamingDownload(b *testing.B) {
	const (
		blockSize = 64 * 1024
		size      = 256 * blockSize // 16MiB
		conc      = 8
	)
	for _, latency := range []time.Duration{0, time.Millisecond, 10 * time.Millisecond} {
		rd := &latencyReader{size: size, blockSize: blockSize, latency: latency}
		b.Run(fmt.Sprintf("current/latency=%v", latency), func(b *testing.B) {
			b.SetBytes(size)
			for range b.N {
				n, _, err := largefile.Stream(context.Background(), rd, io.Discard,
					largefile.WithDownloadConcurrency(conc))
				if err != nil || n != size {
					b.Fatal(n, err)
				}
			}
		})
		b.Run(fmt.Sprintf("indexed/latency=%v", latency), func(b *testing.B) {
			b.SetBytes(size)
			for range b.N {
				n, err := streamIndexed(context.Background(), rd, io.Discard, conc, 4*conc)
				if err != nil || n != size {
					b.Fatal(n, err)
				}
			}
		})
	}
}
