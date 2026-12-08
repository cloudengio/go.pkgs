// Copyright 2026 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

package localfs_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"cloudeng.io/file"
	"cloudeng.io/file/localfs"
	"cloudeng.io/os/lockedfile"
)

var _ file.ReadWriteFileFS = (*localfs.T)(nil)

func lockedFS(t *testing.T) (*localfs.T, string) {
	t.Helper()
	name := filepath.Join(t.TempDir(), "f")
	if err := os.WriteFile(name, []byte("initial"), 0600); err != nil {
		t.Fatal(err)
	}
	return localfs.New(localfs.WithFileLocking()), name
}

func timedOut(ctx context.Context, d time.Duration) (context.Context, context.CancelFunc) {
	return context.WithTimeout(ctx, d)
}

func TestFileLockingExcludesWriter(t *testing.T) {
	fs, name := lockedFS(t)
	held, err := lockedfile.Edit(name) // exclusive, as a writer holds it
	if err != nil {
		t.Fatal(err)
	}
	defer func() { held.Close() }()

	ctx, cancel := timedOut(t.Context(), 100*time.Millisecond)
	defer cancel()
	if _, err := fs.ReadFileCtx(ctx, name); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("read: got %v, want deadline exceeded", err)
	}
	ctx2, cancel2 := timedOut(t.Context(), 100*time.Millisecond)
	defer cancel2()
	if err := fs.WriteFileCtx(ctx2, name, []byte("x"), 0600); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("write: got %v, want deadline exceeded", err)
	}
	ctx3, cancel3 := timedOut(t.Context(), 100*time.Millisecond)
	defer cancel3()
	if _, err := fs.Get(ctx3, name); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("get: got %v, want deadline exceeded", err)
	}
	// A timed out write must not have truncated the file.
	if err := held.Close(); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(name); string(got) != "initial" {
		t.Errorf("contents changed to %q", got)
	}
}

func TestFileLockingSharedReaders(t *testing.T) {
	fs, name := lockedFS(t)
	held, err := lockedfile.Open(name) // shared
	if err != nil {
		t.Fatal(err)
	}
	defer held.Close()

	ctx, cancel := timedOut(t.Context(), 2*time.Second)
	defer cancel()
	got, err := fs.ReadFileCtx(ctx, name)
	if err != nil || string(got) != "initial" {
		t.Errorf("read while read-locked: %q, %v", got, err)
	}
	ctx2, cancel2 := timedOut(t.Context(), 100*time.Millisecond)
	defer cancel2()
	if err := fs.Put(ctx2, name, 0600, []byte("x")); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("write while read-locked: got %v, want deadline exceeded", err)
	}
}

// releaseSoon write-locks name and releases the lock after a short delay.
func releaseSoon(t *testing.T, name string) {
	t.Helper()
	held, err := lockedfile.Edit(name)
	if err != nil {
		t.Fatal(err)
	}
	go func() {
		time.Sleep(100 * time.Millisecond)
		held.Close()
	}()
}

func TestFileLockingWaitsForRelease(t *testing.T) {
	fs, name := lockedFS(t)
	// Both the blocking and the polling paths must acquire the lock once it
	// is released.
	releaseSoon(t, name)
	if got, err := fs.ReadFile(name); err != nil || string(got) != "initial" {
		t.Errorf("ReadFile: %q, %v", got, err)
	}
	releaseSoon(t, name)
	ctx, cancel := timedOut(t.Context(), 5*time.Second)
	defer cancel()
	if err := fs.WriteFileCtx(ctx, name, []byte("new"), 0600); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(name); string(got) != "new" {
		t.Errorf("got %q", got)
	}
}

func TestFileLockingCancelledContext(t *testing.T) {
	fs, name := lockedFS(t)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := fs.ReadFileCtx(ctx, name); !errors.Is(err, context.Canceled) {
		t.Errorf("got %v", err)
	}
}

func TestFileLockingNoWriteTearing(t *testing.T) {
	fs, name := lockedFS(t)
	root := localfs.NewRoot(filepath.Dir(name), localfs.WithFileLocking())
	base := filepath.Base(name)
	payloads := make([][]byte, 4)
	valid := map[string]bool{"initial": true}
	for i := range payloads {
		payloads[i] = bytes.Repeat([]byte{byte('a' + i)}, 1<<16)
		valid[string(payloads[i])] = true
	}
	var wg sync.WaitGroup
	errs := make(chan error, 64)
	for i := range payloads {
		wg.Go(func() {
			for range 20 {
				var err error
				if i%2 == 0 {
					err = fs.WriteFile(name, payloads[i], 0600)
				} else {
					err = root.Put(t.Context(), base, 0600, payloads[i])
				}
				if err != nil {
					errs <- err
					return
				}
			}
		})
		wg.Go(func() {
			for range 20 {
				got, err := fs.ReadFile(name)
				if err == nil && !valid[string(got)] {
					err = fmt.Errorf("torn read of %d bytes", len(got))
				}
				if err != nil {
					errs <- err
					return
				}
			}
		})
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Error(err)
	}
}

func TestFileLockingDisabledByDefault(t *testing.T) {
	name := filepath.Join(t.TempDir(), "f")
	fs := localfs.New()
	if err := fs.WriteFile(name, []byte("a"), 0600); err != nil {
		t.Fatal(err)
	}
	if got, err := fs.ReadFile(name); err != nil || string(got) != "a" {
		t.Errorf("%q, %v", got, err)
	}
}

func TestFileLockingErrors(t *testing.T) {
	fs := localfs.New(localfs.WithFileLocking())
	missing := filepath.Join(t.TempDir(), "missing")
	if _, err := fs.ReadFile(missing); !fs.IsNotExist(err) {
		t.Errorf("got %v", err)
	}
	ctx, cancel := timedOut(t.Context(), time.Second)
	defer cancel()
	if _, err := fs.ReadFileCtx(ctx, missing); !fs.IsNotExist(err) {
		t.Errorf("got %v", err)
	}
	if err := fs.WriteFile(filepath.Join(missing, "x"), nil, 0600); err == nil {
		t.Error("expected error writing below a missing directory")
	}
}
