// Copyright 2026 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

package pagedlog

import (
	"bytes"
	"errors"
	"slices"
)

// lineAcc accumulates the parts of a line that spans chunks. Parts are copied
// as they are added and joined once, when the line is complete, so that the
// cost of reading a line is linear in its length. A line that grows beyond
// max is discarded as it is read.
type lineAcc struct {
	parts [][]byte
	n     int
	max   int
	over  bool
}

func (a *lineAcc) add(p []byte) {
	if a.over || len(p) == 0 {
		return
	}
	if a.n+len(p) > a.max {
		a.reset()
		a.over = true
		return
	}
	a.parts = append(a.parts, bytes.Clone(p))
	a.n += len(p)
}

func (a *lineAcc) reset() {
	clear(a.parts)
	a.parts = a.parts[:0]
	a.n = 0
	a.over = false
}

// join returns the line made up of the accumulated parts and p, and false if
// it is longer than max. When reading backwards, p precedes the parts, which
// were added right to left; when reading forwards, it follows them.
func (a *lineAcc) join(p []byte, backward bool, scratch *[]byte) ([]byte, bool) {
	if a.over || a.n+len(p) > a.max {
		return nil, false
	}
	if a.n == 0 {
		return p, true
	}
	s := (*scratch)[:0]
	if backward {
		s = append(s, p...)
		for _, part := range slices.Backward(a.parts) {
			s = append(s, part...)
		}
	} else {
		for _, part := range a.parts {
			s = append(s, part...)
		}
		s = append(s, p...)
	}
	*scratch = s
	return s, true
}

// pager collects a page of entries.
type pager[T any] struct {
	decode  Decoder[T]
	page    Page[T]
	limit   int
	file    uint64
	acc     lineAcc
	buf     []byte
	scratch []byte
}

func newPager[T any](decode Decoder[T], o options, limit int) *pager[T] {
	return &pager[T]{
		decode: decode,
		page:   Page[T]{Entries: make([]Entry[T], 0, min(limit, 64))},
		limit:  limit,
		acc:    lineAcc{max: o.maxLineSize},
		buf:    make([]byte, o.chunkSize),
	}
}

func (p *pager[T]) full() bool {
	return len(p.page.Entries) >= p.limit
}

// emit completes the line made up of the accumulated parts and part, which
// lies between start and end, and adds its entry to the page.
func (p *pager[T]) emit(part []byte, backward bool, start, end int64) {
	line, ok := p.acc.join(part, backward, &p.scratch)
	p.acc.reset()
	if !ok {
		p.page.Skipped++
		return
	}
	line = bytes.TrimSuffix(line, []byte{'\r'})
	if len(line) == 0 {
		return
	}
	v, err := p.decode(line)
	if err != nil {
		if !errors.Is(err, ErrSkip) {
			p.page.Skipped++
		}
		return
	}
	p.page.Entries = append(p.page.Entries, Entry[T]{
		Value: v,
		Start: Cursor{File: p.file, Offset: start},
		End:   Cursor{File: p.file, Offset: end},
	})
}
