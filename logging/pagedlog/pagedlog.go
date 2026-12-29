// Copyright 2026 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

// Package pagedlog provides paged access to newline separated logs, such as
// JSON Lines, logfmt or plain text, that may be too large to load into memory.
// It reads logs written by other programs, including logs that are being
// appended to and rotated as they are read. Each line is one entry, which is
// decoded by a Decoder, so any encoding with one entry per line is supported.
//
// A log is an ordered set of files, newest first, such as a file and its
// rotated backups (app.log, app.log.1, ...). A Reader returns pages of
// entries, decoded from the log's lines, either backwards from the newest
// entry (Latest, Before) or forwards from the oldest or from a given position
// (After). Files are read in fixed size chunks, so the cost of reading a page
// depends on the size of the page, not on the size of the log, and lines that
// are longer than a configurable limit are skipped rather than accumulated.
//
// A position in a log is a Cursor: a byte offset in a file, which is
// identified by its identity in the file system rather than by its name, so
// that a cursor remains valid when a log is rotated and its file renamed.
// Once rotation deletes the file, reading backwards from the cursor returns
// nothing, and reading forwards starts from the oldest entry that remains,
// with Page.Reset set. If the file is instead rewritten in place, e.g.
// truncated by copytruncate rotation, reading forwards starts from the start
// of the file, again with Page.Reset set. See Cursor for how files are
// identified and the limits of doing so.
//
// The last line of a log's newest file is ignored until it is terminated by
// a newline, since it may still be being written. Lines in older files need
// not be terminated.
package pagedlog

import (
	"bytes"
	"encoding/json"
	"errors"
)

// Cursor is a position in a log: a byte offset in one of its files, which is
// at the start of a line or at the end of the file. The zero Cursor refers to
// no position.
//
// A file is identified by its device, its inode (file index on Windows) and,
// where the system and file system record one, its birth (creation) time,
// as returned by cloudeng.io/sys/fileid.
// File systems reuse the inodes of deleted files, and the birth time
// distinguishes the new file from the old in all but rare cases, such as a
// file created within the same tick of a coarse file system clock as the
// deleted one. A fingerprint of the file's first line detects a file that
// has been rewritten in place, and also a reused inode where the birth time
// is not available, unless the new file starts with the same line.
//
// Cursors may be held by the process that obtained them, or encoded with
// MarshalText, e.g. as page tokens for the clients of an API, and decoded
// with UnmarshalText, by any process with a Reader for the same files on the
// same host. File identities are local to a host, and may change when a file
// system is remounted, as device numbers can; a cursor whose file is not
// found is treated as referring to a file that is no longer part of the log.
// A cursor is meaningful only to a Reader for the log it came from: given to
// a Reader for another log, it too refers to no file of that log.
//
// Since a cursor may come from outside the process, a Reader does not trust
// it. A cursor whose offset is not at the start of a line, as can happen for
// a cursor that is stale or has been forged, is treated as referring to the
// start of the next line, so that no partial line is ever returned. Reading
// from a cursor only ever reads the files of the Reader's log.
//
// Only cursors returned by a Reader, or decoded from them, carry the device,
// birth time and fingerprint; a Cursor created from File and Offset alone
// matches any file with that inode. Cursors are comparable, but a cursor
// returned before a file's first line was complete has no fingerprint and so
// differs from one for the same position returned later.
type Cursor struct {
	// File is the inode, or file index on Windows, of the file.
	File uint64
	// Offset is the byte offset in the file.
	Offset int64

	dev   uint64
	btime int64
	sig   uint64
}

// IsZero reports whether c is the zero Cursor.
func (c Cursor) IsZero() bool {
	return c == Cursor{}
}

// Entry is a value decoded from a line of a log, together with where the
// line is: between Start and End, which includes the line's newline.
type Entry[T any] struct {
	Value      T
	Start, End Cursor
}

// Page is a page of entries read from a log: newest first when read
// backwards and oldest first when read forwards.
type Page[T any] struct {
	// Entries are the entries read, in the order read.
	Entries []Entry[T]
	// Next is where to continue reading from. When reading backwards it is
	// set only if HasMore is. When reading forwards it is set whenever the
	// log has a file, so that entries appended later can be read from it.
	Next Cursor
	// HasMore reports whether there may be more entries in the direction read.
	HasMore bool
	// Skipped is the number of lines that were skipped because they could
	// not be decoded or were longer than the maximum line size.
	Skipped int
	// Reset is set when reading forwards from a cursor whose file no longer
	// exists, or has been truncated to before the cursor, so that reading
	// restarted from the oldest entry, or the start of the truncated file.
	Reset bool
}

// ErrSkip may be returned by a Decoder to skip a line without counting it in
// Page.Skipped, e.g. to select only lines of interest.
var ErrSkip = errors.New("pagedlog: skip line")

// Decoder decodes a line of a log, which does not include its terminating
// newline, or a carriage return before it, and is never empty. White space is
// otherwise left as is. The line must not be retained since its storage is
// reused. A Decoder returns ErrSkip to skip a line; any other error skips it
// and counts it in Page.Skipped.
type Decoder[T any] func(line []byte) (T, error)

// JSONDecoder returns a Decoder that uses json.Unmarshal. Lines that consist
// only of white space are skipped.
func JSONDecoder[T any]() Decoder[T] {
	return func(line []byte) (T, error) {
		var v T
		if len(bytes.TrimSpace(line)) == 0 {
			return v, ErrSkip
		}
		err := json.Unmarshal(line, &v)
		return v, err
	}
}

// StringDecoder is a Decoder that returns each line as a string.
func StringDecoder(line []byte) (string, error) {
	return string(line), nil
}

const (
	// DefaultChunkSize is the default size of the chunks that files are read in.
	DefaultChunkSize = 32 * 1024
	// DefaultMaxLineSize is the default size of the longest line that is
	// decoded; longer lines are skipped.
	DefaultMaxLineSize = 1024 * 1024
)

type options struct {
	chunkSize   int
	maxLineSize int
}

func newOptions(opts []Option) options {
	o := options{
		chunkSize:   DefaultChunkSize,
		maxLineSize: DefaultMaxLineSize,
	}
	for _, opt := range opts {
		opt(&o)
	}
	return o
}

// Option configures a Reader.
type Option func(*options)

// WithChunkSize sets the size of the chunks that files are read in, which is
// at least 64 bytes.
func WithChunkSize(n int) Option {
	return func(o *options) {
		o.chunkSize = max(64, n)
	}
}

// WithMaxLineSize sets the size of the longest line that is decoded; longer
// lines are skipped, and counted in Page.Skipped, without being held in
// memory.
func WithMaxLineSize(n int) Option {
	return func(o *options) {
		o.maxLineSize = max(1, n)
	}
}
