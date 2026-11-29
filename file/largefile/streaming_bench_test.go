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

func BenchmarkStreamingDownload(b *testing.B) {
	const (
		blockSize = 64 * 1024
		size      = 256 * blockSize // 16MiB
		conc      = 8
	)
	for _, latency := range []time.Duration{0, time.Millisecond, 10 * time.Millisecond} {
		rd := &latencyReader{size: size, blockSize: blockSize, latency: latency}
		b.Run(fmt.Sprintf("latency=%v", latency), func(b *testing.B) {
			b.SetBytes(size)
			for range b.N {
				n, _, err := largefile.Stream(context.Background(), rd, io.Discard,
					largefile.WithDownloadConcurrency(conc))
				if err != nil || n != size {
					b.Fatal(n, err)
				}
			}
		})
	}
}
