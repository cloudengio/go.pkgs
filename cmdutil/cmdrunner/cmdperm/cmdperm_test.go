// Copyright 2026 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

package cmdperm_test

import (
	"context"
	"errors"
	"os/exec"
	"slices"
	"strings"
	"testing"

	"cloudeng.io/cmdutil/cmdrunner"
	"cloudeng.io/cmdutil/cmdrunner/cmdperm"
	"cloudeng.io/cmdutil/permissions"
)

const spec = `
permissions:
  clean:
    - env_new()
    - env_allow('^PATH$')
    - env_set('MODE=sandboxed')
deny:
  - name: no-rm
    match: '^rm\b'
allow:
  - name: echo
    match: '^echo\b'
    permissions:
      - use('clean')
  - name: make
    match: '^sh -c make( .*)?$'
    permissions:
      - use('clean')
`

func compile(t *testing.T) *cmdperm.Policy {
	t.Helper()
	cfg, err := permissions.ParseYAML([]byte(spec))
	if err != nil {
		t.Fatal(err)
	}
	pol, err := cfg.Compile(t.Context(), permissions.DefaultRegistry(), permissions.UnsupportedFuncs())
	if err != nil {
		t.Fatal(err)
	}
	return cmdperm.New(pol)
}

func TestStarter(t *testing.T) {
	p := compile(t)
	var env []string
	spy := cmdrunner.ProcessStarterFunc(func(_ context.Context, cmd *exec.Cmd) (func(), error) {
		env = cmd.Env
		return nil, cmd.Start()
	})
	r := cmdrunner.NewProcessRunner(cmdrunner.WithProcessStarter(p.Starter(spy)))
	c := cmdrunner.New(cmdrunner.WithExecutor(r), cmdrunner.WithEnv("SECRET=x")).
		Run(t.Context(), "echo", "hi")
	if err := c.Err(); err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(c.Results().Last().Output()) != "hi" {
		t.Errorf("output %q", c.Results().Last().Output())
	}
	if slices.ContainsFunc(env, func(e string) bool { return strings.HasPrefix(e, "SECRET=") }) ||
		!slices.Contains(env, "MODE=sandboxed") {
		t.Errorf("environment was not filtered: %v", env)
	}
}

func TestDenied(t *testing.T) {
	p := compile(t)
	r := cmdrunner.NewProcessRunner(cmdrunner.WithProcessStarter(p.Starter(nil)))
	for _, name := range []string{"rm", "ls"} {
		_, err := r.Exec(t.Context(), cmdrunner.Spec{Name: name, Args: []string{"-rf", "/nonexistent"}})
		if !errors.Is(err, cmdrunner.ErrDenied) {
			t.Errorf("%v: got %v, want ErrDenied", name, err)
		}
	}
}

func TestShellScripts(t *testing.T) {
	p := compile(t)
	for script, allowed := range map[string]bool{"make": true, "make test": true, "rm -rf /": false} {
		ok, reason := p.Check(t.Context(), cmdrunner.Sh.Argv(script), nil)
		if ok != allowed {
			t.Errorf("%q: allowed %v (%v), want %v", script, ok, reason, allowed)
		}
	}
}

func TestDryRunWithPolicy(t *testing.T) {
	p := compile(t)
	dry := cmdrunner.NewDryRunExecutor(nil, cmdrunner.WithChecker(p))
	if _, err := dry.Exec(t.Context(), cmdrunner.Spec{Name: "echo"}); err != nil {
		t.Error(err)
	}
	_, err := dry.Exec(t.Context(), cmdrunner.Spec{Name: "rm"})
	if !errors.Is(err, cmdrunner.ErrDenied) || !strings.Contains(err.Error(), "no-rm") {
		t.Errorf("got %v", err)
	}
}
