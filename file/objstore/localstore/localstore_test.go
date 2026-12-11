// Copyright 2026 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

package localstore_test

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"sync"
	"testing"

	"cloudeng.io/file/objstore"
	"cloudeng.io/file/objstore/localstore"
	"cloudeng.io/file/objstore/objstoretest"
)

func newStore(t *testing.T) *localstore.Store {
	t.Helper()
	s, err := localstore.New(filepath.Join(t.TempDir(), "store"))
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestConformance(t *testing.T) {
	objstoretest.Run(t, func(t *testing.T) objstore.Store { return newStore(t) })
}

func TestScopeConformance(t *testing.T) {
	objstoretest.RunScope(t, func(t *testing.T) (objstore.Store, objstore.Store) {
		t.Helper()
		root := filepath.Join(t.TempDir(), "store")
		s1, err := localstore.New(root)
		if err != nil {
			t.Fatal(err)
		}
		s2, err := localstore.New(root)
		if err != nil {
			t.Fatal(err)
		}
		return s1, s2
	})
}

func TestFilesAndPermissions(t *testing.T) {
	s := newStore(t)
	ctx := t.Context()
	if _, err := s.Put(ctx, "a/b", []byte("x"), objstore.PutOptions{}); err != nil {
		t.Fatal(err)
	}
	name := filepath.Join(s.Root(), "a", "b")
	if runtime.GOOS != "windows" {
		// An existing file's permissions are reset on every Put.
		if err := os.Chmod(name, 0644); err != nil {
			t.Fatal(err)
		}
		if _, err := s.Put(ctx, "a/b", []byte("y"), objstore.PutOptions{}); err != nil {
			t.Fatal(err)
		}
		fi, err := os.Stat(name)
		if err != nil || fi.Mode().Perm() != 0600 {
			t.Errorf("mode %v, %v, want 0600", fi.Mode().Perm(), err)
		}
	}
	// No temporary files are left behind and internal files are not listed.
	entries, err := os.ReadDir(filepath.Join(s.Root(), "a"))
	if err != nil || len(entries) != 1 {
		t.Errorf("directory entries %v, %v", entries, err)
	}
	for k, err := range s.List(ctx, "") {
		if err != nil || k != "a/b" {
			t.Errorf("List: %q, %v", k, err)
		}
	}
	for _, err := range s.List(ctx, "../") {
		if !errors.Is(err, objstore.ErrInvalidKey) {
			t.Errorf("List outside of the root: %v", err)
		}
	}
}

const (
	helperEnv  = "LOCALSTORE_TEST_HELPER_ROOT"
	helperIncs = 25
)

// TestHelperProcess increments a counter on behalf of TestCrossProcess.
func TestHelperProcess(t *testing.T) {
	root := os.Getenv(helperEnv)
	if root == "" {
		t.Skip("only run as a helper process")
	}
	s, err := localstore.New(root)
	if err != nil {
		t.Fatal(err)
	}
	for range helperIncs {
		if err := objstoretest.Increment(t.Context(), s, "counter"); err != nil {
			t.Fatal(err)
		}
	}
	// Race to take each of the shared keys.
	for i := range helperIncs {
		if _, err := s.Take(t.Context(), fmt.Sprintf("take/%d", i)); err == nil {
			if err := objstoretest.Increment(t.Context(), s, "taken"); err != nil {
				t.Fatal(err)
			}
		} else if !errors.Is(err, fs.ErrNotExist) {
			t.Fatal(err)
		}
	}
}

// TestCrossProcess runs Update and Take concurrently in several processes.
func TestCrossProcess(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping cross-process test in short mode")
	}
	s := newStore(t)
	ctx := t.Context()
	for i := range helperIncs {
		if _, err := s.Put(ctx, fmt.Sprintf("take/%d", i), []byte("v"), objstore.PutOptions{}); err != nil {
			t.Fatal(err)
		}
	}
	const procs = 4
	var wg sync.WaitGroup
	for range procs {
		wg.Go(func() {
			cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestHelperProcess$", "-test.count=1") //nolint:gosec // G204: re-runs this test binary.
			cmd.Env = append(os.Environ(), helperEnv+"="+s.Root())
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Errorf("helper: %v: %s", err, out)
			}
		})
	}
	wg.Wait()
	for key, want := range map[string]int{"counter": procs * helperIncs, "taken": helperIncs} {
		data, _, err := s.Get(ctx, key)
		if err != nil || string(data) != strconv.Itoa(want) {
			t.Errorf("%s = %q, %v, want %d", key, data, err, want)
		}
	}
}
