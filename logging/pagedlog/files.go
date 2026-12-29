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

	"cloudeng.io/sys/fileid"
)

const sigPrefixLimit = 256

// matches reports whether c may refer to the file with identity id. The
// device and birth time are compared only if known for both: they are zero
// in a Cursor created by a caller rather than returned by a Reader, and the
// birth time is zero where the system or file system does not record one.
func matches(id fileid.ID, c Cursor) bool {
	if id.Inode != c.File {
		return false
	}
	if c.dev != 0 && id.Device != c.dev {
		return false
	}
	return c.btime == 0 || id.Birth == 0 || id.Birth == c.btime
}

// file is an open file of a log, with its identity, start-of-file fingerprint,
// and size when opened.
type file struct {
	f    *os.File
	id   fileid.ID
	sig  uint64
	size int64
}

func (f file) cursor(offset int64) Cursor {
	return Cursor{File: f.id.Inode, Offset: offset, dev: f.id.Device, btime: f.id.Birth, sig: f.sig}
}

// fileSig returns a non-zero FNV-1a fingerprint of the first line of f, or
// of its first sigPrefixLimit bytes if that line is longer, or 0 if the first
// line is incomplete and shorter than sigPrefixLimit. Since logs are only
// appended to, the fingerprint of a file is stable once set, and usually
// changes when a file is truncated and rewritten in place, unless it starts
// with the same line, e.g. a fixed header.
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

// atLineStart reports whether off is at the start of a line of f, or at its
// end.
func (f file) atLineStart(off int64) (bool, error) {
	if off <= 0 || off >= f.size {
		return true, nil
	}
	var b [1]byte
	if err := f.readAt(b[:], off-1); err != nil {
		return false, err
	}
	return b[0] == '\n', nil
}

// nextLineStart returns off if it is at the start of a line of f, and
// otherwise the offset of the start of the next line, or the end of f if
// there is none.
func (f file) nextLineStart(off int64, chunkSize int) (int64, error) {
	ok, err := f.atLineStart(off)
	if err != nil || ok {
		return off, err
	}
	buf := make([]byte, chunkSize)
	for pos := off; pos < f.size; {
		chunk := buf[:min(int64(len(buf)), f.size-pos)]
		if err := f.readAt(chunk, pos); err != nil {
			return 0, err
		}
		if i := bytes.IndexByte(chunk, '\n'); i >= 0 {
			return pos + int64(i) + 1, nil
		}
		pos += int64(len(chunk))
	}
	return f.size, nil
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
		id, size, err := fileid.Get(f)
		if err != nil {
			_ = f.Close()
			s.close()
			return nil, err
		}
		if s.indexID(id) >= 0 { // e.g. renamed by rotation while being opened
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

// indexID returns the index of the file with identity id, or -1.
func (s snapshot) indexID(id fileid.ID) int {
	for i, f := range s {
		if f.id == id {
			return i
		}
	}
	return -1
}

// find returns the index of c's file, or -1 if it is no longer part of the
// log, and whether that file has been rewritten in place since c was
// returned: truncated to before c, or with a different first line.
func (s snapshot) find(c Cursor) (int, bool) {
	for i, f := range s {
		if matches(f.id, c) {
			rewritten := c.Offset > f.size || (c.sig != 0 && f.sig != c.sig)
			return i, rewritten
		}
	}
	return -1, false
}

// dataBefore reports whether the log has any data before c.
func (s snapshot) dataBefore(c Cursor) bool {
	idx, _ := s.find(c)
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
	idx, _ := s.find(c)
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
