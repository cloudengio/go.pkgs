// Copyright 2026 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

//go:build unix || windows

package lockedfile_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"cloudeng.io/os/lockedfile"
	"cloudeng.io/os/lockedfile/internal/testenv"
)

func TestTryEditSameProcess(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a.lock")

	f1, ok, err := lockedfile.TryEdit(path)
	if err != nil || !ok {
		t.Fatalf("first TryEdit: ok=%v err=%v", ok, err)
	}

	// A second attempt while held must return ok=false with no error.
	if f2, ok, err := lockedfile.TryEdit(path); err != nil || ok {
		if f2 != nil {
			_ = f2.Close()
		}
		t.Fatalf("second TryEdit: ok=%v err=%v, want ok=false err=nil", ok, err)
	}

	// After release, a new lock succeeds.
	if err := f1.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}
	f3, ok, err := lockedfile.TryEdit(path)
	if err != nil || !ok {
		t.Fatalf("TryEdit after close: ok=%v err=%v", ok, err)
	}
	_ = f3.Close()
}

func TestMutexTryLockSameProcess(t *testing.T) {
	mu := lockedfile.MutexAt(filepath.Join(t.TempDir(), "m.lock"))
	unlock, ok, err := mu.TryLock()
	if err != nil || !ok {
		t.Fatalf("first TryLock: ok=%v err=%v", ok, err)
	}
	if u2, ok, err := mu.TryLock(); err != nil || ok {
		if u2 != nil {
			u2()
		}
		t.Fatalf("second TryLock: ok=%v err=%v, want ok=false", ok, err)
	}
	unlock()
	unlock2, ok, err := mu.TryLock()
	if err != nil || !ok {
		t.Fatalf("TryLock after unlock: ok=%v err=%v", ok, err)
	}
	unlock2()
}

