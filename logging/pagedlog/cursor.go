// Copyright 2026 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

package pagedlog

import (
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
)

// cursorVersion identifies the encoding used by Cursor.MarshalText.
const cursorVersion = 1

// ErrInvalidCursor is returned by Cursor.UnmarshalText for text that was not
// produced by Cursor.MarshalText.
var ErrInvalidCursor = errors.New("pagedlog: invalid cursor")

// MarshalText encodes c as a compact, URL-safe string, which is empty for the
// zero Cursor. It includes all of c, including the file identity and
// fingerprint that are not otherwise accessible, so that UnmarshalText
// recreates c exactly. The encoding reveals the device, inode, birth time and
// a hash of the first line of c's file, but nothing else about the file.
func (c Cursor) MarshalText() ([]byte, error) {
	if c.IsZero() {
		return []byte{}, nil
	}
	buf := make([]byte, 0, 1+5*binary.MaxVarintLen64)
	buf = append(buf, cursorVersion)
	buf = binary.AppendUvarint(buf, c.File)
	buf = binary.AppendVarint(buf, c.Offset)
	buf = binary.AppendUvarint(buf, c.dev)
	buf = binary.AppendVarint(buf, c.btime)
	buf = binary.AppendUvarint(buf, c.sig)
	out := make([]byte, base64.RawURLEncoding.EncodedLen(len(buf)))
	base64.RawURLEncoding.Encode(out, buf)
	return out, nil
}

// UnmarshalText decodes text produced by MarshalText. It returns an error
// wrapping ErrInvalidCursor, and leaves c unchanged, if text is malformed or
// has a negative offset. A well formed cursor may still be stale or forged:
// see Cursor for how a Reader treats a cursor that no longer refers to a
// line of its log.
func (c *Cursor) UnmarshalText(text []byte) error {
	if len(text) == 0 {
		*c = Cursor{}
		return nil
	}
	buf := make([]byte, base64.RawURLEncoding.DecodedLen(len(text)))
	n, err := base64.RawURLEncoding.Decode(buf, text)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrInvalidCursor, err)
	}
	buf = buf[:n]
	if len(buf) == 0 || buf[0] != cursorVersion {
		return fmt.Errorf("%w: unsupported version", ErrInvalidCursor)
	}
	d := cursorDecoder{buf: buf[1:]}
	nc := Cursor{
		File:   d.uvarint(),
		Offset: d.varint(),
		dev:    d.uvarint(),
		btime:  d.varint(),
		sig:    d.uvarint(),
	}
	switch {
	case d.err != nil:
		return d.err
	case len(d.buf) != 0:
		return fmt.Errorf("%w: trailing data", ErrInvalidCursor)
	case nc.Offset < 0:
		return fmt.Errorf("%w: negative offset", ErrInvalidCursor)
	}
	*c = nc
	return nil
}

type cursorDecoder struct {
	buf []byte
	err error
}

func (d *cursorDecoder) uvarint() uint64 {
	if d.err != nil {
		return 0
	}
	v, n := binary.Uvarint(d.buf)
	if n <= 0 {
		d.err = fmt.Errorf("%w: truncated", ErrInvalidCursor)
		return 0
	}
	d.buf = d.buf[n:]
	return v
}

func (d *cursorDecoder) varint() int64 {
	if d.err != nil {
		return 0
	}
	v, n := binary.Varint(d.buf)
	if n <= 0 {
		d.err = fmt.Errorf("%w: truncated", ErrInvalidCursor)
		return 0
	}
	d.buf = d.buf[n:]
	return v
}
