// Copyright 2026 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

package pagedlog

import (
	"bytes"
	"errors"
	"fmt"
	"hash/fnv"
	"io"
	"io/fs"
	"os"
)

const sigPrefixLimit = 256

// file is an open file of a log, with its identity, start-of-file fingerprint,
// and size when opened.
type file struct {
	f    *os.File
	id   uint64
	sig  uint64
	size int64
}

func (f file) cursor(offset int64) Cursor {
	return Cursor{File: f.id, Offset: offset, sig: f.sig}
}

// fileSig returns a non-zero FNV-1a fingerprint of the first complete line
// (up to sigPrefixLimit bytes) of f, or 0 if the file does not yet have a
// complete line or sigPrefixLimit bytes. Because logs are append-only, this
// fingerprint is stable across appends and rotations, and changes if a deleted
// file's inode is reused for a new file.
func fileSig(f *os.File, size int64) (uint64, error) {
	if size == 0 {
		return 0, nil
	}
	var buf [sigPrefixLimit]byte
	want := min(size, int64(len(buf)))
	n, err := f.ReadAt(buf[:want], 0)
	if err != nil && !errors.Is(err, io.EOF) {
		return 0, err
	}
	b := buf[:n]
	if i := bytes.IndexByte(b, '\n'); i >= 0 {
		b = b[:i+1]
	} else if n < len(buf) {
		return 0, nil
	}
	h := fnv.New64a()
	_, _ = h.Write(b)
	return h.Sum64() | 1, nil
}

// readAt fills buf from off, which must lie within the size recorded when
// the file was opened.
func (f file) readAt(buf []byte, off int64) error {
	n, err := f.f.ReadAt(buf, off)
	if n == len(buf) {
		return nil
	}
	if err == nil || errors.Is(err, io.EOF) {
		return fmt.Errorf("%v: truncated while being read: %w", f.f.Name(), io.ErrUnexpectedEOF)
	}
	return err
}

// snapshot is the open files of a log, newest first. Files that do not exist
// are omitted, as are files already opened under another name, as happens
// when a log is rotated while being opened.
type snapshot []file

func openSnapshot(names []string) (snapshot, error) {
	s := make(snapshot, 0, len(names))
	for _, name := range names {
		f, err := os.Open(name) //#nosec G304 -- the caller names the log's files
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				continue
			}
			s.close()
			return nil, err
		}
		id, size, err := identify(f)
		if err != nil {
			_ = f.Close()
			s.close()
			return nil, err
		}
		if s.indexID(id) >= 0 {
			_ = f.Close()
			continue
		}
		sig, err := fileSig(f, size)
		if err != nil {
			_ = f.Close()
			s.close()
			return nil, err
		}
		s = append(s, file{f: f, id: id, sig: sig, size: size})
	}
	return s, nil
}

func (s snapshot) close() {
	for _, f := range s {
		_ = f.f.Close()
	}
}

func (s snapshot) indexID(id uint64) int {
	for i, f := range s {
		if f.id == id {
			return i
		}
	}
	return -1
}

// index returns the index of the file matching c, or -1.
func (s snapshot) index(c Cursor) int {
	for i, f := range s {
		if f.id != c.File {
			continue
		}
		if c.sig != 0 && f.sig != c.sig {
			continue
		}
		return i
	}
	return -1
}

// dataBefore reports whether the log has any data before c.
func (s snapshot) dataBefore(c Cursor) bool {
	idx := s.index(c)
	if idx < 0 {
		return false
	}
	if min(c.Offset, s[idx].size) > 0 {
		return true
	}
	for _, f := range s[idx+1:] {
		if f.size > 0 {
			return true
		}
	}
	return false
}

// dataAfter reports whether the log has any data after c.
func (s snapshot) dataAfter(c Cursor) bool {
	idx := s.index(c)
	if idx < 0 {
		idx = len(s)
	} else if s[idx].size > c.Offset {
		return true
	}
	for _, f := range s[:idx] {
		if f.size > 0 {
			return true
		}
	}
	return false
}
