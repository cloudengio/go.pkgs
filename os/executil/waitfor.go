// Copyright 2026 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

package executil

import (
	"context"
	"time"

	"cloudeng.io/algo/ratecontrol"
)

// WaitFor calls ratecontrol.WaitFor.
//
// Deprecated: use ratecontrol.WaitFor.
func WaitFor(ctx context.Context, interval time.Duration, check func(ctx context.Context) (done bool, err error)) error {
	return ratecontrol.WaitFor(ctx, interval, check)
}

// WaitForBackoff calls ratecontrol.WaitForBackoff.
//
// Deprecated: use ratecontrol.WaitForBackoff.
func WaitForBackoff(ctx context.Context, backoff ratecontrol.Backoff, check func(ctx context.Context) (done bool, err error)) error {
	return ratecontrol.WaitForBackoff(ctx, backoff, check)
}
