// Copyright 2026 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

package pagedlog

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"cloudeng.io/sys/fileid"
)

func TestMatches(t *testing.T) {
	id := fileid.ID{Device: 1, Inode: 2, Birth: 3}
	for _, tc := range []struct {
		id   fileid.ID
		c    Cursor
		want bool
	}{
		{id, Cursor{File: 2, dev: 1, btime: 3}, true},
		{id, Cursor{File: 2}, true},         // created by a caller
		{id, Cursor{File: 2, dev: 1}, true}, // no birth time when returned
		{id, Cursor{File: 4, dev: 1, btime: 3}, false},
		{id, Cursor{File: 2, dev: 5, btime: 3}, false}, // another device
		{id, Cursor{File: 2, dev: 1, btime: 4}, false}, // reused inode
		{fileid.ID{Device: 1, Inode: 2}, Cursor{File: 2, dev: 1, btime: 4}, true},
	} {
		if got := matches(tc.id, tc.c); got != tc.want {
			t.Errorf("matches(%+v, %+v) = %v, want %v", tc.id, tc.c, got, tc.want)
		}
	}
}

// TestReusedInode simulates a file whose inode has been reused by giving a
// cursor into it a different birth time.
func TestReusedInode(t *testing.T) {
	dir := t.TempDir()
	name, backup := filepath.Join(dir, "log"), filepath.Join(dir, "log.1")
	if err := os.WriteFile(backup, []byte(`"a"`+"\n"+`"b"`+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(name, []byte(`"c"`+"\n"+`"d"`+"\n"+`"e"`+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	r := NewReader(StringDecoder, []string{name, backup})
	page, err := r.Latest(t.Context(), 2)
	if err != nil {
		t.Fatal(err)
	}
	c := page.Entries[1].Start // "d"
	if c.btime == 0 {
		t.Skip("no birth times on this file system")
	}
	c.btime++

	if page, err := r.Before(t.Context(), c, 10); err != nil || len(page.Entries) != 0 {
		t.Errorf("Before: %+v, %v", page, err)
	}
	page, err = r.After(t.Context(), c, 10)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, e := range page.Entries {
		got = append(got, e.Value)
	}
	if want := []string{`"a"`, `"b"`, `"c"`, `"d"`, `"e"`}; !page.Reset || !slices.Equal(got, want) {
		t.Errorf("After: got %v, reset %v", got, page.Reset)
	}

	// A cursor created from the inode and offset alone still matches.
	page, err = r.After(t.Context(), Cursor{File: c.File, Offset: c.Offset}, 10)
	if err != nil {
		t.Fatal(err)
	}
	if page.Reset || len(page.Entries) != 2 || page.Entries[0].Value != `"d"` {
		t.Errorf("After caller-created cursor: %+v", page)
	}
}
