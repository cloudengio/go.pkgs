// Copyright 2026 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

package pagedlog_test

import (
	"bytes"
	"log/slog"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"cloudeng.io/logging/pagedlog"
)

func attrsOf(r slog.Record) []string {
	var out []string
	r.Attrs(func(a slog.Attr) bool {
		out = append(out, a.Key+"="+a.Value.String())
		return true
	})
	return out
}

func TestSlogTextDecoder(t *testing.T) {
	var buf bytes.Buffer
	l := slog.New(slog.NewTextHandler(&buf, nil))
	l.Warn("hello world", "id", 7, "quote", `a "b" c`, "eq", "x=y", "empty", "",
		"nl", "a\nb", "multi word key", 1, slog.Group("g", slog.String("k", "v"), slog.Int("n", 2)))
	line := bytes.TrimSuffix(buf.Bytes(), []byte("\n"))

	rec, err := pagedlog.SlogTextDecoder(line)
	if err != nil {
		t.Fatalf("%s: %v", line, err)
	}
	if rec.Level != slog.LevelWarn || rec.Message != "hello world" || rec.Time.IsZero() {
		t.Errorf("got %v %q %v", rec.Level, rec.Message, rec.Time)
	}
	want := []string{"id=7", `quote=a "b" c`, "eq=x=y", "empty=", "nl=a\nb", "multi word key=1", "g.k=v", "g.n=2"}
	if got := attrsOf(rec); !slices.Equal(got, want) {
		t.Errorf("got %q\nwant %q\nline %s", got, want, line)
	}
}

func TestSlogTextDecoderLevelsAndTime(t *testing.T) {
	rec, err := pagedlog.SlogTextDecoder([]byte(`time=2026-01-02T03:04:05.123Z level=ERROR+2 msg=x`))
	if err != nil {
		t.Fatal(err)
	}
	if rec.Level != slog.LevelError+2 || !rec.Time.Equal(time.Date(2026, 1, 2, 3, 4, 5, 123e6, time.UTC)) {
		t.Errorf("got %v %v", rec.Level, rec.Time)
	}
	// Absent builtin keys leave zero values.
	rec, err = pagedlog.SlogTextDecoder([]byte(`a=b`))
	if err != nil || !rec.Time.IsZero() || rec.Message != "" || rec.NumAttrs() != 1 {
		t.Errorf("got %+v, %v", rec, err)
	}
}

func TestSlogTextDecoderErrors(t *testing.T) {
	for _, line := range []string{
		`just some text`,
		`msg="unterminated`,
		`time=yesterday`,
		`level=LOUD`,
		`=value`,
		`key`,
		`key=`,
		`key= other=1`,
	} {
		if _, err := pagedlog.SlogTextDecoder([]byte(line)); err == nil {
			t.Errorf("%q: expected an error", line)
		}
	}
}

func TestSlogTextLog(t *testing.T) {
	name := filepath.Join(t.TempDir(), "app.log")
	var buf bytes.Buffer
	l := slog.New(slog.NewTextHandler(&buf, nil))
	for i := range 5 {
		l.Info("entry", "n", i)
		if i == 2 {
			buf.WriteString("garbage line\n")
		}
	}
	writeLines(t, name, buf.String())
	r := pagedlog.NewReader(pagedlog.SlogTextDecoder, []string{name}, pagedlog.WithChunkSize(64))
	page, err := r.Latest(t.Context(), 10)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, e := range page.Entries {
		got = append(got, strings.Join(attrsOf(e.Value), ","))
	}
	if want := []string{"n=4", "n=3", "n=2", "n=1", "n=0"}; !slices.Equal(got, want) || page.Skipped != 1 {
		t.Errorf("got %q, skipped %d", got, page.Skipped)
	}
}
