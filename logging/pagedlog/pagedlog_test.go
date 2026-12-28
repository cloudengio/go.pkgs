// Copyright 2026 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

package pagedlog_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"cloudeng.io/logging/pagedlog"
)

type rec struct {
	N   int    `json:"n"`
	Pad string `json:"pad,omitempty"`
}

// records returns n records whose padding varies in length so that lines
// straddle chunk boundaries, with some lines longer than a chunk.
func records(n int) []rec {
	out := make([]rec, n)
	for i := range out {
		out[i] = rec{N: i, Pad: strings.Repeat("x", (i*37)%150)}
	}
	return out
}

// testLog writes records as JSON lines to a file, rotating it to name.1,
// ..., name.backups once it reaches maxBytes, as a program writing a log
// might. A maxBytes of zero disables rotation.
type testLog struct {
	name     string
	maxBytes int64
	backups  int
	mu       sync.Mutex
}

func newTestLog(t *testing.T, maxBytes int64, backups int) *testLog {
	return &testLog{
		name:     filepath.Join(t.TempDir(), "log.jsonl"),
		maxBytes: maxBytes,
		backups:  backups,
	}
}

func (l *testLog) files() []string {
	files := []string{l.name}
	for i := 1; i <= l.backups; i++ {
		files = append(files, fmt.Sprintf("%s.%d", l.name, i))
	}
	return files
}

func (l *testLog) reader(opts ...pagedlog.Option) *pagedlog.Reader[rec] {
	return pagedlog.NewReader[rec](pagedlog.JSONDecoder[rec](), l.files(), opts...)
}

