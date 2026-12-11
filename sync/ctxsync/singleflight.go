// Copyright 2026 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

package ctxsync

import (
	"context"
	"errors"

	"golang.org/x/sync/singleflight"
)

// SingleFlight mirrors golang.org/x/sync/singleflight.Group but with different
// handling of context cancellation. In particular, if a shared invocation returns
// with a canceled or timed out context, but the caller's context is not canceled,
// SingleFlight will reissue the invocation. This handles the case where one
// invocation has its context canceled, but others have not and hence could
// potentially succeed if reissued.
type SingleFlight struct {
	g singleflight.Group
}

// New creates a new SingleFlight instance.
func New() *SingleFlight {
	return &SingleFlight{}
}

// MaxReissues is the number of times that Do will reissue an invocation that
// returned a context error belonging to another caller. It bounds the work
// done on behalf of a caller whose own context is still live but whose fn
// keeps reporting someone else's cancellation; after the last reissue the
// result of the final invocation is returned as it stands.
const MaxReissues = 8

func shouldReissue(ctx context.Context, err error, shared bool) bool {
	return shared && (errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded)) && ctx.Err() == nil
}

// Do is like singleflight.Group.Do but with different handling of context
// cancellation. In particular, if a shared invocation returns with a canceled
// or timed out context, but the caller's context is not canceled,
// SingleFlight will reissue the invocation, at most MaxReissues times.
func (g *SingleFlight) Do(ctx context.Context, key string, fn func() (any, error)) (v any, err error, shared bool) { //nolint:revive // ignore error should be last to mirror singleflight.Group.Do signature
	for range MaxReissues + 1 {
		v, err, shared = g.g.Do(key, fn)
		if shouldReissue(ctx, err, shared) {
			continue
		}
		return
	}
	return
}

// DoChan is like singleflight.Group.DoChan but with different handling of context
// cancellation. In particular, if a shared invocation returns with a canceled
// or timed out context, but the caller's context is not canceled,
// SingleFlight will reissue the invocation, at most MaxReissues times.
func (g *SingleFlight) DoChan(ctx context.Context, key string, fn func() (any, error)) <-chan singleflight.Result {
	out := make(chan singleflight.Result, 1)
	go func() {
		for i := range MaxReissues + 1 {
			ch := g.g.DoChan(key, fn)
			select {
			case res := <-ch:
				if i < MaxReissues && shouldReissue(ctx, res.Err, res.Shared) {
					// The invocation was shared and the error was a cancellation error, but our context is not canceled. Retry the invocation.
					continue
				}
				out <- res
				return
			case <-ctx.Done():
				out <- singleflight.Result{Err: ctx.Err()}
				return
			}
		}
	}()
	return out
}

// Forget tells the SingleFlight to forget about key, so that future calls for
// it share a new invocation rather than the result of the one in flight.
func (g *SingleFlight) Forget(key string) {
	g.g.Forget(key)
}
