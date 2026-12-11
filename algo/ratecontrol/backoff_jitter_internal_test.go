// Copyright 2026 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

package ratecontrol

import (
	"testing"
	"time"
)

// delays returns the delays that bo would use for n rounds.
func delays(bo *ExponentialBackoff, n int) []time.Duration {
	var d []time.Duration
	for range n {
		delay, _ := bo.peekDelay()
		d = append(d, delay)
		bo.advance()
	}
	return d
}

func TestRandomizedDelaysEveryRound(t *testing.T) {
	const initial = time.Millisecond
	const rounds = 200

	// With unlimited retries and a single step the nominal delay is always
	// initial, so every round must be drawn from (0, initial].
	bo := NewExponentialBackoffJitter(initial, 1, WithUnlimitedRetries(true))
	distinct := map[time.Duration]bool{}
	for i, d := range delays(bo.ExponentialBackoff, rounds) {
		if d <= 0 || d > initial {
			t.Fatalf("round %v: delay %v not in (0, %v]", i, d, initial)
		}
		distinct[d] = true
	}
	if len(distinct) < rounds/2 {
		t.Errorf("only %v distinct delays in %v rounds: not rerandomized", len(distinct), rounds)
	}

	// The offset variant randomizes only the first round.
	off := NewExponentialBackoffOffset(initial, 1, WithUnlimitedRetries(true))
	distinct = map[time.Duration]bool{}
	for _, d := range delays(off.ExponentialBackoff, rounds)[1:] {
		distinct[d] = true
	}
	if len(distinct) != 1 {
		t.Errorf("offset variant: got %v distinct delays after the first, want 1", len(distinct))
	}
}

func TestRandomizedDelaysBounds(t *testing.T) {
	const initial = time.Millisecond
	const steps = 6
	for range 50 {
		bo := NewExponentialBackoffJitter(initial, steps)
		for i, d := range delays(bo.ExponentialBackoff, steps) {
			if limit := initial << i; d <= 0 || d > limit {
				t.Fatalf("round %v: delay %v not in (0, %v]", i, d, limit)
			}
		}
		if _, done := bo.peekDelay(); !done {
			t.Fatal("expected done after steps rounds")
		}
	}
}
