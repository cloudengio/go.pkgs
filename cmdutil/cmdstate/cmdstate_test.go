// Copyright 2026 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

package cmdstate_test

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"cloudeng.io/cmdutil/cmdstate"
	"cloudeng.io/file/objstore"
	"cloudeng.io/file/objstore/localstore"
)

type uiState struct {
	Filter   string   `json:"filter"`
	Selected int      `json:"selected"`
	History  []string `json:"history"`
}

func (s *uiState) SetDefaults() {
	if s.Filter == "" {
		s.Filter = "all"
	}
}

func (s *uiState) Validate() error {
	if s.Selected < 0 {
		return fmt.Errorf("negative selection %d", s.Selected)
	}
	return nil
}

func mustRecv[E any](t *testing.T, ch <-chan E) E {
	t.Helper()
	select {
	case ev := <-ch:
		return ev
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for event")
		var zero E
		return zero
	}
}

func TestStoreLifecycleAndPubSub(t *testing.T) {
	ctx := t.Context()
	backing := objstore.NewMemory()

	st, err := cmdstate.Open[uiState](ctx, backing, "ui/state.json",
		cmdstate.WithInitial(uiState{Selected: 1, History: []string{"init"}}),
	)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer st.Close()

	if got := st.Get(); got.Filter != "all" || got.Selected != 1 {
		t.Fatalf("initial Get() = %+v", got)
	}
	if st.Version() != "" {
		t.Fatalf("expected empty version before first persist, got %q", st.Version())
	}

	sub := st.Subscribe(ctx, 8)
	defer st.Unsubscribe(sub)

	if err := st.Update(ctx, "tui", func(s *uiState) error {
		s.Filter = "open"
		s.Selected = 3
		s.History = append(s.History, "open")
		return nil
	}); err != nil {
		t.Fatalf("Update: %v", err)
	}

	ev := mustRecv(t, sub.C())
	if ev.Op != cmdstate.OpPut || ev.Source != "tui" {
		t.Fatalf("unexpected change event op/source: %+v", ev)
	}
	if ev.Prev.Filter != "all" || ev.Current.Filter != "open" || ev.Current.Selected != 3 {
		t.Fatalf("unexpected change event state: %+v", ev)
	}

	// Failed Validate leaves store and subscribers untouched.
	if err := st.Update(ctx, "tui", func(s *uiState) error {
		s.Selected = -1
		return nil
	}); err == nil {
		t.Fatal("expected Validate error")
	}
	if got := st.Get(); got.Selected != 3 {
		t.Fatalf("Get() after failed Validate = %+v", got)
	}
}

