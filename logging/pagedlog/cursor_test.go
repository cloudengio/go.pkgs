// Copyright 2026 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

package pagedlog_test

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"path/filepath"
	"slices"
	"testing"

	"cloudeng.io/logging/pagedlog"
)

func roundTrip(t *testing.T, c pagedlog.Cursor) pagedlog.Cursor {
	t.Helper()
	text, err := c.MarshalText()
	if err != nil {
		t.Fatal(err)
	}
	var got pagedlog.Cursor
	if err := got.UnmarshalText(text); err != nil {
		t.Fatalf("%q: %v", text, err)
	}
	if got != c {
		t.Fatalf("round trip: got %+v, want %+v", got, c)
	}
	return got
}

func TestCursorText(t *testing.T) {
	l := newTestLog(t, 0, 0)
	l.add(t, records(20)...)
	r := l.reader(pagedlog.WithChunkSize(64))
	page, err := r.Latest(t.Context(), 5)
	if err != nil {
		t.Fatal(err)
	}
	// The decoded cursor works with another Reader for the same files, as
	// it would in another process.
	next := roundTrip(t, page.Next)
	r2 := l.reader()
	page2, err := r2.Before(t.Context(), next, 5)
	if err != nil {
		t.Fatal(err)
	}
	if got := ns(values(page2.Entries)); !slices.Equal(got, []int{14, 13, 12, 11, 10}) {
		t.Errorf("Before decoded cursor: got %v", got)
	}
	for _, e := range page.Entries {
		roundTrip(t, e.Start)
		roundTrip(t, e.End)
	}

	// The zero cursor is the empty string.
	if text, _ := (pagedlog.Cursor{}).MarshalText(); len(text) != 0 {
		t.Errorf("zero cursor: %q", text)
	}
	c := page.Next
	if err := c.UnmarshalText(nil); err != nil || !c.IsZero() {
		t.Errorf("empty text: %+v, %v", c, err)
	}

	// A caller-created cursor round trips too.
	roundTrip(t, pagedlog.Cursor{File: 42, Offset: 7})

	// Cursors encode as JSON strings.
	type token struct {
		Next pagedlog.Cursor `json:"next"`
	}
	data, err := json.Marshal(token{Next: page.Next})
	if err != nil {
		t.Fatal(err)
	}
	var tok token
	if err := json.Unmarshal(data, &tok); err != nil || tok.Next != page.Next {
		t.Errorf("json: %s: %+v, %v", data, tok, err)
	}
}

func TestCursorTextInvalid(t *testing.T) {
	enc := func(b ...byte) string { return base64.RawURLEncoding.EncodeToString(b) }
	valid, _ := pagedlog.Cursor{File: 1, Offset: 2}.MarshalText()
	for _, text := range []string{
		"!!!",                    // not base64url
		enc(2, 1, 2, 0, 0, 0),    // unsupported version
		enc(1, 1),                // truncated
		enc(1, 1, 3, 0, 0, 0),    // negative offset (zigzag 3 = -2)
		string(valid) + enc(9),   // trailing data
		enc(1, 0x80, 0x80, 0x80), // truncated varint
	} {
		c := pagedlog.Cursor{File: 99}
		err := c.UnmarshalText([]byte(text))
		if !errors.Is(err, pagedlog.ErrInvalidCursor) {
			t.Errorf("%q: got %v, want ErrInvalidCursor", text, err)
		}
		if c.File != 99 {
			t.Errorf("%q: cursor modified on error: %+v", text, c)
		}
	}
}

// TestMisalignedCursor checks that a cursor whose offset is not at the start
// of a line, as a forged or stale one may be, never yields a partial line.
func TestMisalignedCursor(t *testing.T) {
	name := filepath.Join(t.TempDir(), "log.jsonl")
	writeLines(t, name, `{"n":0}`+"\n", `{"n":1}`+"\n", `{"n":2}`+"\n", `{"n":3}`+"\n")
	r := pagedlog.NewReader(pagedlog.JSONDecoder[rec](), []string{name}, pagedlog.WithChunkSize(64))
	page, err := r.After(t.Context(), pagedlog.Cursor{}, 10)
	if err != nil {
		t.Fatal(err)
	}
	// A cursor in the middle of the line for 1.
	mid := page.Entries[1].Start
	mid.Offset += 3

	after, err := r.After(t.Context(), mid, 10)
	if err != nil {
		t.Fatal(err)
	}
	if got := ns(values(after.Entries)); !slices.Equal(got, []int{2, 3}) || after.Skipped != 0 || after.Reset {
		t.Errorf("After: got %v, skipped %v, reset %v", got, after.Skipped, after.Reset)
	}
	before, err := r.Before(t.Context(), mid, 10)
	if err != nil {
		t.Fatal(err)
	}
	if got := ns(values(before.Entries)); !slices.Equal(got, []int{0}) || before.Skipped != 0 {
		t.Errorf("Before: got %v, skipped %v", got, before.Skipped)
	}

	// A cursor in the middle of the last line reads nothing after it.
	last := page.Entries[3].Start
	last.Offset += 2
	if after, err := r.After(t.Context(), last, 10); err != nil || len(after.Entries) != 0 || after.Skipped != 0 {
		t.Errorf("After mid last line: %+v, %v", after, err)
	}
}
