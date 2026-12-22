// Copyright 2023 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

package localfs_test

import (
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"cloudeng.io/algo/digests"
	"cloudeng.io/file"
	"cloudeng.io/file/filewalk"
	"cloudeng.io/file/largefile"
	"cloudeng.io/file/localfs"
	"cloudeng.io/file/objstore"
)

var _ file.FS = (*localfs.R)(nil)
var _ file.FS = (*localfs.T)(nil)
var _ filewalk.FS = (*localfs.R)(nil)
var _ filewalk.FS = (*localfs.T)(nil)

func TestXAttr(t *testing.T) {
	tmpdir := t.TempDir()

	ctx := context.Background()
	fs := localfs.New()
	name := fs.Join(tmpdir, "testfile")
	// #nosec G306
	if err := os.WriteFile(name, make([]byte, 4096), 0644); err != nil {
		t.Fatal(err)
	}
	info, err := fs.Stat(ctx, name)
	if err != nil {
		t.Fatal(err)
	}
	xattr, err := fs.XAttr(ctx, name, info)
	if err != nil {
		t.Fatal(err)
	}
	if xattr.Device == 0 || xattr.FileID == 0 {
		t.Fatalf("got %v, want non-zero", xattr)
	}

	if got, want := xattr.Blocks, int64(8); got != want {
		t.Errorf("got %v, want %v", got, want)
	}

	uid, gid := os.Getuid(), os.Getgid()
	if got, want := xattr.UID, int64(uid); got != want {
		t.Errorf("got %v, want %v", got, want)
	}

	if got, want := xattr.GID, int64(gid); got != want {
		t.Errorf("got %v, want %v", got, want)
	}

	if got, want := xattr.Hardlinks, uint64(1); got != want {
		t.Errorf("got %v, want %v", got, want)
	}

	if xattr.UID == -1 && len(xattr.User) == 0 {
		t.Errorf("got %v, want non-empty User", xattr)
	}

	if xattr.UID == -1 && len(xattr.Group) == 0 {
		t.Errorf("got %v, want non-empty Group", xattr)
	}

}

func TestSetXAttr(t *testing.T) {
	x := file.XAttr{
		UID:       1,
		GID:       2,
		User:      "user",
		Group:     "group",
		Device:    3,
		FileID:    4,
		Blocks:    5,
		Hardlinks: 6,
	}
	now := time.Now()
	fi := file.NewInfo("test", 8, 0, now, x)

	if got, want := fi.Sys(), x; !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestLargeFile(t *testing.T) {
	ctx := context.Background()
	tmpdir := t.TempDir()
	name := filepath.Join(tmpdir, "largefile")
	content := []byte("0123456789abcdefghijklmnopqrstuvwxyz")
	if err := os.WriteFile(name, content, 0600); err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(name)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()

	blockSize := 10
	digest, _ := digests.New("sha-256", []byte("test-digest"))
	lf, err := localfs.NewLargeFile(f, blockSize, digest)
	if err != nil {
		t.Fatal(err)
	}

	if got, want := lf.Name(), name; got != want {
		t.Errorf("got %v, want %v", got, want)
	}

	size, bs := lf.ContentLengthAndBlockSize()
	if got, want := size, int64(len(content)); got != want {
		t.Errorf("got %v, want %v", got, want)
	}
	if got, want := bs, blockSize; got != want {
		t.Errorf("got %v, want %v", got, want)
	}

	if got, want := lf.Digest(), digest; got.Algo != want.Algo {
		t.Errorf("got %v, want %v", got, want)
	}

	// Test GetReader
	from, to := int64(5), int64(15)
	rd, retry, err := lf.GetReader(ctx, from, to)
	if err != nil {
		t.Fatal(err)
	}
	if retry.IsRetryable() {
		t.Errorf("expected not to be retryable")
	}

	// The returned reader is limited to the requested range.
	readContent, err := io.ReadAll(rd)
	if err != nil {
		t.Fatal(err)
	}

	if got, want := string(readContent), string(content[from:to+1]); got != want {
		t.Errorf("got %q, want %q", got, want)
	}

	if err := rd.Close(); err != nil {
		t.Errorf("close failed: %v", err)
	}
}

func TestLargeFileStreaming(t *testing.T) {
	name := filepath.Join(t.TempDir(), "largefile")
	content := bytes.Repeat([]byte("0123456789abcdefghijklmnopqrstuvwxyz"), 1000)
	if err := os.WriteFile(name, content, 0600); err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(name)
	if err != nil {
		t.Fatal(err)
	}
	lf, err := localfs.NewLargeFile(f, 1000, digests.Hash{})
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	dl := largefile.NewStreamingDownloader(lf, largefile.WithDownloadConcurrency(4))
	errCh := make(chan error, 1)
	go func() {
		_, err := dl.Run(context.Background())
		errCh <- err
	}()
	got, err := io.ReadAll(dl.Reader())
	if err != nil {
		t.Fatal(err)
	}
	if err := <-errCh; err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, content) {
		t.Errorf("downloaded content differs: got %v bytes, want %v", len(got), len(content))
	}
}

