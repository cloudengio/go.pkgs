// Copyright 2026 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

//go:build unix

package localfs_test

import (
	"context"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"cloudeng.io/file/localfs"
)

func TestScanFIFODoesNotHang(t *testing.T) {
	fifo := filepath.Join(t.TempDir(), "named.pipe")
	if err := syscall.Mkfifo(fifo, 0o600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	for _, wait := range []time.Duration{0, 500 * time.Millisecond} {
		ds := localfs.NewLevelScanner(fifo, wait)
		if ds.Scan(ctx, 1) {
			t.Fatalf("expected Scan on FIFO (wait=%v) to fail", wait)
		}
		if ds.Err() == nil {
			t.Fatalf("expected non-nil error on FIFO (wait=%v)", wait)
		}
	}
}
