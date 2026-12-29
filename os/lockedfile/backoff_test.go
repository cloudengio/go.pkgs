// Copyright 2026 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

package lockedfile_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"cloudeng.io/algo/ratecontrol"
	"cloudeng.io/os/lockedfile"
)

func shortBackoff() ratecontrol.Backoff {
	return ratecontrol.NewExponentialBackoff(time.Millisecond, 3)
}

func TestBackoffAcquiresFreeLock(t *testing.T) {
	path := filepath.Join(t.TempDir(), "free.lock")
	f, ok, err := lockedfile.EditBackoff(t.Context(), shortBackoff(), path)
	if err != nil || !ok {
		t.Fatalf("EditBackoff: ok=%v, err=%v", ok, err)
	}
	_ = f.Close()

	unlock, ok, err := lockedfile.MutexAt(path).LockBackoff(t.Context(), shortBackoff())
	if err != nil || !ok {
		t.Fatalf("LockBackoff: ok=%v, err=%v", ok, err)
	}
	unlock()
	unlock, ok, err = lockedfile.MutexAt(path).RLockBackoff(t.Context(), shortBackoff())
	if err != nil || !ok {
		t.Fatalf("RLockBackoff: ok=%v, err=%v", ok, err)
	}
	unlock()
	unlock, ok, err = lockedfile.MutexAt(path+".new").RLockCreateBackoff(t.Context(), shortBackoff())
	if err != nil || !ok {
		t.Fatalf("RLockCreateBackoff: ok=%v, err=%v", ok, err)
	}
	unlock()
}

func TestBackoffExhausted(t *testing.T) {
	path := filepath.Join(t.TempDir(), "held.lock")
	held, ok, err := lockedfile.TryEdit(path)
	if err != nil || !ok {
		t.Fatalf("TryEdit: ok=%v, err=%v", ok, err)
	}
	defer held.Close()

	if f, ok, err := lockedfile.EditBackoff(t.Context(), shortBackoff(), path); f != nil || ok || err != nil {
		t.Errorf("EditBackoff: ok=%v, err=%v, want ok=false err=nil", ok, err)
	}
	if u, ok, err := lockedfile.MutexAt(path).LockBackoff(t.Context(), shortBackoff()); u != nil || ok || err != nil {
		t.Errorf("LockBackoff: ok=%v, err=%v, want ok=false err=nil", ok, err)
	}
	if u, ok, err := lockedfile.MutexAt(path).RLockBackoff(t.Context(), shortBackoff()); u != nil || ok || err != nil {
		t.Errorf("RLockBackoff: ok=%v, err=%v, want ok=false err=nil", ok, err)
	}
	if u, ok, err := lockedfile.MutexAt(path).RLockCreateBackoff(t.Context(), shortBackoff()); u != nil || ok || err != nil {
		t.Errorf("RLockCreateBackoff: ok=%v, err=%v, want ok=false err=nil", ok, err)
	}
}

func TestBackoffAcquiresAfterRelease(t *testing.T) {
	path := filepath.Join(t.TempDir(), "release.lock")
	held, ok, err := lockedfile.TryEdit(path)
	if err != nil || !ok {
		t.Fatalf("TryEdit: ok=%v, err=%v", ok, err)
	}
	go func() {
		time.Sleep(50 * time.Millisecond)
		_ = held.Close()
	}()
	backoff := ratecontrol.NewExponentialBackoff(5*time.Millisecond, 10)
	unlock, ok, err := lockedfile.MutexAt(path).LockBackoff(t.Context(), backoff)
	if err != nil || !ok {
		t.Fatalf("LockBackoff: ok=%v, err=%v, retries=%d", ok, err, backoff.Retries())
	}
	unlock()
	if backoff.Retries() == 0 {
		t.Error("expected the lock to be acquired after retrying")
	}
}

func TestBackoffContextAndErrors(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ctx.lock")
	held, ok, err := lockedfile.TryEdit(path)
	if err != nil || !ok {
		t.Fatalf("TryEdit: ok=%v, err=%v", ok, err)
	}
	defer held.Close()

	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Millisecond)
	defer cancel()
	slow := ratecontrol.NewExponentialBackoff(time.Hour, 3)
	if _, ok, err := lockedfile.EditBackoff(ctx, slow, path); ok || err != context.DeadlineExceeded {
		t.Errorf("EditBackoff: ok=%v, err=%v, want %v", ok, err, context.DeadlineExceeded)
	}

	// Errors from the attempt are returned without retrying.
	missing := filepath.Join(t.TempDir(), "missing.lock")
	backoff := shortBackoff()
	if _, ok, err := lockedfile.MutexAt(missing).RLockBackoff(t.Context(), backoff); ok || !os.IsNotExist(err) {
		t.Errorf("RLockBackoff on missing file: ok=%v, err=%v", ok, err)
	}
	if backoff.Retries() != 0 {
		t.Errorf("retried %d times after an error", backoff.Retries())
	}
}
