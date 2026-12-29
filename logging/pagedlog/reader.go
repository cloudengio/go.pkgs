// Copyright 2026 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

package pagedlog

import (
	"bytes"
	"context"
	"slices"
)

// Reader reads pages of entries from a log. It holds no open files or other
// state between calls and is safe for concurrent use; each call reads the
// log's files as they are when it starts.
type Reader[T any] struct {
	files  []string
	decode Decoder[T]
	opts   options
}

// NewReader returns a Reader for the log made up of files, newest first,
// which decodes lines with decode, which must not be nil. Files that do not
// exist are treated as empty.
func NewReader[T any](decode Decoder[T], files []string, opts ...Option) *Reader[T] {
	if decode == nil {
		panic("pagedlog: nil Decoder")
	}
	return &Reader[T]{
		files:  slices.Clone(files),
		decode: decode,
		opts:   newOptions(opts),
	}
}

// Files returns the log's files, newest first.
func (r *Reader[T]) Files() []string {
	return slices.Clone(r.files)
}

// Latest returns up to limit of the log's newest entries, newest first.
func (r *Reader[T]) Latest(ctx context.Context, limit int) (Page[T], error) {
	if limit <= 0 {
		return Page[T]{}, nil
	}
	s, err := openSnapshot(r.files)
	if err != nil {
		return Page[T]{}, err
	}
	defer s.close()
	return r.backward(ctx, s, 0, -1, false, limit)
}

// Before returns up to limit of the entries before c, newest first. The page
// is empty if c's file is no longer part of the log or has been rewritten in
// place, see Cursor.
func (r *Reader[T]) Before(ctx context.Context, c Cursor, limit int) (Page[T], error) {
	if limit <= 0 {
		return Page[T]{}, nil
	}
	s, err := openSnapshot(r.files)
	if err != nil {
		return Page[T]{}, err
	}
	defer s.close()
	idx, rewritten := s.find(c)
	if idx < 0 || rewritten {
		return Page[T]{}, nil
	}
	aligned, err := s[idx].atLineStart(c.Offset)
	if err != nil {
		return Page[T]{}, err
	}
	return r.backward(ctx, s, idx, c.Offset, !aligned, limit)
}

// After returns up to limit of the entries after c, oldest first, or of the
// log's oldest entries if c is the zero Cursor. If c's file is no longer part
// of the log, reading starts from the oldest entry, and if it has been
// rewritten in place, e.g. truncated by copytruncate rotation, from the start
// of that file; in either case Page.Reset is set. See Cursor.
func (r *Reader[T]) After(ctx context.Context, c Cursor, limit int) (Page[T], error) {
	if limit <= 0 {
		return Page[T]{Next: c}, nil
	}
	s, err := openSnapshot(r.files)
	if err != nil {
		return Page[T]{}, err
	}
	defer s.close()
	if c.IsZero() {
		return r.forward(ctx, s, len(s)-1, 0, limit, false)
	}
	idx, rewritten := s.find(c)
	switch {
	case idx < 0:
		return r.forward(ctx, s, len(s)-1, 0, limit, true)
	case rewritten:
		return r.forward(ctx, s, idx, 0, limit, true)
	}
	start, err := s[idx].nextLineStart(c.Offset, r.opts.chunkSize)
	if err != nil {
		return Page[T]{}, err
	}
	return r.forward(ctx, s, idx, start, limit, false)
}

// Head returns the position after the log's newest complete line, from
// which After returns only entries appended later, or the zero Cursor if the
// log has no files.
func (r *Reader[T]) Head(ctx context.Context) (Cursor, error) {
	s, err := openSnapshot(r.files)
	if err != nil {
		return Cursor{}, err
	}
	defer s.close()
	if len(s) == 0 {
		return Cursor{}, nil
	}
	f := s[0]
	buf := make([]byte, r.opts.chunkSize)
	for pos := f.size; pos > 0; {
		if err := ctx.Err(); err != nil {
			return Cursor{}, err
		}
		cs := max(0, pos-int64(len(buf)))
		chunk := buf[:pos-cs]
		if err := f.readAt(chunk, cs); err != nil {
			return Cursor{}, err
		}
		if i := bytes.LastIndexByte(chunk, '\n'); i >= 0 {
			return f.cursor(cs + int64(i) + 1), nil
		}
		pos = cs
	}
	return f.cursor(0), nil
}

