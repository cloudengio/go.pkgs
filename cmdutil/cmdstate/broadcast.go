// Copyright 2026 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

package cmdstate

import (
	"context"
	"sync"

	"cloudeng.io/sync/patterns"
)

// Op identifies the kind of state change delivered to subscribers.
type Op int

const (
	// OpPut indicates state was created or updated.
	OpPut Op = iota
	// OpDelete indicates a keyed item was deleted.
	OpDelete
	// OpReload indicates state was refreshed from the backing store.
	OpReload
	// OpReset indicates state was reset to its initial value.
	OpReset
)

// String implements fmt.Stringer.
func (op Op) String() string {
	switch op {
	case OpPut:
		return "put"
	case OpDelete:
		return "delete"
	case OpReload:
		return "reload"
	case OpReset:
		return "reset"
	default:
		return "unknown"
	}
}

// broadcaster wraps patterns.PubSub with a mutex around Publish so that all
// subscribers observe the events in the order in which Publish was called,
// without a background forwarding goroutine. That is the commit order only if
// the callers hold a lock across committing and publishing, as Store and
// Collection do.
type broadcaster[E any] struct {
	mu sync.Mutex
	ps *patterns.PubSub[E]
}

func newBroadcaster[E any]() *broadcaster[E] {
	return &broadcaster[E]{
		ps: patterns.NewPubSub[E](),
	}
}

func (b *broadcaster[E]) Subscribe(ctx context.Context, capacity int) *patterns.Subscriber[E] {
	return b.ps.Subscribe(ctx, capacity)
}

func (b *broadcaster[E]) Unsubscribe(sub *patterns.Subscriber[E]) {
	b.ps.Unsubscribe(sub)
}

func (b *broadcaster[E]) Publish(ev E) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.ps.Publish(ev)
}

func (b *broadcaster[E]) Close() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.ps.Close()
}
