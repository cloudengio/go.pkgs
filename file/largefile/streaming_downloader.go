// Copyright 2025 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

package largefile

import (
	"context"
	"io"
	"sync"
	"time"

	"cloudeng.io/algo/container/stream"
	"cloudeng.io/errors"
)

// StreamingStatus holds status for a streaming download.
type StreamingStatus struct {
	DownloadStats
	OutOfOrder    int64         // Number of blocks that completed before an earlier block.
	MaxOutOfOrder int64         // Maximum number of completed blocks buffered beyond the next to be written.
	Duration      time.Duration // Total duration of the download.
}

// StreamingDownloader is a downloader that streams data from a large file.
// The downloader uses concurrent byte range requests to fetch data and then
// serializes the responses into a single stream for reading.
type StreamingDownloader struct {
	*downloader
	pipeRd     *io.PipeReader // Reader for streaming data.
	pipeWr     *io.PipeWriter // Writer for streaming data.
	nblocks    int
	mu         sync.Mutex // Protects the fields below.
	done       []bool     // Blocks fetched, by index.
	head       int        // Lowest block not yet fetched.
	waiting    int64      // Fetched blocks held up behind head.
	outOfOrder int64
	maxPending int64
}

// NewStreamingDownloader creates a new StreamingDownloader instance.
func NewStreamingDownloader(file Reader, opts ...DownloadOption) *StreamingDownloader {
	dl := &StreamingDownloader{}
	var options downloadOptions
	for _, opt := range opts {
		opt(&options)
	}
	dl.downloader = newDownloader(file, options)
	dl.pipeRd, dl.pipeWr = io.Pipe() // Create a pipe for streaming data.
	dl.nblocks = NumBlocks(dl.size, dl.blockSize)
	dl.done = make([]bool, dl.nblocks)
	if dl.window <= 0 {
		dl.window = 4 * dl.concurrency
	}
	return dl
}

func (dl *StreamingDownloader) Run(ctx context.Context) (StreamingStatus, error) {
	start := time.Now()
	err := dl.stream(ctx)
	err = errors.Squash(err, context.Canceled, context.DeadlineExceeded)

	st := StreamingStatus{
		DownloadStats: dl.progress.DownloadStats,
		Duration:      time.Since(start),
		OutOfOrder:    dl.outOfOrder,
		MaxOutOfOrder: dl.maxPending,
	}
	cerr := dl.pipeWr.CloseWithError(err)
	if err != nil {
		return st, err
	}
	return st, cerr // Close the writer to signal end of stream.
}

// stream fetches the blocks concurrently and writes them, in order, to the
// pipe. No more than window blocks are ever fetched or buffered beyond the
// first that has yet to be written.
func (dl *StreamingDownloader) stream(ctx context.Context) error {
	sc := stream.NewIndexedScanner(dl.fetchBlock,
		stream.WithBatchSize(1),
		stream.WithConcurrency(min(dl.concurrency, dl.window)),
		stream.WithPrefetch(dl.window-1))
	defer sc.Close()
	for sc.Scan(ctx) {
		if err := dl.writeToPipe(sc.Data()); err != nil {
			return err
		}
	}
	return sc.Err()
}

// Read implements io.Reader.
func (dl *StreamingDownloader) Read(buf []byte) (int, error) {
	return dl.pipeRd.Read(buf)
}

// Reader returns an io.Reader.
func (dl *StreamingDownloader) Reader() io.Reader {
	return dl.pipeRd
}

// ContentLength returns the content length header for the file being
// downloaded.
func (dl *StreamingDownloader) ContentLength() int64 {
	return dl.size
}

// fetchBlock implements stream.PopAt. Without waitForCompletion the first
// failure ends the stream, otherwise a failed block is retried until it
// succeeds or ctx is done.
func (dl *StreamingDownloader) fetchBlock(ctx context.Context, seq int, items []response) (int, bool, error) {
	if seq >= dl.nblocks {
		return 0, true, nil
	}
	req := request{ByteRange: RangeForIndex(seq, dl.size, dl.blockSize)}
	for {
		err := dl.handleGet(ctx, req, func(_ context.Context, resp response) error {
			items[0] = resp
			return nil
		})
		if err == nil {
			break
		}
		if !dl.waitForCompletion || ctx.Err() != nil ||
			errors.Is(err, context.Canceled) ||
			errors.Is(err, context.DeadlineExceeded) ||
			errors.Is(err, ErrInternalError) {
			return 0, false, err
		}
	}
	dl.markDone(seq)
	return 1, seq == dl.nblocks-1, nil
}

// markDone records that seq has been fetched for the out of order statistics.
func (dl *StreamingDownloader) markDone(seq int) {
	dl.mu.Lock()
	defer dl.mu.Unlock()
	dl.done[seq] = true
	if seq != dl.head {
		dl.outOfOrder++
		dl.waiting++
		dl.maxPending = max(dl.maxPending, dl.waiting)
		return
	}
	for dl.head < dl.nblocks && dl.done[dl.head] {
		if dl.head != seq {
			dl.waiting--
		}
		dl.head++
	}
}

func (dl *StreamingDownloader) writeToPipe(resp response) error {
	// The pipe consumes data before Write returns, so resp can be released.
	defer dl.release(resp)
	data := resp.data
	n, err := dl.pipeWr.Write(data)
	if err != nil {
		return err
	}
	if n < len(data) {
		return newInternalStreamingError(io.ErrShortWrite)
	}
	if dl.hash.Hash != nil {
		if _, err := dl.hash.Write(data); err != nil {
			return err
		}
	}
	dl.progress.incrementCacheOrStream(int64(n), 1) // Increment the progress tracker for cached or streamed bytes.
	return nil
}
