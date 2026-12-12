// Copyright 2026 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

// Package cmdperm runs cmdrunner commands under a permissions.Policy. It
// provides a cmdrunner.ProcessStarter and a cmdrunner.Checker that allow or
// refuse a command by its argv, and that give it the environment that the
// policy's filters produce.
//
// The argv that is matched is the one that will be run, after the Chain's
// prefix and expansion and after any Shell is applied. A shell script is
// therefore matched as its shell's argv, for example [sh -c "make test"], so a
// policy can control which scripts may run but not what a permitted script
// does: that needs an operating system sandbox, which a ProcessStarter that
// wraps another can add.
package cmdperm

import (
	"context"
	"fmt"
	"os/exec"

	"cloudeng.io/cmdutil/cmdrunner"
	"cloudeng.io/cmdutil/permissions"
)

// Policy evaluates commands against a permissions.Policy. It implements
// cmdrunner.Checker.
type Policy struct {
	p *permissions.Policy
}

// New returns a Policy that evaluates commands against p.
func New(p *permissions.Policy) *Policy {
	return &Policy{p: p}
}

// Check implements cmdrunner.Checker.
func (p *Policy) Check(ctx context.Context, argv, env []string) (bool, string) {
	dec, err := p.p.CheckAction(ctx, argv, env)
	if err != nil {
		return false, err.Error()
	}
	if !dec.Allowed() {
		return false, dec.Reason()
	}
	return true, ""
}

// Starter returns a cmdrunner.ProcessStarter that refuses, with an error
// wrapping cmdrunner.ErrDenied, any command that the policy does not allow.
// For a permitted command it sets cmd.Args and cmd.Env from the policy's
// decision, with cmd.Env being filtered as the policy specifies, and then
// calls next, or cmd.Start if next is nil.
func (p *Policy) Starter(next cmdrunner.ProcessStarter) cmdrunner.ProcessStarter {
	return cmdrunner.ProcessStarterFunc(func(ctx context.Context, cmd *exec.Cmd) (func(), error) {
		dec, err := p.p.CheckAction(ctx, cmd.Args, cmd.Env)
		if err != nil {
			return nil, err
		}
		if !dec.Allowed() {
			return nil, fmt.Errorf("%w: %s", cmdrunner.ErrDenied, dec.Reason())
		}
		cmd.Args, cmd.Env = dec.Argv(), dec.Env()
		if next == nil {
			return nil, cmd.Start()
		}
		return next.Start(ctx, cmd)
	})
}
