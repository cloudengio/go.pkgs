// Copyright 2026 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

package stream_test

import (
	"bytes"
	"errors"
	"io"
	"os"
	"sync"
	"sync/atomic"
	"testing"
	"testing/iotest"
	"time"

	"cloudeng.io/algo/container/stream"
)

func testBytes(n int) []byte {
	b := make([]byte, n)
	for i := range b {
		b[i] = byte(i % 251)
	}
	return b
}

func TestReader(t *testing.T) {
	for _, size := range []int{0, 1, 99, 100, 101, 1000, 12345} {
		data := testBytes(size)
		for _, prefetch := range []int{0, 1, 2, 5} {
			for _, chunk := range []int{1, 7, 100, 4096} {
				opts := []stream.Option{stream.WithBatchSize(chunk), stream.WithPrefetch(prefetch)}
				// A source that returns short reads must be read in full chunks.
				rd := stream.NewReader(iotest.HalfReader(bytes.NewReader(data)), opts...)
				got, err := io.ReadAll(rd)
				if err != nil || !bytes.Equal(got, data) {
					t.Fatalf("size %v prefetch %v chunk %v: got %v bytes, %v", size, prefetch, chunk, len(got), err)
				}
				if err := rd.Close(); err != nil {
					t.Fatal(err)
				}
				// Reads into small buffers, and io.Copy using WriteTo.
				rd = stream.NewReader(bytes.NewReader(data), opts...)
				if err := iotest.TestReader(rd, data); err != nil {
					t.Fatalf("size %v prefetch %v chunk %v: %v", size, prefetch, chunk, err)
				}
				rd.Close()
				var out bytes.Buffer
				rd = stream.NewReader(bytes.NewReader(data), opts...)
				n, err := io.Copy(&out, rd)
				if err != nil || n != int64(size) || !bytes.Equal(out.Bytes(), data) {
					t.Fatalf("size %v prefetch %v chunk %v: copied %v bytes, %v", size, prefetch, chunk, n, err)
				}
				rd.Close()
			}
		}
	}
}

func TestReaderDefaults(t *testing.T) {
	data := testBytes(3*stream.DefaultChunkSize + 17)
	rd := stream.NewReader(bytes.NewReader(data), stream.WithBatchSize(0))
	defer rd.Close()
	got, err := io.ReadAll(rd)
	if err != nil || !bytes.Equal(got, data) {
		t.Fatalf("got %v bytes, %v", len(got), err)
	}
	// EOF is repeatable.
	if n, err := rd.Read(make([]byte, 1)); n != 0 || err != io.EOF {
		t.Errorf("got %v, %v", n, err)
	}
}

func TestReaderError(t *testing.T) {
	errSource := errors.New("source failed")
	data := testBytes(1000)
	for _, wantErr := range []error{errSource, io.ErrUnexpectedEOF} {
		for _, prefetch := range []int{0, 2} {
			src := io.MultiReader(bytes.NewReader(data), iotest.ErrReader(wantErr))
			rd := stream.NewReader(src, stream.WithBatchSize(64), stream.WithPrefetch(prefetch))
			got, err := io.ReadAll(rd)
			if !errors.Is(err, wantErr) {
				t.Errorf("prefetch %v: got %v, want %v", prefetch, err, wantErr)
			}
			if !bytes.Equal(got, data) {
				t.Errorf("prefetch %v: got %v bytes before the error, want %v", prefetch, len(got), len(data))
			}
			rd.Close()

			var out bytes.Buffer
			src = io.MultiReader(bytes.NewReader(data), iotest.ErrReader(wantErr))
			rd = stream.NewReader(src, stream.WithBatchSize(64), stream.WithPrefetch(prefetch))
			if n, err := io.Copy(&out, rd); !errors.Is(err, wantErr) || n != int64(len(data)) {
				t.Errorf("prefetch %v: copied %v bytes, %v", prefetch, n, err)
			}
			rd.Close()
		}
	}
}

type failWriter struct{ n int }

