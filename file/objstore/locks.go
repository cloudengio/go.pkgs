// Copyright 2026 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

package objstore

import (
	"sync"

	"cloudeng.io/sync/ctxsync"
)

var (
	locksOnce sync.Once
	locksInst *ctxsync.KeyedMutex
)

// InitLocks initializes the process-wide KeyedMutex used by objstore
// (such as NewFileLocker and FromObjectFS) with the specified number of
// stripes, or ctxsync.DefaultStripes if stripes is not positive. Only the
// first call has effect, so callers that wish to configure the stripe count
// should invoke InitLocks from an init function or at startup before first use.
// If InitLocks has not been called before first use, it is initialized
// automatically with ctxsync.DefaultStripes.
func InitLocks(stripes int) {
	locksOnce.Do(func() {
		locksInst = ctxsync.NewKeyedMutex(stripes)
	})
}

func getLocks() *ctxsync.KeyedMutex {
	InitLocks(ctxsync.DefaultStripes)
	return locksInst
}
