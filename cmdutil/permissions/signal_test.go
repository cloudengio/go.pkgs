// Copyright 2026 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

package permissions_test

import (
	"context"
	"errors"
	"testing"

	"cloudeng.io/cmdutil/permissions"
)

func TestSignalTargetMatches(t *testing.T) {
	rels := []string{permissions.ToSelf, permissions.ToGroupMember, permissions.ToOutsider}
	for _, tc := range []struct {
		target string
		want   []bool // self, group member, outsider
	}{
		{"none", []bool{false, false, false}},
		{"any", []bool{true, true, true}},
		{"self", []bool{true, false, false}},
		{"process-group", []bool{true, true, false}},
		{"others", []bool{false, true, true}},
		{" self ", []bool{true, false, false}},
	} {
		ts, err := permissions.ParseSignalTarget(tc.target)
		if err != nil {
			t.Fatalf("%v: %v", tc.target, err)
		}
		for i, rel := range rels {
			if got := ts.Matches(permissions.SignalRequest{Target: rel}); got != tc.want[i] {
				t.Errorf("%v: %v: got %v, want %v", tc.target, rel, got, tc.want[i])
			}
		}
	}
	if permissions.SignalSelf.Matches(permissions.SignalRequest{Target: "bogus"}) {
		t.Error("an unknown relationship must not match")
	}
}

func TestParseSignalTarget(t *testing.T) {
	ts, err := permissions.ParseSignalTarget("process-group")
	if err != nil || ts != permissions.SignalProcessGroup || ts.String() != "process-group" {
		t.Errorf("got %v, %v", ts, err)
	}
	for _, in := range []string{"", "all", "Self", "self,others"} {
		if _, err := permissions.ParseSignalTarget(in); !errors.Is(err, permissions.ErrInvalidSignalTarget) {
			t.Errorf("%q: got %v", in, err)
		}
	}
}

func TestSignalPolicy(t *testing.T) {
	ctx := context.Background()
	cfg, err := permissions.ParseYAML([]byte(`
actions:
  allow:
    - name: tool
      match: '^tool$'
      permissions:
        - signal(process-group)
        - '!signal(others)'
`))
	if err != nil {
		t.Fatal(err)
	}
	pol, err := cfg.Compile(ctx, permissions.DefaultRegistry(), testRegistry())
	if err != nil {
		t.Fatal(err)
	}
	dec, err := pol.CheckAction(ctx, []string{"tool"}, nil)
	if err != nil || !dec.Allowed {
		t.Fatalf("%+v, %v", dec, err)
	}
	// A deny takes precedence: group members are others, so only self remains.
	for rel, want := range map[string]bool{
		permissions.ToSelf:        true,
		permissions.ToGroupMember: false,
		permissions.ToOutsider:    false,
	} {
		d, err := dec.Check(ctx, permissions.SignalRequest{Target: rel})
		if err != nil || d.Allowed != want {
			t.Errorf("%v: got %v, want %v, err=%v", rel, d.Allowed, want, err)
		}
	}
	// With no signal permission, nothing may be signalled.
	if d, _ := (permissions.Decision{}).Check(ctx, permissions.SignalRequest{Target: permissions.ToSelf}); d.Allowed {
		t.Error("signalling allowed by default")
	}
}

func TestSignalUnsupported(t *testing.T) {
	ctx := context.Background()
	cfg, err := permissions.ParseYAML([]byte(
		"actions:\n  allow:\n    - match: ls\n      permissions: [\"signal(self)\"]\n"))
	if err != nil {
		t.Fatal(err)
	}
	_, err = cfg.Compile(ctx)
	if !errors.Is(err, permissions.ErrFuncUnsupported) {
		t.Errorf("got %v, want %v", err, permissions.ErrFuncUnsupported)
	}
}
