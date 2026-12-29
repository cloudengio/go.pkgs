// Copyright 2026 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

package executil_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"cloudeng.io/algo/ratecontrol"
	"cloudeng.io/os/executil"
)

// The wrappers are tested in ratecontrol; this checks that they forward.
func TestWaitForWrappers(t *testing.T) {
	calls := 0
	check := func(context.Context) (bool, error) { calls++; return calls == 3, nil }
	if err := executil.WaitFor(t.Context(), time.Millisecond, check); err != nil || calls != 3 {
		t.Errorf("WaitFor: calls=%d, err=%v", calls, err)
	}
	never := func(context.Context) (bool, error) { return false, nil }
	err := executil.WaitForBackoff(t.Context(), ratecontrol.NewExponentialBackoff(time.Millisecond, 2), never)
	if !errors.Is(err, ratecontrol.ErrBackoffExhausted) {
		t.Errorf("WaitForBackoff: %v", err)
	}
}