func TestLocalFS(t *testing.T) {
	ctx := context.Background()
	tmpdir := t.TempDir()
	fs := localfs.New()

	// Test Join and Base
	path := fs.Join("a", "b", "c")
	if got, want := path, filepath.Join("a", "b", "c"); got != want {
		t.Errorf("got %v, want %v", got, want)
	}
	if got, want := fs.Base(path), "c"; got != want {
		t.Errorf("got %v, want %v", got, want)
	}

	// WriteFile
	name := filepath.Join(tmpdir, "testfile")
	content := []byte("hello world")
	if err := fs.WriteFile(name, content, 0600); err != nil {
		t.Fatalf("WriteFile failed: %v", err)
	}

	// ReadFile
	readContent, err := fs.ReadFile(name)
	if err != nil {
		t.Fatalf("ReadFile failed: %v", err)
	}
	if got, want := string(readContent), string(content); got != want {
		t.Errorf("got %v, want %v", got, want)
	}

	// Stat
	info, err := fs.Stat(ctx, name)
	if err != nil {
		t.Fatalf("Stat failed: %v", err)
	}
	if got, want := info.Name(), "testfile"; got != want {
		t.Errorf("got %v, want %v", got, want)
	}
	if got, want := info.Size(), int64(len(content)); got != want {
		t.Errorf("got %v, want %v", got, want)
	}

	// Delete
	if err := fs.Delete(ctx, name); err != nil {
		t.Fatalf("Delete failed: %v", err)
	}
	if _, err := fs.Stat(ctx, name); !fs.IsNotExist(err) {
		t.Errorf("expected NotExist error, got %v", err)
	}

}

func TestRootedFS(t *testing.T) {
	ctx := context.Background()
	tmpdir := t.TempDir()
	root := filepath.Join(tmpdir, "root")
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}

	rfs := localfs.NewRoot(root)

	// Test Join -> should join relative paths
	if got, want := rfs.Join("a", "b"), filepath.Join("a", "b"); got != want {
		t.Errorf("got %v, want %v", got, want)
	}

	// WriteFile using relative path
	name := "testfile"
	content := []byte("rooted data")
	if err := rfs.WriteFile(name, content, 0600); err != nil {
		t.Fatalf("WriteFile failed: %v", err)
	}

	// Verify file exists on disk at expected location
	diskPath := filepath.Join(root, name)
	if _, err := os.Stat(diskPath); err != nil {
		t.Errorf("file not found on disk at %v: %v", diskPath, err)
	}

	// ReadFile
	readContent, err := rfs.ReadFile(name)
	if err != nil {
		t.Fatalf("ReadFile failed: %v", err)
	}
	if got, want := string(readContent), string(content); got != want {
		t.Errorf("got %v, want %v", got, want)
	}

	// Stat
	info, err := rfs.Stat(ctx, name)
	if err != nil {
		t.Fatalf("Stat failed: %v", err)
	}
	if got, want := info.Name(), "testfile"; got != want {
		t.Errorf("got %v, want %v", got, want)
	}

	// EnsurePrefix (MkdirAll)
	subDir := "sub/dir"
	if err := rfs.EnsurePrefix(ctx, subDir, 0700); err != nil {
		t.Fatalf("EnsurePrefix failed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, subDir)); err != nil {
		t.Errorf("directory not created on disk: %v", err)
	}

	// Delete
	if err := rfs.Delete(ctx, name); err != nil {
		t.Fatalf("Delete failed: %v", err)
	}
	if _, err := os.Stat(diskPath); !os.IsNotExist(err) {
		t.Errorf("file still exists on disk")
	}
}

