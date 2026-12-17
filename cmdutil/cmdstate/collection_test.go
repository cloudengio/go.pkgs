// Copyright 2026 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

package cmdstate_test

import (
	"errors"
	"slices"
	"sync"
	"testing"

	"cloudeng.io/cmdutil/cmdstate"
	"cloudeng.io/file/objstore"
)

type sessionItem struct {
	User  string `json:"user"`
	Count int    `json:"count"`
}

func (s *sessionItem) Validate() error {
	if s.Count < 0 {
		return errors.New("negative count")
	}
	return nil
}

func TestCollectionCRUDListAndPubSub(t *testing.T) {
	ctx := t.Context()
	backing := objstore.NewMemory()

	col, err := cmdstate.NewCollection[sessionItem](backing, "sessions")
	if err != nil {
		t.Fatalf("NewCollection: %v", err)
	}
	defer col.Close()

	sub := col.Subscribe(ctx, 8)
	defer col.Unsubscribe(sub)

	// Put
	v1, err := col.Put(ctx, "alice", "web", sessionItem{User: "alice", Count: 1}, objstore.PutOptions{IfAbsent: true})
	if err != nil {
		t.Fatalf("Put: %v", err)
	}
	ev := mustRecv(t, sub.C())
	if ev.Key != "alice" || ev.Op != cmdstate.OpPut {
		t.Fatalf("unexpected Put event key/op: %+v", ev)
	}
	if ev.HasPrev || ev.Current.Count != 1 || ev.Version != v1 {
		t.Fatalf("unexpected Put event payload: %+v", ev)
	}

	// Update
	if _, err := col.Update(ctx, "alice", "api", func(s *sessionItem, exists bool) error {
		if !exists {
			t.Fatal("expected alice to exist")
		}
		s.Count += 4
		return nil
	}); err != nil {
		t.Fatalf("Update: %v", err)
	}
	ev = mustRecv(t, sub.C())
	if ev.Key != "alice" || ev.Op != cmdstate.OpPut || !ev.HasPrev {
		t.Fatalf("unexpected Update event header: %+v", ev)
	}
	if ev.Prev.Count != 1 || ev.Current.Count != 5 {
		t.Fatalf("unexpected Update event counts: %+v", ev)
	}
}

func TestCollectionListAndDelete(t *testing.T) {
	ctx := t.Context()
	backing := objstore.NewMemory()

	col, err := cmdstate.NewCollection[sessionItem](backing, "sessions")
	if err != nil {
		t.Fatalf("NewCollection: %v", err)
	}
	defer col.Close()

	sub := col.Subscribe(ctx, 8)
	defer col.Unsubscribe(sub)

	v1, err := col.Put(ctx, "alice", "web", sessionItem{User: "alice", Count: 5}, objstore.PutOptions{})
	if err != nil {
		t.Fatal(err)
	}
	mustRecv(t, sub.C())

	// Put second key and List
	if _, err := col.Put(ctx, "bob", "web", sessionItem{User: "bob", Count: 2}, objstore.PutOptions{}); err != nil {
		t.Fatal(err)
	}
	mustRecv(t, sub.C())

	var keys []string
	for k, err := range col.List(ctx, "") {
		if err != nil {
			t.Fatalf("List: %v", err)
		}
		keys = append(keys, k)
	}
	slices.Sort(keys)
	if !slices.Equal(keys, []string{"alice", "bob"}) {
		t.Fatalf("List = %v, want [alice bob]", keys)
	}

	got, ver, err := col.Get(ctx, "alice")
	if err != nil || got.Count != 5 || ver != v1 {
		t.Fatalf("Get(alice) = %+v, %q, %v", got, ver, err)
	}

	// Delete
	if err := col.Delete(ctx, "alice", "web", v1); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	ev := mustRecv(t, sub.C())
	if ev.Key != "alice" || ev.Op != cmdstate.OpDelete || ev.Source != "web" {
		t.Fatalf("unexpected Delete event: %+v", ev)
	}
}

func TestCollectionConcurrentPerKeyOrdering(t *testing.T) {
	ctx := t.Context()
	col, err := cmdstate.NewCollection[sessionItem](objstore.NewMemory(), "sessions")
	if err != nil {
		t.Fatal(err)
	}
	defer col.Close()

	const n = 20
	sub := col.Subscribe(ctx, n)
	defer col.Unsubscribe(sub)

	var wg sync.WaitGroup
	for range n {
		wg.Go(func() {
			if _, err := col.Update(ctx, "shared", "worker", func(s *sessionItem, _ bool) error {
				s.Count++
				return nil
			}); err != nil {
				t.Errorf("Update: %v", err)
			}
		})
	}
	wg.Wait()

	for i := 1; i <= n; i++ {
		ev := mustRecv(t, sub.C())
		if ev.Current.Count != i {
			t.Fatalf("event %d: got Count=%d, want %d (out of commit order)", i, ev.Current.Count, i)
		}
	}
}
