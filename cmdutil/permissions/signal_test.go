// Copyright 2026 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

package permissions_test

import (
	"context"
	"errors"
	"slices"
	"testing"

	"cloudeng.io/cmdutil/permissions"
)

func TestSignalTargetsMatches(t *testing.T) {
	rels := []string{permissions.ToSelf, permissions.ToGroupMember, permissions.ToOutsider}
	for _, tc := range []struct {
		targets []string
		want    []bool // self, group member, outsider
	}{
		{[]string{"none"}, []bool{false, false, false}},
		{[]string{"any"}, []bool{true, true, true}},
		{[]string{"self"}, []bool{true, false, false}},
		{[]string{"process-group"}, []bool{true, true, false}},
		{[]string{"others"}, []bool{false, true, true}},
		{[]string{"self", "others"}, []bool{true, true, true}},
		{[]string{" self ", "self"}, []bool{true, false, false}},
	} {
		ts, err := permissions.ParseSignalTargets(tc.targets...)
		if err != nil {
			t.Fatalf("%v: %v", tc.targets, err)
		}
		for i, rel := range rels {
			if got := ts.Matches(permissions.SignalRequest{Target: rel}); got != tc.want[i] {
				t.Errorf("%v: %v: got %v, want %v", tc.targets, rel, got, tc.want[i])
			}
		}
	}
	ts, _ := permissions.ParseSignalTargets("self")
	if ts.Matches(permissions.SignalRequest{Target: "bogus"}) {
		t.Error("an unknown relationship must not match")
	}
}

func TestParseSignalTargets(t *testing.T) {
	ts, err := permissions.ParseSignalTargets("self", "self", "others")
	if err != nil || !slices.Equal(ts, permissions.SignalTargets{"self", "others"}) {
		t.Errorf("got %v, %v", ts, err)
	}
	if got := ts.String(); got != "self, others" {
		t.Errorf("got %q", got)
	}
	if !ts.Includes(permissions.SignalOthers) || ts.Includes(permissions.SignalAny) {
		t.Errorf("Includes: %v", ts)
	}
	none, err := permissions.ParseSignalTargets("none")
	if err != nil || len(none) != 0 || none.String() != "none" {
		t.Errorf("none: %v, %v", none, err)
	}
	for _, in := range [][]string{nil, {""}, {"all"}, {"none", "self"}, {"Self"}} {
		if _, err := permissions.ParseSignalTargets(in...); !errors.Is(err, permissions.ErrInvalidSignalTarget) {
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
