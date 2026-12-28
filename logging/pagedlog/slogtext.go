// Copyright 2026 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

package pagedlog

import (
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"time"
)

// SlogTextDecoder is a Decoder for lines written by slog.TextHandler, such as
//
//	time=2026-01-02T03:04:05.000Z level=INFO msg="hello world" id=7 g.k=v
//
// The time, level and msg keys set the corresponding fields of the returned
// record, which are left as their zero values if absent. All other keys,
// including those of groups, whose names are joined with dots, are returned as
// string attributes in the order they appear, since the text format does not
// record their types. A line that is not in this format is an error.
func SlogTextDecoder(line []byte) (slog.Record, error) {
	var (
		rec   slog.Record
		attrs []slog.Attr
		s     = string(line)
	)
	for {
		s = strings.TrimLeft(s, " ")
		if s == "" {
			break
		}
		key, rest, err := slogToken(s, true)
		if err != nil {
			return rec, err
		}
		val, rest, err := slogToken(rest, false)
		if err != nil {
			return rec, fmt.Errorf("key %q: %w", key, err)
		}
		s = rest
		switch key {
		case slog.TimeKey:
			t, err := time.Parse(time.RFC3339Nano, val)
			if err != nil {
				return rec, fmt.Errorf("invalid time %q: %w", val, err)
			}
			rec.Time = t
		case slog.LevelKey:
			if err := rec.Level.UnmarshalText([]byte(val)); err != nil {
				return rec, err
			}
		case slog.MessageKey:
			rec.Message = val
		default:
			attrs = append(attrs, slog.String(key, val))
		}
	}
	rec.AddAttrs(attrs...)
	return rec, nil
}

var errNoSlogKey = errors.New("expected key=value")

// slogToken returns the key or value at the start of s, which is quoted if it
// starts with a double quote, and the remainder of s after it, and, for a key,
// after its equals sign.
func slogToken(s string, key bool) (string, string, error) {
	var tok string
	switch {
	case strings.HasPrefix(s, `"`):
		end := quotedEnd(s)
		if end < 0 {
			return "", "", errors.New("unterminated quoted string")
		}
		var err error
		if tok, err = strconv.Unquote(s[:end]); err != nil {
			return "", "", err
		}
		s = s[end:]
	case key:
		i := strings.IndexAny(s, "= ")
		if i < 0 || s[i] != '=' {
			return "", "", errNoSlogKey
		}
		tok, s = s[:i], s[i:]
	default:
		i := strings.IndexByte(s, ' ')
		if i < 0 {
			i = len(s)
		}
		if i == 0 {
			return "", "", errors.New("missing value")
		}
		tok, s = s[:i], s[i:]
	}
	if key {
		if !strings.HasPrefix(s, "=") || tok == "" {
			return "", "", errNoSlogKey
		}
		s = s[1:]
	}
	return tok, s, nil
}

// quotedEnd returns the index just past the closing quote of the quoted string
// at the start of s, or -1.
func quotedEnd(s string) int {
	for i := 1; i < len(s); i++ {
		switch s[i] {
		case '\\':
			i++
		case '"':
			return i + 1
		}
	}
	return -1
}