func (w *failWriter) Write(p []byte) (int, error) {
	if w.n <= 0 {
		return 0, io.ErrClosedPipe
	}
	n := min(w.n, len(p))
	w.n -= n
	return n, nil
}

func TestReaderWriteToError(t *testing.T) {
	rd := stream.NewReader(bytes.NewReader(testBytes(1000)), stream.WithBatchSize(100))
	defer rd.Close()
	if _, err := io.Copy(&failWriter{n: 250}, rd); !errors.Is(err, io.ErrClosedPipe) && !errors.Is(err, io.ErrShortWrite) {
		t.Errorf("got %v", err)
	}
}

// countingSource supplies an endless stream, counting the calls to Read.
type countingSource struct{ reads atomic.Int64 }

func (c *countingSource) Read(p []byte) (int, error) {
	c.reads.Add(1)
	return len(p), nil
}

// TestReaderReadAhead ensures that the source is read ahead of the
// consumer, but by no more than prefetch+1 chunks.
func TestReaderReadAhead(t *testing.T) {
	for _, prefetch := range []int{1, 2, 4} {
		src := &countingSource{}
		rd := stream.NewReader(src, stream.WithBatchSize(100), stream.WithPrefetch(prefetch))
		if _, err := rd.Read(make([]byte, 1)); err != nil {
			t.Fatal(err)
		}
		// The consumer is idle, so the source is read until all of the buffers are full.
		deadline := time.Now().Add(5 * time.Second)
		for src.reads.Load() < int64(prefetch+1) && time.Now().Before(deadline) {
			time.Sleep(time.Millisecond)
		}
		time.Sleep(50 * time.Millisecond) // allow for any excess reads.
		if got, want := src.reads.Load(), int64(prefetch+1); got != want {
			t.Errorf("prefetch %v: got %v reads, want %v", prefetch, got, want)
		}
		rd.Close()
	}
}

// blockingSource returns one chunk and then blocks in Read until released.
type blockingSource struct {
	entered chan struct{}
	release chan struct{}
	once    sync.Once
	first   atomic.Bool
}

func (b *blockingSource) Read(p []byte) (int, error) {
	if b.first.CompareAndSwap(false, true) {
		return len(p), nil
	}
	b.once.Do(func() { close(b.entered) })
	<-b.release
	return 0, io.EOF
}

// TestReaderClose ensures that Close waits for the source to return and that
// the Reader cannot be used afterwards.
func TestReaderClose(t *testing.T) {
	src := &blockingSource{entered: make(chan struct{}), release: make(chan struct{})}
	rd := stream.NewReader(src)
	if _, err := rd.Read(make([]byte, 1)); err != nil {
		t.Fatal(err)
	}
	<-src.entered // the prefetching goroutine is blocked in the source.

	closed := make(chan error, 1)
	go func() { closed <- rd.Close() }()
	select {
	case err := <-closed:
		t.Fatalf("Close returned (%v) whilst the source was still being read", err)
	case <-time.After(50 * time.Millisecond):
	}
	close(src.release)
	select {
	case err := <-closed:
		if err != nil {
			t.Error(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Close did not return once the source returned")
	}
	if _, err := rd.Read(make([]byte, 1)); !errors.Is(err, os.ErrClosed) {
		t.Errorf("got %v, want %v", err, os.ErrClosed)
	}
	if err := rd.Close(); err != nil {
		t.Errorf("second Close: %v", err)
	}
}

func TestReaderCloseMidStream(t *testing.T) {
	src := &countingSource{}
	rd := stream.NewReader(src, stream.WithBatchSize(10))
	buf := make([]byte, 25)
	if _, err := io.ReadFull(rd, buf); err != nil {
		t.Fatal(err)
	}
	if err := rd.Close(); err != nil {
		t.Fatal(err)
	}
	n := src.reads.Load()
	time.Sleep(20 * time.Millisecond)
	if src.reads.Load() != n {
		t.Error("source read after Close returned")
	}
}
