// Copyright 2026 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

package largefile_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"cloudeng.io/file/largefile"
)

// funcReader wraps a sliceReader with a GetReader override.
type funcReader struct {
	*sliceReader
	get func(ctx context.Context, from, to int64) (io.ReadCloser, largefile.RetryResponse, error)
}

func (f *funcReader) GetReader(ctx context.Context, from, to int64) (io.ReadCloser, largefile.RetryResponse, error) {
	return f.get(ctx, from, to)
}

var errBlock = errors.New("block failed")

// TestStreamingFailedBlock ensures that, when not waiting for completion, a
// permanently failed block ends the stream: the blocks before it are
// written, its error is returned and any later blocks are cancelled.
func TestStreamingFailedBlock(t *testing.T) {
	const (
		blockSize = 100
		failAt    = 5
	)
	data := testData(blockSize * 30)
	sr := &sliceReader{data: data, blockSize: blockSize}
	var cancelled atomic.Int64
	r := &funcReader{sliceReader: sr}
	r.get = func(ctx context.Context, from, to int64) (io.ReadCloser, largefile.RetryResponse, error) {
		switch blk := int(from) / blockSize; {
		case blk == failAt:
			time.Sleep(50 * time.Millisecond) // let later blocks get under way.
			return nil, nil, errBlock
		case blk > failAt:
			<-ctx.Done() // only returns if cancelled.
			cancelled.Add(1)
			return nil, nil, ctx.Err()
		}
		return sr.GetReader(ctx, from, to)
	}
	dl := largefile.NewStreamingDownloader(r,
		largefile.WithDownloadConcurrency(4), largefile.WithDownloadWindow(8))

	done := make(chan struct{})
	var got []byte
	var err error
	go func() {
		defer close(done)
		got, _, err = streamAll(t, dl)
	}()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("download did not end: later blocks were not cancelled")
	}
	if !errors.Is(err, errBlock) {
		t.Errorf("got %v, want %v", err, errBlock)
	}
	if want := data[:failAt*blockSize]; !bytes.Equal(got, want) {
		t.Errorf("got %v bytes, want the %v bytes before the failed block", len(got), len(want))
	}
	if cancelled.Load() == 0 {
		t.Error("expected blocks after the failure to be cancelled")
	}
}

// TestStreamingReaderClosed ensures that a consumer that stops reading ends
// the download with its error, rather than the failed write being retried as
// though the block had failed to download.
func TestStreamingReaderClosed(t *testing.T) {
	errStop := errors.New("consumer stopped")
	for _, wait := range []bool{false, true} {
		data := testData(100 * 200)
		sr := &sliceReader{data: data, blockSize: 100}
		dl := largefile.NewStreamingDownloader(sr,
			largefile.WithDownloadConcurrency(4),
			largefile.WithDownloadWaitForCompletion(wait))
		type result struct {
			st  largefile.StreamingStatus
			err error
		}
		ch := make(chan result, 1)
		go func() {
			st, err := dl.Run(context.Background())
			ch <- result{st, err}
		}()
		if _, err := io.ReadFull(dl.Reader(), make([]byte, 150)); err != nil {
			t.Fatal(err)
		}
		dl.Reader().(*io.PipeReader).CloseWithError(errStop) //nolint:errcheck
		select {
		case res := <-ch:
			if !errors.Is(res.err, errStop) {
				t.Errorf("wait=%v: got %v, want %v", wait, res.err, errStop)
			}
		case <-time.After(10 * time.Second):
			t.Fatalf("wait=%v: Run did not return after the reader was closed", wait)
		}
		if n := sr.opened.Load(); n >= 200 {
			t.Errorf("wait=%v: fetched all %v blocks after the reader was closed", wait, n)
		}
	}
}

// TestStreamingRetryRepeatedly ensures that a block that fails repeatedly is
// retried until it succeeds when waiting for completion, whilst the other
// blocks are fetched.
func TestStreamingRetryRepeatedly(t *testing.T) {
	const blockSize = 100
	data := testData(blockSize * 20)
	sr := &sliceReader{data: data, blockSize: blockSize}
	var attempts atomic.Int64
	r := &funcReader{sliceReader: sr}
	r.get = func(ctx context.Context, from, to int64) (io.ReadCloser, largefile.RetryResponse, error) {
		if from == 3*blockSize && attempts.Add(1) <= 5 {
			return nil, nil, errBlock
		}
		return sr.GetReader(ctx, from, to)
	}
	dl := largefile.NewStreamingDownloader(r,
		largefile.WithDownloadConcurrency(3),
		largefile.WithDownloadWaitForCompletion(true))
	got, _, err := streamAll(t, dl)
	if err != nil || !bytes.Equal(got, data) {
		t.Fatalf("got %v bytes, %v", len(got), err)
	}
	if n := attempts.Load(); n != 6 {
		t.Errorf("got %v attempts, want 6", n)
	}
}

// TestStreamingWindowBelowConcurrency ensures that no more than window
// blocks are ever being fetched when the window is smaller than the
// concurrency.
func TestStreamingWindowBelowConcurrency(t *testing.T) {
	const (
		blockSize = 100
		window    = 2
	)
	data := testData(blockSize * 40)
	sr := &sliceReader{data: data, blockSize: blockSize}
	var mu sync.Mutex
	var inflight, highest int
	r := &funcReader{sliceReader: sr}
	r.get = func(ctx context.Context, from, to int64) (io.ReadCloser, largefile.RetryResponse, error) {
		mu.Lock()
		inflight++
		highest = max(highest, inflight)
		mu.Unlock()
		time.Sleep(time.Millisecond)
		mu.Lock()
		inflight--
		mu.Unlock()
		return sr.GetReader(ctx, from, to)
	}
	dl := largefile.NewStreamingDownloader(r,
		largefile.WithDownloadConcurrency(8), largefile.WithDownloadWindow(window))
	got, _, err := streamAll(t, dl)
	if err != nil || !bytes.Equal(got, data) {
		t.Fatalf("got %v bytes, %v", len(got), err)
	}
	if highest > window {
		t.Errorf("%v blocks in flight, want at most %v", highest, window)
	}
	if highest < 2 {
		t.Errorf("%v blocks in flight, want some overlap", highest)
	}
}