// fileURL returns the file:// URI for the local path p, using forward slashes
// and a leading slash before any Windows drive, as in file:///c:/dir.
func fileURL(p string) string {
	p = filepath.ToSlash(p)
	if !strings.HasPrefix(p, "/") {
		p = "/" + p
	}
	return "file://" + p
}

func TestFileURI(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	uriDir := fileURL(dir)
	lfs := localfs.New()

	subURI := lfs.Join(uriDir, "sub")
	if err := lfs.EnsurePrefix(ctx, subURI, 0o700); err != nil {
		t.Fatalf("EnsurePrefix: %v", err)
	}
	fileURI := "file://localhost" + strings.TrimPrefix(fileURL(filepath.Join(subURI, "hello.txt")), "file://")
	if err := lfs.WriteFileCtx(ctx, fileURI, []byte("hello"), 0o600); err != nil {
		t.Fatalf("WriteFileCtx: %v", err)
	}
	got, err := lfs.ReadFileCtx(ctx, fileURI)
	if err != nil || string(got) != "hello" {
		t.Fatalf("ReadFileCtx: got %q, %v", got, err)
	}
	info, err := lfs.Stat(ctx, fileURI)
	if err != nil || info.Name() != "hello.txt" {
		t.Fatalf("Stat: %+v, %v", info, err)
	}
	if got, want := lfs.Base(fileURI), "hello.txt"; got != want {
		t.Errorf("Base: got %q, want %q", got, want)
	}

	sc := lfs.LevelScanner(fileURL(subURI))
	if !sc.Scan(ctx, 10) {
		t.Fatalf("LevelScanner.Scan failed: %v", sc.Err())
	}
	if ents := sc.Contents(); len(ents) != 1 || ents[0].Name != "hello.txt" {
		t.Errorf("LevelScanner contents: %+v", ents)
	}

	rfs := localfs.NewRoot(uriDir)
	got, err = rfs.ReadFileCtx(ctx, "file:///sub/hello.txt")
	if err != nil || string(got) != "hello" {
		t.Fatalf("R.ReadFileCtx: got %q, %v", got, err)
	}
	if err := lfs.Delete(ctx, fileURI); err != nil {
		t.Fatalf("Delete: %v", err)
	}
}

// A file:// URI naming another host must fail, not operate on the same path
// on this machine.
func TestFileURIRemoteHost(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	name := filepath.Join(dir, "hello.txt")
	if err := os.WriteFile(name, []byte("hello"), 0o600); err != nil {
		t.Fatal(err)
	}
	lfs := localfs.New()
	local := "file://localhost" + strings.TrimPrefix(fileURL(name), "file://")
	remote := "file://remotehost" + strings.TrimPrefix(fileURL(name), "file://")
	if _, err := lfs.ReadFileCtx(ctx, local); err != nil {
		t.Errorf("localhost: %v", err)
	}
	if _, err := lfs.ReadFileCtx(ctx, strings.Replace(local, "localhost", "LOCALHOST", 1)); err != nil {
		t.Errorf("LOCALHOST: %v", err)
	}
	if _, err := lfs.ReadFileCtx(ctx, remote); err == nil {
		t.Error("a remote host was treated as local")
	}
	if _, err := lfs.Stat(ctx, remote); err == nil {
		t.Error("Stat: a remote host was treated as local")
	}
	if err := lfs.Delete(ctx, remote); err == nil {
		t.Error("Delete: a remote host was treated as local")
	}
	if _, err := os.Stat(name); err != nil {
		t.Errorf("the file was removed: %v", err)
	}
}

// A file:// URI given to a rooted filesystem is relative to its root, with or
// without a Windows drive.
func TestRootedFileURIWithDrive(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "sub"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "sub", "hello.txt"), []byte("hello"), 0o600); err != nil {
		t.Fatal(err)
	}
	rfs := localfs.NewRoot(dir)
	for _, name := range []string{"file:///sub/hello.txt", "file:///c:/sub/hello.txt", "file://localhost/C:/sub/hello.txt", "sub/hello.txt"} {
		got, err := rfs.ReadFileCtx(ctx, name)
		if err != nil || string(got) != "hello" {
			t.Errorf("%s: got %q, %v", name, got, err)
		}
	}
}

var (
	_ objstore.ObjectFS = (*localfs.T)(nil)
	_ objstore.ObjectFS = (*localfs.R)(nil)
)
