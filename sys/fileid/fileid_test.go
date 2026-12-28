// Copyright 2026 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

package fileid_test

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"cloudeng.io/sys/fileid"
)

func get(t *testing.T, name string) (fileid.ID, int64) {
	t.Helper()
	f, err := os.Open(name)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	id, size, err := fileid.Get(f)
	if err != nil {
		t.Fatal(err)
	}
	sid, ssize, err := fileid.Stat(name)
	if err != nil {
		t.Fatal(err)
	}
	if id != sid || size != ssize {
		t.Errorf("%v: Get %+v %v, Stat %+v %v", name, id, size, sid, ssize)
	}
	return id, size
}

func birthTimeExpected() bool {
	switch runtime.GOOS {
	case "darwin", "freebsd", "netbsd", "windows":
		return true
	}
	return false
}

func TestIdentity(t *testing.T) {
	dir := t.TempDir()
	a, b := filepath.Join(dir, "a"), filepath.Join(dir, "b")
	if err := os.WriteFile(a, []byte("hello\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(b, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	ida, sizea := get(t, a)
	idb, sizeb := get(t, b)
	if sizea != 6 || sizeb != 0 {
		t.Errorf("sizes: %v, %v", sizea, sizeb)
	}
	if ida.Inode == 0 || ida == idb || ida.Device != idb.Device {
		t.Errorf("a: %+v, b: %+v", ida, idb)
	}
	checkBirthTime(t, ida)

	// Directories are supported.
	if id, _ := get(t, dir); id == ida || id.Inode == 0 {
		t.Errorf("directory: %+v", id)
	}
}

func checkBirthTime(t *testing.T, id fileid.ID) {
	t.Helper()
	switch {
	case id.HasBirthTime():
		bt := time.Unix(0, id.Birth)
		if since := time.Since(bt); since < -time.Minute || since > time.Hour {
			t.Errorf("implausible birth time: %v", bt)
		}
	case birthTimeExpected():
		t.Errorf("no birth time: %+v", id)
	default:
		t.Logf("no birth time recorded for %+v", id)
	}
}

func TestRenameAndAppend(t *testing.T) {
	// Renaming, and appending to, a file keeps its identity.
	dir := t.TempDir()
	a, c := filepath.Join(dir, "a"), filepath.Join(dir, "c")
	if err := os.WriteFile(a, []byte("hello\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	ida, _ := get(t, a)
	if err := os.Rename(a, c); err != nil {
		t.Fatal(err)
	}
	f, err := os.OpenFile(c, os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteString("world\n"); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	if id, size := get(t, c); id != ida || size != 12 {
		t.Errorf("after rename and append: %+v %v, want %+v 12", id, size, ida)
	}
}

func TestSymlink(t *testing.T) {
	dir := t.TempDir()
	target, link := filepath.Join(dir, "target"), filepath.Join(dir, "link")
	if err := os.WriteFile(target, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	idt, _ := get(t, target)
	idl, _ := get(t, link)
	if idt != idl {
		t.Errorf("Stat does not follow symlinks: %+v, %+v", idt, idl)
	}
}

func TestReplaced(t *testing.T) {
	// A file replaced by another of the same name has a different ID.
	dir := t.TempDir()
	name, tmp := filepath.Join(dir, "f"), filepath.Join(dir, "f.tmp")
	if err := os.WriteFile(name, []byte("1"), 0o600); err != nil {
		t.Fatal(err)
	}
	before, _ := get(t, name)
	if err := os.WriteFile(tmp, []byte("2"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(tmp, name); err != nil {
		t.Fatal(err)
	}
	if after, _ := get(t, name); after == before {
		t.Errorf("replaced file has the same ID: %+v", after)
	}
}

func TestMissing(t *testing.T) {
	if _, _, err := fileid.Stat(filepath.Join(t.TempDir(), "missing")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("got %v, want fs.ErrNotExist", err)
	}
}

func ExampleStat() {
	f, _ := os.CreateTemp("", "fileid")
	defer os.Remove(f.Name())
	defer f.Close()
	before, _, _ := fileid.Get(f)
	renamed := f.Name() + ".1"
	_ = os.Rename(f.Name(), renamed)
	defer os.Remove(renamed)
	after, _, _ := fileid.Stat(renamed)
	fmt.Println(before == after)
	// Output: true
}
