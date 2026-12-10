// Copyright 2026 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

// Package stripes provides a fixed size set of mutexes selected by key.
package stripes

import (
	"hash/fnv"
	"sync"
)

// N is the number of stripes.
const N = 64

// Index returns the stripe used for key.
func Index(key string) int {
	h := fnv.New32a()
	_, _ = h.Write([]byte(key))
	return int(h.Sum32() % N)
}

// Mutexes is a set of N mutexes.
type Mutexes [N]sync.Mutex

// For returns the mutex used for key.
func (m *Mutexes) For(key string) *sync.Mutex {
	return &m[Index(key)]
}