func (l *testLog) append(rs ...rec) error {
	var buf bytes.Buffer
	for _, r := range rs {
		data, err := json.Marshal(r)
		if err != nil {
			return err
		}
		buf.Write(data)
		buf.WriteByte('\n')
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if err := l.rotate(); err != nil {
		return err
	}
	f, err := os.OpenFile(l.name, os.O_WRONLY|os.O_APPEND|os.O_CREATE, 0o600)
	if err != nil {
		return err
	}
	_, err = f.Write(buf.Bytes())
	return errors.Join(err, f.Close())
}

func (l *testLog) add(t *testing.T, rs ...rec) {
	t.Helper()
	if err := l.append(rs...); err != nil {
		t.Fatal(err)
	}
}

func (l *testLog) rotate() error {
	if l.maxBytes <= 0 {
		return nil
	}
	if fi, err := os.Stat(l.name); err != nil || fi.Size() < l.maxBytes {
		return nil
	}
	files := l.files()
	if err := os.Remove(files[len(files)-1]); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	for i := len(files) - 1; i > 0; i-- {
		if err := os.Rename(files[i-1], files[i]); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	return nil
}

func writeLines(t *testing.T, name string, lines ...string) {
	t.Helper()
	if err := os.WriteFile(name, []byte(strings.Join(lines, "")), 0o600); err != nil {
		t.Fatal(err)
	}
}

func values[T any](entries []pagedlog.Entry[T]) []T {
	out := make([]T, len(entries))
	for i, e := range entries {
		out[i] = e.Value
	}
	return out
}

func ns(rs []rec) []int {
	out := make([]int, len(rs))
	for i, r := range rs {
		out[i] = r.N
	}
	return out
}

func seq(from, to int) []int { // inclusive, either direction
	var out []int
	if from <= to {
		for i := from; i <= to; i++ {
			out = append(out, i)
		}
		return out
	}
	for i := from; i >= to; i-- {
		out = append(out, i)
	}
	return out
}

// readAllBackward pages backwards through r, checking page invariants.
func readAllBackward(t *testing.T, r *pagedlog.Reader[rec], limit int) []int {
	t.Helper()
	ctx := t.Context()
	page, err := r.Latest(ctx, limit)
	if err != nil {
		t.Fatal(err)
	}
	var got []int
	for {
		if len(page.Entries) > limit {
			t.Fatalf("page has %d entries, limit %d", len(page.Entries), limit)
		}
		got = append(got, ns(values(page.Entries))...)
		if !page.HasMore {
			if !page.Next.IsZero() {
				t.Fatalf("Next set without HasMore: %+v", page.Next)
			}
			return got
		}
		if page, err = r.Before(ctx, page.Next, limit); err != nil {
			t.Fatal(err)
		}
	}
}

// readAllForward pages forwards through r from c.
func readAllForward(t *testing.T, r *pagedlog.Reader[rec], c pagedlog.Cursor, limit int) ([]int, pagedlog.Cursor) {
	t.Helper()
	var got []int
	for {
		page, err := r.After(t.Context(), c, limit)
		if err != nil {
			t.Fatal(err)
		}
		got = append(got, ns(values(page.Entries))...)
		c = page.Next
		if !page.HasMore {
			return got, c
		}
	}
}

func TestPagingSingleFile(t *testing.T) {
	l := newTestLog(t, 0, 0)
	l.add(t, records(100)...)
	name := l.name
	for _, chunk := range []int{64, 100, 4096} {
		r := pagedlog.NewReader[rec](pagedlog.JSONDecoder[rec](), []string{name}, pagedlog.WithChunkSize(chunk))
		for _, limit := range []int{1, 7, 100, 1000} {
			if got, want := readAllBackward(t, r, limit), seq(99, 0); !slices.Equal(got, want) {
				t.Errorf("chunk %d, limit %d: backward got %v", chunk, limit, got)
			}
			got, next := readAllForward(t, r, pagedlog.Cursor{}, limit)
			if want := seq(0, 99); !slices.Equal(got, want) {
				t.Errorf("chunk %d, limit %d: forward got %v", chunk, limit, got)
			}
			if fi, _ := os.Stat(name); next.Offset != fi.Size() {
				t.Errorf("forward Next %v, want end of file %v", next.Offset, fi.Size())
			}
		}
	}
}

func TestEntryCursors(t *testing.T) {
	l := newTestLog(t, 0, 0)
	rs := records(20)
	l.add(t, rs...)
	r := l.reader(pagedlog.WithChunkSize(64))
	latest, err := r.Latest(t.Context(), 20)
	if err != nil {
		t.Fatal(err)
	}
	after, err := r.After(t.Context(), pagedlog.Cursor{}, 20)
	if err != nil {
		t.Fatal(err)
	}
	var offset int64
	for i, v := range rs {
		data, _ := json.Marshal(v)
		start, end := offset, offset+int64(len(data))+1
		offset = end
		b, f := latest.Entries[len(rs)-1-i], after.Entries[i]
		if b != f {
			t.Errorf("entry %d: backward %+v, forward %+v", i, b, f)
		}
		if f.Start.Offset != start || f.End.Offset != end || f.Start.File != after.Next.File || f.End.File != f.Start.File {
			t.Errorf("entry %d: %+v, want offsets %v..%v", i, f, start, end)
		}
	}
	// Before an entry's start returns the entries before it, and After its
	// end those after it.
	page, err := r.Before(t.Context(), after.Entries[10].Start, 3)
	if err != nil {
		t.Fatal(err)
	}
	if got := ns(values(page.Entries)); !slices.Equal(got, []int{9, 8, 7}) {
		t.Errorf("Before: got %v", got)
	}
	page, err = r.After(t.Context(), after.Entries[10].End, 3)
	if err != nil {
		t.Fatal(err)
	}
	if got := ns(values(page.Entries)); !slices.Equal(got, []int{11, 12, 13}) {
		t.Errorf("After: got %v", got)
	}
}

// rotatedLog returns a log with 60 records, rotated so that its oldest
// entries have been deleted, a Reader for it, and the entry for the first
// record.
func rotatedLog(t *testing.T) (*testLog, *pagedlog.Reader[rec], pagedlog.Entry[rec]) {
	t.Helper()
	l := newTestLog(t, 1024, 2)
	r := l.reader(pagedlog.WithChunkSize(64))
	var first pagedlog.Entry[rec]
	for i, v := range records(60) {
		l.add(t, v)
		if i == 0 {
			page, err := r.Latest(t.Context(), 1)
			if err != nil || len(page.Entries) != 1 {
				t.Fatalf("Latest: %+v, %v", page, err)
			}
			first = page.Entries[0]
		}
	}
	return l, r, first
}

func TestRotation(t *testing.T) {
	_, r, _ := rotatedLog(t)
	files := r.Files()
	if want := []string{files[0], files[0] + ".1", files[0] + ".2"}; !slices.Equal(files, want) {
		t.Fatalf("Files: %v", files)
	}
	for _, f := range files {
		if _, err := os.Stat(f); err != nil {
			t.Fatalf("expected %v to exist: %v", f, err)
		}
	}
	backward := readAllBackward(t, r, 5)
	forward, _ := readAllForward(t, r, pagedlog.Cursor{}, 5)
	oldest := forward[0]
	if oldest == 0 {
		t.Fatalf("expected rotation to have deleted the oldest entries")
	}
	if !slices.Equal(backward, seq(59, oldest)) || !slices.Equal(forward, seq(oldest, 59)) {
		t.Fatalf("backward %v, forward %v", backward, forward)
	}
}

func TestCursorSurvivesRotation(t *testing.T) {
	l, r, _ := rotatedLog(t)
	head, err := r.Head(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range records(20) {
		l.add(t, rec{N: 100 + v.N, Pad: v.Pad})
	}
	page, err := r.Before(t.Context(), head, 2)
	if err != nil {
		t.Fatal(err)
	}
	if got := ns(values(page.Entries)); !slices.Equal(got, []int{59, 58}) {
		t.Errorf("Before head after rotation: got %v", got)
	}
	if got, _ := readAllForward(t, r, head, 3); !slices.Equal(got, seq(100, 119)) {
		t.Errorf("After head after rotation: got %v", got)
	}
}

func TestCursorInDeletedFile(t *testing.T) {
	_, r, first := rotatedLog(t)
	page, err := r.Before(t.Context(), first.End, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Entries) != 0 || page.HasMore {
		t.Errorf("Before deleted cursor: %+v", page)
	}
	page, err = r.After(t.Context(), first.End, 1)
	if err != nil {
		t.Fatal(err)
	}
	if !page.Reset || len(page.Entries) != 1 || page.Entries[0].Value.N <= 0 {
		t.Errorf("After deleted cursor: %+v", page)
	}
}

func TestPartialLastLine(t *testing.T) {
	dir := t.TempDir()
	name := filepath.Join(dir, "log.jsonl")
	backup := name + ".1"
	writeLines(t, backup, `{"n":0}`+"\n", `{"n":1}`) // older file: unterminated last line is complete
	writeLines(t, name, `{"n":2}`+"\n", `{"n":3}`+"\n", `{"n":4`)
	r := pagedlog.NewReader[rec](pagedlog.JSONDecoder[rec](), []string{name, backup}, pagedlog.WithChunkSize(64))

	if got := readAllBackward(t, r, 2); !slices.Equal(got, []int{3, 2, 1, 0}) {
		t.Errorf("backward: got %v", got)
	}
	got, next := readAllForward(t, r, pagedlog.Cursor{}, 2)
	if !slices.Equal(got, []int{0, 1, 2, 3}) {
		t.Errorf("forward: got %v", got)
	}
	head, err := r.Head(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if head != next {
		t.Errorf("Head %+v, forward Next %+v", head, next)
	}

	// Once the line is complete it is returned.
	f, err := os.OpenFile(name, os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteString("}\n"); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	if got, _ := readAllForward(t, r, next, 10); !slices.Equal(got, []int{4}) {
		t.Errorf("after completing line: got %v", got)
	}

	// A newest file with no complete line.
	writeLines(t, name, `{"n":5`)
	if got := readAllBackward(t, r, 10); !slices.Equal(got, []int{1, 0}) {
		t.Errorf("backward with only a partial newest line: got %v", got)
	}
	if head, err := r.Head(t.Context()); err != nil || head.Offset != 0 {
		t.Errorf("Head: %+v, %v", head, err)
	}
}

func TestSkippedLines(t *testing.T) {
	name := filepath.Join(t.TempDir(), "log.jsonl")
	long := `{"n":99,"pad":"` + strings.Repeat("y", 500) + `"}`
	writeLines(t, name,
		`{"n":0}`+"\n",
		"\n",
		"   \n",
		"not json\n",
		long+"\n",
		`{"n":1}`+"\n",
		`{"n":2,"skip":true}`+"\n",
		`{"n":3}`+"\n",
	)
	decode := func(line []byte) (rec, error) {
		if strings.Contains(string(line), "skip") {
			return rec{}, pagedlog.ErrSkip
		}
		return pagedlog.JSONDecoder[rec]()(line)
	}
	for _, chunk := range []int{64, 4096} {
		r := pagedlog.NewReader(decode, []string{name}, pagedlog.WithChunkSize(chunk), pagedlog.WithMaxLineSize(200))
		page, err := r.Latest(t.Context(), 10)
		if err != nil {
			t.Fatal(err)
		}
		if got := ns(values(page.Entries)); !slices.Equal(got, []int{3, 1, 0}) || page.Skipped != 2 {
			t.Errorf("chunk %d: backward got %v, skipped %d", chunk, got, page.Skipped)
		}
		page, err = r.After(t.Context(), pagedlog.Cursor{}, 10)
		if err != nil {
			t.Fatal(err)
		}
		if got := ns(values(page.Entries)); !slices.Equal(got, []int{0, 1, 3}) || page.Skipped != 2 {
			t.Errorf("chunk %d: forward got %v, skipped %d", chunk, got, page.Skipped)
		}
	}
	// The long line is decoded once the limit allows it.
	r := pagedlog.NewReader(decode, []string{name}, pagedlog.WithChunkSize(64))
	page, err := r.Latest(t.Context(), 10)
	if err != nil {
		t.Fatal(err)
	}
	if got := ns(values(page.Entries)); !slices.Equal(got, []int{3, 1, 99, 0}) || page.Skipped != 1 {
		t.Errorf("got %v, skipped %d", got, page.Skipped)
	}
}

func TestTruncation(t *testing.T) {
	name := filepath.Join(t.TempDir(), "log.jsonl")
	writeLines(t, name, `{"n":0}`+"\n", `{"n":1}`+"\n", `{"n":2}`+"\n")
	r := pagedlog.NewReader[rec](pagedlog.JSONDecoder[rec](), []string{name})
	_, next := readAllForward(t, r, pagedlog.Cursor{}, 10)

	// Truncate in place, keeping the file's identity.
	if err := os.Truncate(name, 0); err != nil {
		t.Fatal(err)
	}
	f, err := os.OpenFile(name, os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteString(`{"n":7}` + "\n"); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	page, err := r.After(t.Context(), next, 10)
	if err != nil {
		t.Fatal(err)
	}
	if got := ns(values(page.Entries)); !page.Reset || !slices.Equal(got, []int{7}) {
		t.Errorf("got %v, reset %v", got, page.Reset)
	}
}

func appendLines(t *testing.T, name string, lines ...string) {
	t.Helper()
	f, err := os.OpenFile(name, os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteString(strings.Join(lines, "")); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
}

// TestCopyTruncate simulates copytruncate rotation, which copies the log to
// a new backup file and truncates the log in place, which is then appended
// to beyond the position previously read to.
func TestCopyTruncate(t *testing.T) {
	dir := t.TempDir()
	name := filepath.Join(dir, "app.log")
	backup := name + ".1"
	writeLines(t, name, `{"n":0}`+"\n", `{"n":1}`+"\n")
	r := pagedlog.NewReader(pagedlog.JSONDecoder[rec](), []string{name, backup})
	_, next := readAllForward(t, r, pagedlog.Cursor{}, 10)

	writeLines(t, backup, `{"n":0}`+"\n", `{"n":1}`+"\n") // the copy
	if err := os.Truncate(name, 0); err != nil {
		t.Fatal(err)
	}
	appendLines(t, name, `{"n":2}`+"\n", `{"n":3}`+"\n", `{"n":4}`+"\n")

	page, err := r.After(t.Context(), next, 10)
	if err != nil {
		t.Fatal(err)
	}
	if got := ns(values(page.Entries)); !page.Reset || !slices.Equal(got, []int{2, 3, 4}) {
		t.Errorf("After: got %v, reset %v", got, page.Reset)
	}
	if page, err := r.Before(t.Context(), next, 10); err != nil || len(page.Entries) != 0 || page.HasMore {
		t.Errorf("Before: %+v, %v", page, err)
	}
	// The backup's entries are still read when paging backwards from the end.
	if got := readAllBackward(t, r, 2); !slices.Equal(got, []int{4, 3, 2, 1, 0}) {
		t.Errorf("backward: got %v", got)
	}
}

func TestEmptyAndMissing(t *testing.T) {
	dir := t.TempDir()
	missing := filepath.Join(dir, "missing.jsonl")
	empty := filepath.Join(dir, "empty.jsonl")
	writeLines(t, empty)
	for _, files := range [][]string{nil, {missing}, {empty}, {missing, empty}} {
		r := pagedlog.NewReader[rec](pagedlog.JSONDecoder[rec](), files)
		page, err := r.Latest(t.Context(), 10)
		if err != nil || len(page.Entries) != 0 || page.HasMore {
			t.Errorf("%v: Latest: %+v, %v", files, page, err)
		}
		page, err = r.After(t.Context(), pagedlog.Cursor{}, 10)
		if err != nil || len(page.Entries) != 0 || page.HasMore {
			t.Errorf("%v: After: %+v, %v", files, page, err)
		}
		if _, err := r.Head(t.Context()); err != nil {
			t.Errorf("%v: Head: %v", files, err)
		}
	}
	r := pagedlog.NewReader[rec](pagedlog.JSONDecoder[rec](), []string{empty})
	if page, _ := r.Latest(t.Context(), 0); len(page.Entries) != 0 {
		t.Errorf("limit 0 returned entries")
	}
	c := pagedlog.Cursor{File: 1, Offset: 2}
	if page, _ := r.After(t.Context(), c, 0); page.Next != c {
		t.Errorf("After with limit 0 should return the cursor")
	}
}

func TestContextCancelled(t *testing.T) {
	l := newTestLog(t, 0, 0)
	l.add(t, records(10)...)
	r := l.reader()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := r.Latest(ctx, 10); !errors.Is(err, context.Canceled) {
		t.Errorf("Latest: %v", err)
	}
	if _, err := r.After(ctx, pagedlog.Cursor{}, 10); !errors.Is(err, context.Canceled) {
		t.Errorf("After: %v", err)
	}
	if _, err := r.Head(ctx); !errors.Is(err, context.Canceled) {
		t.Errorf("Head: %v", err)
	}
}

// TestConcurrentAppendAndRead reads a log while it is being appended to and
// rotated.
func TestConcurrentAppendAndRead(t *testing.T) {
	l := newTestLog(t, 2048, 3)
	r := l.reader(pagedlog.WithChunkSize(64))
	const writers, perWriter = 4, 50
	var wg sync.WaitGroup
	for w := range writers {
		wg.Go(func() {
			for i := range perWriter {
				if err := l.append(rec{N: w*perWriter + i}); err != nil {
					t.Error(err)
					return
				}
			}
		})
	}
	for range 2 {
		wg.Go(func() {
			for range 50 {
				page, err := r.Latest(t.Context(), 10)
				if err != nil {
					t.Error(err)
					return
				}
				if page.HasMore {
					if _, err := r.Before(t.Context(), page.Next, 10); err != nil {
						t.Error(err)
						return
					}
				}
			}
		})
	}
	wg.Wait()
	got := readAllBackward(t, r, 17)
	if len(got) == 0 {
		t.Fatal("no entries")
	}
	seen := map[int]bool{}
	for _, n := range got {
		if seen[n] {
			t.Fatalf("duplicate entry %d", n)
		}
		seen[n] = true
	}
}

func ExampleReader() {
	dir, _ := os.MkdirTemp("", "pagedlog")
	defer os.RemoveAll(dir)
	name := filepath.Join(dir, "log.jsonl")
	_ = os.WriteFile(name, []byte("{\"n\":0}\n{\"n\":1}\n{\"n\":2}\n{\"n\":3}\n{\"n\":4}\n"), 0o600)
	r := pagedlog.NewReader[rec](pagedlog.JSONDecoder[rec](), []string{name})
	ctx := context.Background()
	page, _ := r.Latest(ctx, 2)
	for page.HasMore {
		fmt.Println(ns(values(page.Entries)))
		page, _ = r.Before(ctx, page.Next, 2)
	}
	fmt.Println(ns(values(page.Entries)))
	// Output:
	// [4 3]
	// [2 1]
	// [0]
}

func TestTextLog(t *testing.T) {
	name := filepath.Join(t.TempDir(), "app.log")
	writeLines(t, name, "first\r\n", "\n", "  indented\n", "last\n")
	for _, chunk := range []int{64, 4096} {
		r := pagedlog.NewReader(pagedlog.StringDecoder, []string{name}, pagedlog.WithChunkSize(chunk))
		page, err := r.After(t.Context(), pagedlog.Cursor{}, 10)
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, e := range page.Entries {
			got = append(got, e.Value)
		}
		// Carriage returns are removed, empty lines are skipped, and other
		// white space is left to the decoder.
		if want := []string{"first", "  indented", "last"}; !slices.Equal(got, want) || page.Skipped != 0 {
			t.Errorf("chunk %d: got %q, skipped %d", chunk, got, page.Skipped)
		}
	}
}

func TestNilDecoderPanics(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Error("expected a panic")
		}
	}()
	pagedlog.NewReader[string](nil, nil)
}