// backward reads up to limit entries, newest first, from the files of s
// starting with s[idx], which is read from end, or from its end if end is
// negative. If midLine is set, end is not at the start of a line and the
// part of the line before it is ignored.
func (r *Reader[T]) backward(ctx context.Context, s snapshot, idx int, end int64, midLine bool, limit int) (Page[T], error) {
	p := newPager(r.decode, r.opts, limit)
	for ; idx < len(s); idx++ {
		f := s[idx]
		if end < 0 || end > f.size {
			end = f.size
		}
		// Only the newest file's last line may be incomplete.
		start, err := p.backwardFile(ctx, f, end, midLine || (idx == 0 && end == f.size))
		midLine = false
		if err != nil {
			return Page[T]{}, err
		}
		if p.full() {
			next := f.cursor(start)
			if start == 0 {
				next = Cursor{}
				if idx+1 < len(s) {
					next = s[idx+1].cursor(s[idx+1].size)
				}
			}
			if s.dataBefore(next) {
				p.page.Next, p.page.HasMore = next, true
			}
			break
		}
		end = -1
	}
	return p.page, nil
}

// backwardFile reads entries, newest first, from the lines of f that end at
// or before end, until the page is full, returning the offset of the start of
// the oldest line read. If partial is set, the bytes after the last newline
// before end are an incomplete line, which is ignored.
func (p *pager[T]) backwardFile(ctx context.Context, f file, end int64, partial bool) (int64, error) {
	p.file = f
	p.acc.reset()
	lineEnd := end
	for pos := end; pos > 0; {
		if err := ctx.Err(); err != nil {
			return 0, err
		}
		cs := max(0, pos-int64(len(p.buf)))
		chunk := p.buf[:pos-cs]
		if err := f.readAt(chunk, cs); err != nil {
			return 0, err
		}
		hi := len(chunk)
		for {
			i := bytes.LastIndexByte(chunk[:hi], '\n')
			if i < 0 {
				p.acc.add(chunk[:hi])
				break
			}
			start := cs + int64(i) + 1
			if partial {
				partial = false
				p.acc.reset()
			} else {
				p.emit(chunk[i+1:hi], true, start, lineEnd)
			}
			lineEnd, hi = start, i
			if p.full() {
				return start, nil
			}
		}
		pos = cs
	}
	if partial {
		p.acc.reset()
	} else {
		p.emit(nil, true, 0, lineEnd)
	}
	return 0, nil
}

// forward reads up to limit entries, oldest first, from the files of s
// starting with s[idx], which is read from start, and continuing with the
// newer files.
func (r *Reader[T]) forward(ctx context.Context, s snapshot, idx int, start int64, limit int, reset bool) (Page[T], error) {
	p := newPager(r.decode, r.opts, limit)
	p.page.Reset = reset
	for ; idx >= 0; idx-- {
		f := s[idx]
		consumed, err := p.forwardFile(ctx, f, start, idx == 0)
		if err != nil {
			return Page[T]{}, err
		}
		p.page.Next = f.cursor(consumed)
		if p.full() || consumed < f.size {
			break
		}
		start = 0
	}
	p.page.HasMore = p.full() && s.dataAfter(p.page.Next)
	return p.page, nil
}

// forwardFile reads entries, oldest first, from the lines of f that start at
// or after start, until the page is full, returning the offset of the end of
// the newest line read. If newest is set, f is the log's newest file, whose
// last line is ignored unless it is complete.
func (p *pager[T]) forwardFile(ctx context.Context, f file, start int64, newest bool) (int64, error) {
	p.file = f
	p.acc.reset()
	lineStart := start
	for pos := start; pos < f.size; {
		if err := ctx.Err(); err != nil {
			return 0, err
		}
		chunk := p.buf[:min(int64(len(p.buf)), f.size-pos)]
		if err := f.readAt(chunk, pos); err != nil {
			return 0, err
		}
		lo := 0
		for {
			j := bytes.IndexByte(chunk[lo:], '\n')
			if j < 0 {
				p.acc.add(chunk[lo:])
				break
			}
			j += lo
			end := pos + int64(j) + 1
			p.emit(chunk[lo:j], false, lineStart, end)
			lineStart, lo = end, j+1
			if p.full() {
				return end, nil
			}
		}
		pos += int64(len(chunk))
	}
	if !newest && lineStart < f.size {
		p.emit(nil, false, lineStart, f.size)
		return f.size, nil
	}
	return lineStart, nil
}
