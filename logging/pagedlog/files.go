// Copyright 2026 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

package pagedlog

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
)

// file is an open file of a log, with its identity and size when opened.
type file struct {
	f    *os.File
	id   uint64
	size int64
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
		if s.index(id) >= 0 {
			_ = f.Close()
			continue
		}
		s = append(s, file{f: f, id: id, size: size})
	}
	return s, nil
}

func (s snapshot) close() {
	for _, f := range s {
		_ = f.f.Close()
	}
}

// index returns the index of the file with identity id, or -1.
func (s snapshot) index(id uint64) int {
	for i, f := range s {
		if f.id == id {
			return i
		}
	}
	return -1
}

// dataBefore reports whether the log has any data before c.
func (s snapshot) dataBefore(c Cursor) bool {
	idx := s.index(c.File)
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
	idx := s.index(c.File)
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
