// Copyright 2026 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

// Package cmdperm runs cmdrunner commands under a permissions.Policy. It
// provides a cmdrunner.ProcessStarter and a cmdrunner.Checker that allow or
// refuse a command by its argv, and that give it the environment that the
// policy's filters produce.
//
// The argv that is matched is the one that will be run, after the Chain's
// prefix and expansion and after any Shell is applied, with argv[0] resolved
// to the absolute path of the program, so that a rule applies however the
// command names it and patterns are written for paths, such as '^\S*/rm\b'. A shell script is
// therefore matched as its shell's argv, for example [sh -c "make test"], so a
// policy can control which scripts may run but not what a permitted script
// does: that needs an operating system sandbox, which a ProcessStarter that
// wraps another can add.
package cmdperm

import (
	"context"
	"fmt"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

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

// decide evaluates argv, whose argv[0] must already be the resolved program,
// and returns the decision for an allowed command or an error wrapping
// cmdrunner.ErrDenied.
func (p *Policy) decide(ctx context.Context, argv, env []string) (*permissions.Decision, error) {
	dec, err := p.p.CheckAction(ctx, argv, env)
	if err != nil {
		return nil, err
	}
	if !dec.Allowed() {
		return nil, fmt.Errorf("%w: %s", cmdrunner.ErrDenied, dec.Reason())
	}
	return dec, nil
}

// Check implements cmdrunner.Checker. It resolves argv[0] to the program that
// would run, with exec.LookPath, so that a rule written for a program applies
// however the command names it; a command that cannot be resolved is refused.
func (p *Policy) Check(ctx context.Context, argv, env []string) (bool, string) {
	resolved, err := permissions.ParseCommandLine(argv)
	if err != nil {
		return false, err.Error()
	}
	if _, err := p.decide(ctx, resolved, env); err != nil {
		return false, strings.TrimPrefix(err.Error(), cmdrunner.ErrDenied.Error()+": ")
	}
	return true, ""
}

// Starter returns a cmdrunner.ProcessStarter that refuses, with an error
// wrapping cmdrunner.ErrDenied, any command that the policy does not allow.
// The policy is matched against cmd.Path, the program that will run, rather
// than the name that cmd.Args gives it. For a permitted command it sets
// cmd.Args and cmd.Env from the policy's decision, with cmd.Env being filtered
// as the policy specifies, and then calls next, or cmd.Start if next is nil.
func (p *Policy) Starter(next cmdrunner.ProcessStarter) cmdrunner.ProcessStarter {
	return cmdrunner.ProcessStarterFunc(func(ctx context.Context, cmd *exec.Cmd) (func(), error) {
		if cmd.Err != nil {
			return nil, cmd.Err
		}
		path, err := filepath.Abs(cmd.Path)
		if err != nil {
			return nil, err
		}
		argv := slices.Clone(cmd.Args)
		if len(argv) == 0 {
			argv = []string{path}
		}
		name := argv[0]
		argv[0] = path
		dec, err := p.decide(ctx, argv, cmd.Env)
		if err != nil {
			return nil, err
		}
		argv, env := dec.Argv(), dec.Env()
		cmd.Env = env
		if argv[0] != path {
			cmd.Path = argv[0]
		} else {
			argv[0] = name
		}
		cmd.Args = argv
		if next == nil {
			return nil, cmd.Start()
		}
		return next.Start(ctx, cmd)
	})
}