// TestMutexTryLockNonBlocking verifies TryLock returns promptly (does not block
// on the internal mutex) when the Mutex is already held by a blocking Lock in
// the same process.
func TestMutexTryLockNonBlocking(t *testing.T) {
	mu := lockedfile.MutexAt(filepath.Join(t.TempDir(), "n.lock"))
	unlock, err := mu.Lock()
	if err != nil {
		t.Fatalf("Lock: %v", err)
	}
	defer unlock()

	type result struct {
		ok  bool
		err error
	}
	done := make(chan result, 1)
	go func() {
		u, ok, err := mu.TryLock()
		if u != nil {
			u()
		}
		done <- result{ok, err}
	}()

	select {
	case r := <-done:
		if r.err != nil || r.ok {
			t.Fatalf("TryLock while held: ok=%v err=%v, want ok=false err=nil", r.ok, r.err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("TryLock blocked while the mutex was held")
	}
}

func mustTryRLock(t *testing.T, mu *lockedfile.Mutex) func() {
	t.Helper()
	unlock, ok, err := mu.TryRLock()
	if err != nil || !ok || unlock == nil {
		t.Fatalf("TryRLock: ok=%v, err=%v", ok, err)
	}
	return unlock
}

func mustFailTryRLock(t *testing.T, mu *lockedfile.Mutex) {
	t.Helper()
	if unlock, ok, err := mu.TryRLock(); unlock != nil || ok || err != nil {
		if unlock != nil {
			unlock()
		}
		t.Fatalf("TryRLock when held: ok=%v, err=%v, want ok=false err=nil", ok, err)
	}
}

func mustFailTryEdit(t *testing.T, path string) {
	t.Helper()
	if f, ok, err := lockedfile.TryEdit(path); err != nil || ok {
		if f != nil {
			_ = f.Close()
		}
		t.Fatalf("TryEdit when held: ok=%v, err=%v, want ok=false err=nil", ok, err)
	}
}

func TestMutexTryRLockMissingFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "missing.lock")
	mu := lockedfile.MutexAt(path)
	if unlock, ok, err := mu.TryRLock(); unlock != nil || ok || !os.IsNotExist(err) {
		t.Fatalf("TryRLock missing file: unlock present=%v, ok=%v, err=%v", unlock != nil, ok, err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("TryRLock created the lock file: %v", err)
	}
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	unlock := mustTryRLock(t, mu)
	defer unlock()
	mustFailTryRLock(t, mu)
	mustFailTryEdit(t, path)
}

func TestMutexTryRLockShared(t *testing.T) {
	path := filepath.Join(t.TempDir(), "shared.lock")
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	mu1 := lockedfile.MutexAt(path)
	mu2 := lockedfile.MutexAt(path)
	u1 := mustTryRLock(t, mu1)
	u2 := mustTryRLock(t, mu2)

	mustFailTryEdit(t, path)
	if u3, ok, err := lockedfile.MutexAt(path).TryLock(); u3 != nil || ok || err != nil {
		if u3 != nil {
			u3()
		}
		t.Fatalf("TryLock while read locked: ok=%v, err=%v", ok, err)
	}

	u1()
	mustFailTryEdit(t, path)
	u2()

	f, ok, err := lockedfile.TryEdit(path)
	if err != nil || !ok {
		t.Fatalf("TryEdit after releasing readers: ok=%v, err=%v", ok, err)
	}
	_ = f.Close()
}

// lockHelperEnv, when set, turns the test binary into a helper that acquires the
// named lock, signals readiness by creating <lock>.ready, and holds it until its
// stdin is closed.
const lockHelperEnv = "LOCKEDFILE_TRY_HELPER"

// TestTryLockHelper is the subprocess entry point for TestTryLockCrossProcess.
// It is a no-op unless invoked with lockHelperEnv set.
func TestTryLockHelper(t *testing.T) {
	path := os.Getenv(lockHelperEnv)
	if path == "" {
		t.Skip("helper: not invoked as a subprocess")
	}
	f, ok, err := lockedfile.TryEdit(path)
	if err != nil || !ok {
		t.Fatalf("helper TryEdit: ok=%v err=%v", ok, err)
	}

	if err := os.WriteFile(path+".ready", nil, 0o644); err != nil { //nolint:gosec // G306: Expect WriteFile permissions to be 0600 or less
		t.Fatalf("helper ready: %v", err)
	}
	buf := make([]byte, 1)
	_, _ = os.Stdin.Read(buf) // block until the parent closes stdin.
	_ = f.Close()
}

func waitForReady(t *testing.T, ready string) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for {
		if _, err := os.Stat(ready); err == nil {
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("child never acquired the lock")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestTryLockCrossProcess(t *testing.T) {
	testenv.MustHaveExec(t)
	path := filepath.Join(t.TempDir(), "cross.lock")

	cmd := exec.Command(os.Args[0], "-test.run=^TestTryLockHelper$", "-test.timeout=60s") //nolint:gosec // os.Args[0] is the test binary.
	cmd.Env = append(os.Environ(), lockHelperEnv+"="+path)
	cmd.Stderr = os.Stderr
	stdin, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = stdin.Close(); _ = cmd.Wait() }()

	waitForReady(t, path+".ready")

	// The parent must not be able to acquire the lock the child holds.
	mustFailTryEdit(t, path)

	mu := lockedfile.MutexAt(path)
	mustFailTryRLock(t, mu)

	// Release the child, then the lock must be acquirable.
	_ = stdin.Close()
	if err := cmd.Wait(); err != nil {
		t.Fatalf("child exited with error: %v", err)
	}
	mustTryRLock(t, mu)()
	f, ok, err := lockedfile.TryEdit(path)
	if err != nil || !ok {
		t.Fatalf("TryEdit after releasing the reader: ok=%v err=%v", ok, err)
	}
	_ = f.Close()
}

func TestMutexTryRLockCreate(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "created.lock")
	mu := lockedfile.MutexAt(path)
	unlock, ok, err := mu.TryRLockCreate()
	if err != nil || !ok || unlock == nil {
		t.Fatalf("TryRLockCreate: ok=%v, err=%v", ok, err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("lock file not created: %v", err)
	}
	// Shared with another reader, exclusive of a writer and of this Mutex.
	u2, ok, err := lockedfile.MutexAt(path).TryRLockCreate()
	if err != nil || !ok {
		t.Fatalf("second reader: ok=%v, err=%v", ok, err)
	}
	mustFailTryRLock(t, mu)
	mustFailTryEdit(t, path)
	unlock()
	u2()

	// A held write lock is not an error, and the file is not created again.
	f, ok, err := lockedfile.TryEdit(path)
	if err != nil || !ok {
		t.Fatalf("TryEdit: ok=%v, err=%v", ok, err)
	}
	if u, ok, err := lockedfile.MutexAt(path).TryRLockCreate(); u != nil || ok || err != nil {
		t.Fatalf("TryRLockCreate while write locked: ok=%v, err=%v", ok, err)
	}
	_ = f.Close()
}

func TestMutexTryRLockCreateError(t *testing.T) {
	bad := lockedfile.MutexAt(filepath.Join(t.TempDir(), "no", "such", "dir", "x.lock"))
	// The Mutex is not left locked by a failure, so the error is repeated.
	for range 2 {
		if u, ok, err := bad.TryRLockCreate(); u != nil || ok || err == nil {
			t.Fatalf("TryRLockCreate in missing dir: ok=%v, err=%v", ok, err)
		}
	}
}