func TestStoreReopen(t *testing.T) {
	ctx := t.Context()
	backing := objstore.NewMemory()
	st, err := cmdstate.Open[uiState](ctx, backing, "ui/state.json",
		cmdstate.WithInitial(uiState{Selected: 1, History: []string{"init"}}),
	)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.Update(ctx, "tui", func(s *uiState) error {
		s.Filter = "open"
		s.History = append(s.History, "open")
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	st.Close()

	// Reopen from backing store preserves persisted state.
	st2, err := cmdstate.Open[uiState](ctx, backing, "ui/state.json")
	if err != nil {
		t.Fatalf("re-Open: %v", err)
	}
	defer st2.Close()
	if got := st2.Get(); got.Filter != "open" || !slices.Equal(got.History, []string{"init", "open"}) {
		t.Fatalf("re-Open Get() = %+v", got)
	}
}

func TestStoreReloadAndReset(t *testing.T) {
	ctx := t.Context()
	backing := objstore.NewMemory()

	st, err := cmdstate.Open[uiState](ctx, backing, "ui/state.json",
		cmdstate.WithInitial(uiState{Selected: 1, History: []string{"init"}}),
	)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer st.Close()

	st2, err := cmdstate.Open[uiState](ctx, backing, "ui/state.json")
	if err != nil {
		t.Fatalf("Open st2: %v", err)
	}
	defer st2.Close()

	sub := st.Subscribe(ctx, 8)
	defer st.Unsubscribe(sub)

	// External update detected by Reload.
	if err := st2.Update(ctx, "other", func(s *uiState) error {
		s.Filter = "merged"
		return nil
	}); err != nil {
		t.Fatalf("st2.Update: %v", err)
	}
	if err := st.Reload(ctx); err != nil {
		t.Fatalf("Reload: %v", err)
	}
	ev := mustRecv(t, sub.C())
	if ev.Op != cmdstate.OpReload || ev.Current.Filter != "merged" {
		t.Fatalf("unexpected reload event: %+v", ev)
	}

	// Reset deletes persisted key and emits OpReset.
	if err := st.Reset(ctx, "cli"); err != nil {
		t.Fatalf("Reset: %v", err)
	}
	if _, _, err := backing.Get(ctx, "ui/state.json"); !errors.Is(err, objstore.ErrNotExist) {
		t.Fatalf("expected ErrNotExist after Reset, got %v", err)
	}
	ev = mustRecv(t, sub.C())
	if ev.Op != cmdstate.OpReset || ev.Source != "cli" || ev.Current.Selected != 1 || ev.Current.Filter != "all" {
		t.Fatalf("unexpected reset event: %+v", ev)
	}
}

func TestStoreLocalstoreAndCoalescing(t *testing.T) {
	ctx := t.Context()
	ls, err := localstore.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}

	st, err := cmdstate.Open[uiState](ctx, ls, "state.json")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	// Capacity-1 subscriber drops older updates under burst and keeps latest.
	sub := st.Subscribe(ctx, 1)
	defer st.Unsubscribe(sub)

	var wg sync.WaitGroup
	for i := range 10 {
		wg.Go(func() {
			if err := st.Update(ctx, "worker", func(s *uiState) error {
				s.Selected += i + 1
				return nil
			}); err != nil {
				t.Errorf("concurrent Update: %v", err)
			}
		})
	}
	wg.Wait()

	if got, want := st.Get().Selected, 55; got != want {
		t.Fatalf("Selected = %d, want %d", got, want)
	}

	// Drain until we see the latest state (Selected == 55).
	deadline := time.After(time.Second)
	for {
		select {
		case ev := <-sub.C():
			if ev.Current.Selected == 55 {
				return
			}
		case <-deadline:
			t.Fatal("never observed final coalesced state Selected == 55")
		}
	}
}

func TestOptionsTypeMismatchAndNoOpUpdate(t *testing.T) {
	ctx := t.Context()
	if _, err := cmdstate.Open[uiState](ctx, objstore.NewMemory(), "k", cmdstate.WithInitial("not a uiState")); err == nil {
		t.Error("expected an error for a WithInitial value of the wrong type")
	}
	st, err := cmdstate.Open[uiState](ctx, objstore.NewMemory(), "k", cmdstate.WithPerm(0o600))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	sub := st.Subscribe(ctx, 4)
	defer st.Unsubscribe(sub)
	set := func(s *uiState) error { s.Selected = 3; return nil }
	if err := st.Update(ctx, "t", set); err != nil {
		t.Fatal(err)
	}
	mustRecv(t, sub.C())
	ver := st.Version()
	if err := st.Update(ctx, "t", set); err != nil {
		t.Fatal(err)
	}
	if st.Version() != ver {
		t.Error("a no-op update changed the version")
	}
	select {
	case ev := <-sub.C():
		t.Errorf("unexpected event for a no-op update: %+v", ev)
	case <-time.After(50 * time.Millisecond):
	}
}

type checkedItem struct{ N int }

func (c *checkedItem) Validate() error {
	if c.N < 0 {
		return errors.New("negative")
	}
	return nil
}

func TestInvalidStoredState(t *testing.T) {
	ctx := t.Context()
	backing := objstore.NewMemory()
	if _, err := backing.Put(ctx, "k", []byte(`{"N": -1}`), objstore.PutOptions{}); err != nil {
		t.Fatal(err)
	}
	if _, err := cmdstate.Open[checkedItem](ctx, backing, "k"); err == nil || !strings.Contains(err.Error(), "invalid") {
		t.Errorf("Open: got %v", err)
	}
	col, err := cmdstate.NewCollection[checkedItem](backing, "")
	if err != nil {
		t.Fatal(err)
	}
	defer col.Close()
	if _, _, err := col.Get(ctx, "k"); err == nil {
		t.Error("Get: expected an error for invalid stored state")
	}
}
