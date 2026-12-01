// Copyright 2026 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

package stream_test

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"fmt"
	"hash"
	"io"
	"sync"
	"testing"
	"time"

	"cloudeng.io/algo/container/stream"
)

const benchSize = 32 << 20

var (
	benchOnce sync.Once
	benchGzip []byte
	benchLen  int64 // the uncompressed size of benchGzip.
)

// benchData returns about benchSize bytes of compressed, text-like, data and
// its uncompressed size.
func benchData() ([]byte, int64) {
	benchOnce.Do(func() {
		words := []string{"stream", "reader", "prefetch", "chunk", "batch", "gzip", "overlap", "the", "of", "and", "a", "to"}
		var buf bytes.Buffer
		zw := gzip.NewWriter(&buf)
		x := uint64(88172645463325252)
		written := 0
		for written < benchSize {
			x ^= x << 13
			x ^= x >> 7
			x ^= x << 17
			n, _ := zw.Write([]byte(words[x%uint64(len(words))] + " "))
			written += n
		}
		zw.Close()
		benchGzip = buf.Bytes()
		benchLen = int64(written)
	})
	return benchGzip, benchLen
}

// hasher hashes everything written to it rounds times, to stand in for
// processing that costs more or less than decompression.
type hasher struct {
	h      hash.Hash
	rounds int
}

func (h *hasher) Write(p []byte) (int, error) {
	for range h.rounds {
		h.h.Write(p) //nolint:errcheck
	}
	return len(p), nil
}

// slowSource delays each Read in proportion to the bytes read, to stand in
// for a disk or network.
type slowSource struct {
	io.Reader
	perKiB time.Duration
}

func (s slowSource) Read(p []byte) (int, error) {
	n, err := s.Reader.Read(p[:min(len(p), 64<<10)])
	time.Sleep(time.Duration(n/1024) * s.perKiB)
	return n, err
}

func runGzip(b *testing.B, rounds int, source func(io.Reader) io.Reader, wrapSource, wrapDecompressor bool) {
	data, size := benchData()
	b.SetBytes(size)
	for range b.N {
		var closers []io.Closer
		var src io.Reader = bytes.NewReader(data)
		if source != nil {
			src = source(src)
		}
		if wrapSource {
			rd := stream.NewReader(src)
			closers = append(closers, rd)
			src = rd
		}
		zr, err := gzip.NewReader(src)
		if err != nil {
			b.Fatal(err)
		}
		var rd io.Reader = zr
		if wrapDecompressor {
			prd := stream.NewReader(zr)
			closers = append(closers, prd)
			rd = prd
		}
		h := &hasher{h: sha256.New(), rounds: rounds}
		n, err := io.Copy(h, rd)
		for i := len(closers) - 1; i >= 0; i-- {
			closers[i].Close() //nolint:errcheck
		}
		if err != nil || n != size {
			b.Fatal(n, err)
		}
	}
}

// BenchmarkReaderGzip measures decompressing and then hashing a gzip file with
// processing that costs less than, about as much as, and more than
// decompression, with and without NewReader wrapping the decompressor.
func BenchmarkReaderGzip(b *testing.B) {
	for _, rounds := range []int{1, 4, 16} {
		for _, wrap := range []bool{false, true} {
			b.Run(fmt.Sprintf("work=%v/decompressor-wrapped=%v", rounds, wrap), func(b *testing.B) {
				runGzip(b, rounds, nil, false, wrap)
			})
		}
	}
}

// BenchmarkReaderGzipSlowSource measures the same with a source that takes
// about 35ms, 70ms and 140ms to read, compared to the 70ms or so that it takes
// to decompress and hash, with and without NewReader wrapping the source. The
// final cases wrap both the source and the decompressor.
func BenchmarkReaderGzipSlowSource(b *testing.B) {
	for _, perKiB := range []time.Duration{6 * time.Microsecond, 12 * time.Microsecond, 24 * time.Microsecond} {
		slow := func(r io.Reader) io.Reader { return slowSource{r, perKiB} }
		for _, wrap := range []bool{false, true} {
			b.Run(fmt.Sprintf("perKiB=%v/source-wrapped=%v", perKiB, wrap), func(b *testing.B) {
				runGzip(b, 1, slow, wrap, false)
			})
		}
	}
	slow := func(r io.Reader) io.Reader { return slowSource{r, 12 * time.Microsecond} }
	b.Run("work=4/neither-wrapped", func(b *testing.B) { runGzip(b, 4, slow, false, false) })
	b.Run("work=4/both-wrapped", func(b *testing.B) { runGzip(b, 4, slow, true, true) })
}
