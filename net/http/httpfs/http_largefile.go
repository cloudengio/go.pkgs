// Copyright 2023 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

package httpfs

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"cloudeng.io/algo/digests"
	"cloudeng.io/file/largefile"
	"cloudeng.io/net/http/httperror"
	"cloudeng.io/net/http/httpfs/rfc9530"
)

// LargeFile implements largefile.Reader for large files accessed via
// HTTP. Such files must support range requests, and the
// "Accept-Ranges" header must be set to "bytes". If the server does not
// support range requests, it returns ErrNoRangeSupport.
// A HEAD request is made to the file to determine its content length
// and digest (if available). The file must be capable of being read
// concurrently in blocks of a specified range. Partial reads are
// treated as errors.
type LargeFile struct {
	largeFileOptions
	name          string
	contentLength int64
	digest        digests.Hash
}

var ErrNoRangeSupport = &errNoRangeSupport{}

type errNoRangeSupport struct{}

func (e *errNoRangeSupport) Error() string {
	return "does not support range requests"
}

type LargeFileOption func(o *largeFileOptions)

type largeFileOptions struct {
	transport http.RoundTripper
	userAgent string
	logger    *slog.Logger // Optional logger for debugging.
	blockSize int
	delay     time.Duration
	digest    digests.Hash // Optional digest for the file.
}

// WithLargeFileBlockSize sets the block size for reading large files.
func WithLargeFileBlockSize(blockSize int) LargeFileOption {
	return func(o *largeFileOptions) {
		o.blockSize = blockSize
	}
}

// WithLargeFileLogger sets the logger. If not set, a discard logger is used.
func WithLargeFileLogger(slog *slog.Logger) LargeFileOption {
	return func(o *largeFileOptions) {
		o.logger = slog
	}
}

// WithLargeFileTransport sets the HTTP transport for making requests, if not
// set a simple default is used. It overrides WithLargeFileRoundTripper
// if used after it.
func WithLargeFileTransport(transport *http.Transport) LargeFileOption {
	return func(o *largeFileOptions) {
		if transport != nil {
			o.transport = transport
		}
	}
}

// WithLargeFileRoundTripper sets the http.RoundTripper used for making
// requests, allowing requests to be wrapped, for example to add
// authentication or instrumentation. It overrides WithLargeFileTransport
// if used after it.
func WithLargeFileRoundTripper(rt http.RoundTripper) LargeFileOption {
	return func(o *largeFileOptions) {
		if rt != nil {
			o.transport = rt
		}
	}
}

// WithLargeFileUserAgent sets the User-Agent header sent with every request.
// Some servers, such as Wikimedia's, reject Go's default User-Agent.
func WithLargeFileUserAgent(userAgent string) LargeFileOption {
	return func(o *largeFileOptions) {
		o.userAgent = userAgent
	}
}

// WithDefaultRetryDelay sets the default retry delay for HTTP requests.
// This is used when the server responds with a 503 Service Unavailable status
// but does not provide a Retry-After header or that header cannot be parsed.
// The default value is 1 minute.
func WithDefaultRetryDelay(delay time.Duration) LargeFileOption {
	return func(o *largeFileOptions) {
		o.delay = delay
	}
}

// WithLargeFileDigest sets the digest for the large file.
func WithLargeFileDigest(dig digests.Hash) LargeFileOption {
	return func(o *largeFileOptions) {
		o.digest = dig
	}
}

const DefaultLargeFileBlockSize = 1024 * 16 // Default block size is 16 KiB.

// OpenLargeFile opens a large file for concurrent reading using file.largefile.Reader.
func NewLargeFile(ctx context.Context, name string, opts ...LargeFileOption) (largefile.Reader, error) {
	lf := &LargeFile{name: name}
	lf.logger = slog.New(slog.DiscardHandler)
	lf.transport = &http.Transport{}
	lf.delay = time.Minute // default retry delay is 1 minute
	for _, opt := range opts {
		opt(&lf.largeFileOptions)
	}
	if lf.blockSize <= 0 {
		lf.blockSize = DefaultLargeFileBlockSize // Default block size is 16 KiB.
	}
	client := &http.Client{
		Transport: lf.transport,
	}
	req, err := lf.newRequest(ctx, http.MethodHead)
	if err != nil {
		return nil, err
	}
	resp, err := client.Do(req) //nolint:gosec // G704 is overly restrictive here.
	if err := httperror.CheckResponse(err, resp); err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.Header.Get("Accept-Ranges") != "bytes" {
		return nil, ErrNoRangeSupport
	}
	if digestHeader := resp.Header.Get(rfc9530.ReprDigestHeader); len(digestHeader) > 0 {
		hdrDigests, err := rfc9530.ParseReprDigest(digestHeader)
		if err != nil {
			return nil, err
		}
		hdrDigest, ok := rfc9530.ChooseDigest(hdrDigests, "sha1", "sha-1", "sha256", "sha-256", "sha512", "sha-512")
		if !ok {
			return nil, fmt.Errorf("no suitable digest found")
		}
		algo, _, digest, err := rfc9530.ParseAlgoDigest(hdrDigest)
		if err != nil {
			return nil, fmt.Errorf("failed to parse digest: %w", err)
		}
		lf.digest, err = digests.New(algo, digest)
		if err != nil {
			return nil, fmt.Errorf("failed to create digest hash: %w", err)
		}
	}
	lf.contentLength = resp.ContentLength
	return lf, nil
}

