// Copyright 2026 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

package permissions

import (
	"context"
	"testing"
)

type ksPerm struct{}

func (*ksPerm) Kind() string { return KindAction }
func (*ksPerm) Match(_ context.Context, req Request) (bool, string, error) {
	if _, ok := req.(ActionRequest); ok {
		return true, "ok", nil
	}
	return false, "", nil
}

func assertKilledDecision(t *testing.T, dec *Decision) {
	t.Helper()
	if !dec.Expired() {
		t.Error("expected dec.Expired() == true after KillSwitch")
	}
	if dec.Allowed() {
		t.Error("expected dec.Allowed() == false after KillSwitch")
	}
	if dec.Action() != "" {
		t.Errorf("expected dec.Action() == \"\", got %q", dec.Action())
	}
	if dec.Argv() != nil {
		t.Errorf("expected dec.Argv() == nil, got %v", dec.Argv())
	}
	if dec.Env() != nil {
		t.Errorf("expected dec.Env() == nil, got %v", dec.Env())
	}
	if dec.Allow() != nil {
		t.Errorf("expected dec.Allow() == nil, got %v", dec.Allow())
	}
	if dec.Deny() != nil {
		t.Errorf("expected dec.Deny() == nil, got %v", dec.Deny())
	}
	if got := dec.Reason(); got != "permissions disabled by kill switch" {
		t.Errorf("expected kill switch reason, got %q", got)
	}
	if got := AllowOf[*ksPerm](dec); got != nil {
		t.Errorf("expected AllowOf == nil, got %v", got)
	}
	if ok, reason, err := dec.Permits(t.Context(), ActionRequest{Argv: []string{"echo"}}); err != nil || ok || reason != "permissions disabled by kill switch" {
		t.Errorf("expected Permits denied after KillSwitch, got ok=%v reason=%q err=%v", ok, reason, err)
	}
}

func TestKillSwitch(t *testing.T) {
	t.Cleanup(func() {
		grantsEnabled.Store(true)
	})

	ctx := t.Context()
	cfg, err := ParseYAML([]byte(`
allow:
  - name: ls-action
    match: '^ls$'
    permissions:
      - env_new()
      - env_allow('^PATH$')
      - env_set('FOO=bar')
      - ks_allow()
`))
	if err != nil {
		t.Fatal(err)
	}
	reg := &Registry{}
	Register(reg, "ks_allow", func(context.Context, ...any) (*ksPerm, error) {
		return &ksPerm{}, nil
	})
	pol, err := cfg.Compile(ctx, reg, UnsupportedFuncs())
	if err != nil {
		t.Fatal(err)
	}

	if KillSwitchActive() {
		t.Fatal("expected KillSwitchActive() == false before KillSwitch()")
	}

	dec, err := pol.CheckAction(ctx, []string{"ls"}, []string{"PATH=/bin"})
	if err != nil {
		t.Fatal(err)
	}
	if !dec.Allowed() || dec.Action() != "ls-action" || len(dec.Allow()) == 0 || len(dec.Env()) == 0 {
		t.Fatalf("expected allowed decision before KillSwitch, got allowed=%v action=%q allow=%d env=%v",
			dec.Allowed(), dec.Action(), len(dec.Allow()), dec.Env())
	}
	if ok, _, err := dec.Permits(ctx, ActionRequest{Argv: []string{"echo"}}); err != nil || !ok {
		t.Fatalf("expected action permitted before KillSwitch, got %v, %v", ok, err)
	}

	KillSwitch()

	if !KillSwitchActive() {
		t.Fatal("expected KillSwitchActive() == true after KillSwitch()")
	}

	assertKilledDecision(t, dec)

	after, err := pol.CheckAction(ctx, []string{"ls"}, []string{"PATH=/bin"})
	if err != nil {
		t.Fatal(err)
	}
	assertKilledDecision(t, after)
}
