// Copyright 2026 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

package cmdrunnertest_test

import (
	"errors"
	"testing"

	"cloudeng.io/cmdutil/cmdrunner"
	"cloudeng.io/cmdutil/cmdrunner/cmdrunnertest"
)

func TestFakeSeqAndPrefix(t *testing.T) {
	ctx := t.Context()
	fake := cmdrunnertest.NewFake(t).
		ExpectSeq("retry-cmd",
			cmdrunnertest.FakeResult{Err: errors.New("try1")},
			cmdrunnertest.FakeResult{Stdout: "ok"},
		).
		ExpectPrefix("tmp-cmd ", "matched", nil)

	res, err := fake.Exec(ctx, cmdrunner.Spec{Name: "retry-cmd"})
	if err == nil || err.Error() != "try1" {
		t.Fatalf("first call: res=%v err=%v", res, err)
	}
	res, err = fake.Exec(ctx, cmdrunner.Spec{Name: "retry-cmd"})
	if err != nil || res.Output() != "ok" {
		t.Fatalf("second call: res=%v err=%v", res, err)
	}
	res, err = fake.Exec(ctx, cmdrunner.Spec{Name: "tmp-cmd", Args: []string{"12345"}})
	if err != nil || res.Output() != "matched" {
		t.Fatalf("prefix call: res=%v err=%v", res, err)
	}
	if !fake.RanPrefix("tmp-cmd ") {
		t.Error("expected RanPrefix to be true")
	}
	if got := len(fake.Calls()); got != 3 {
		t.Errorf("len(Calls()) = %d, want 3", got)
	}
	fake.AssertNoUnexpected()
}