func (f *LargeFile) newRequest(ctx context.Context, method string) (*http.Request, error) {
	req, err := http.NewRequestWithContext(ctx, method, f.name, nil)
	if err != nil {
		return nil, err
	}
	if f.userAgent != "" {
		req.Header.Set("User-Agent", f.userAgent)
	}
	return req, nil
}

// Name implements largefile.Reader.
func (f *LargeFile) Name() string {
	return f.name
}

func (f *LargeFile) ContentLengthAndBlockSize() (int64, int) {
	return f.contentLength, f.blockSize
}

func (f *LargeFile) Digest() digests.Hash {
	return f.digest
}

func (f *LargeFile) GetReader(ctx context.Context, from, to int64) (io.ReadCloser, largefile.RetryResponse, error) {
	client := &http.Client{
		Transport: f.transport,
	}
	req, err := f.newRequest(ctx, http.MethodGet)
	if err != nil {
		return nil, nil, err
	}
	req.Header["Range"] = []string{fmt.Sprintf("bytes=%d-%d", from, to)}
	resp, err := client.Do(req) //nolint:gosec // G704 is overly restrictive here.
	if err == nil {
		switch resp.StatusCode {
		case http.StatusOK, http.StatusPartialContent:
			return resp.Body, nil, nil
		case http.StatusServiceUnavailable:
			return nil, f.newHTTRetryResponse(resp), nil
		default:
			bodyPreview, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
			f.logger.Error("unexpected status code",
				"pkg", "cloudeng.io/net/http/httpfs",
				"url", f.name,
				"status", resp.Status,
				"code", resp.StatusCode,
				"body_preview", string(bodyPreview))
			f.closeBody(resp)
			return nil, nil, fmt.Errorf("bad status code: %v", resp.Status)
		}
	}
	f.closeBody(resp)
	return nil, nil, fmt.Errorf("failed to get reader: %w", err)
}

func (f *LargeFile) closeBody(resp *http.Response) {
	if resp != nil && resp.Body != nil {
		// Close the response body to avoid resource leaks.
		resp.Body.Close()
	}
}

func (f *LargeFile) newHTTRetryResponse(resp *http.Response) largefile.RetryResponse {
	defer f.closeBody(resp)
	delay, err := parseRetryAfterHeader(resp)
	if err != nil {
		f.logger.Error("failed to parse Retry-After header",
			"pkg", "cloudeng.io/net/http/httpfs",
			"retry-after", resp.Header.Get("Retry-After"),
			"error", err)
		// Default delay if parsing fails.
		delay = f.delay
	}
	return &httpRetryResponse{
		duration: delay,
	}
}

type httpRetryResponse struct {
	duration time.Duration
}

func (r *httpRetryResponse) IsRetryable() bool {
	return true
}

func (r *httpRetryResponse) BackoffDuration() (bool, time.Duration) {
	return r.duration != 0, r.duration
}

// ParseRetryAfter parses the value of a Retry-After header.
// It returns a struct containing the calculated retry time and the delay duration,
// or an error if the header is missing or malformed.
func parseRetryAfterHeader(response *http.Response) (time.Duration, error) {
	if response == nil {
		return 0, nil
	}
	retryAfter := response.Header.Get("Retry-After")
	if retryAfter == "" {
		return 0, nil // No Retry-After header, no delay.
	}

	if retryAfter == "" {
		return 0, nil
	}

	// First, try to parse it as an integer (delay-seconds).
	if seconds, err := strconv.Atoi(retryAfter); err == nil {
		if seconds < 0 {
			return 0, fmt.Errorf("invalid negative value for retry-after in seconds: %d", seconds)
		}
		return time.Duration(seconds) * time.Second, nil
	}

	// If it's not an integer, try to parse it as an HTTP-date.
	if retryAt, err := http.ParseTime(retryAfter); err == nil {
		return time.Until(retryAt), nil
	}

	// If neither format works, the header is malformed.
	return 0, fmt.Errorf("unrecognized format for retry-after header: %q", retryAfter)
}
