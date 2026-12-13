// Copyright 2026 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

package cmdrunner_test

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"runtime"
	"slices"
	"strings"
	"testing"

	"cloudeng.io/cmdutil/cmdrunner"
)

func TestShells(t *testing.T) {
	for _, tc := range []struct {
		sh   cmdrunner.Shell
		want []string
	}{
		{cmdrunner.Sh, []string{"sh", "-c", "a b"}},
		{cmdrunner.CmdExe, []string{"cmd.exe", "/C", "a b"}},
		{cmdrunner.PowerShell, []string{"powershell.exe", "-NoProfile", "-NonInteractive", "-Command", "a b"}},
		{cmdrunner.ShellPath("bash", "-euo", "pipefail", "-c"), []string{"bash", "-euo", "pipefail", "-c", "a b"}},
		{cmdrunner.ShellFunc(func(s string) []string { return []string{"x", s} }), []string{"x", "a b"}},
	} {
		if got := tc.sh.Argv("a b"); !slices.Equal(got, tc.want) {
			t.Errorf("got %q, want %q", got, tc.want)
		}
	}
	want := cmdrunner.Sh
	if runtime.GOOS == "windows" {
		want = cmdrunner.PowerShell
	}
	if got := cmdrunner.DefaultShell().Argv("x"); !slices.Equal(got, want.Argv("x")) {
		t.Errorf("default shell: got %q", got)
	}
}

func TestProcessRunnerShellOverride(t *testing.T) {
	var got []string
	sh := cmdrunner.ShellFunc(func(s string) []string { return []string{"echo", "ran:" + s} })
	starter := cmdrunner.ProcessStarterFunc(func(_ context.Context, cmd *exec.Cmd) (func(), error) {
		got = cmd.Args
		return nil, cmd.Start()
	})
	r := cmdrunner.NewProcessRunner(cmdrunner.WithShell(sh), cmdrunner.WithProcessStarter(starter))
	res, err := r.Exec(t.Context(), cmdrunner.Spec{Name: "script", Shell: true})
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"echo", "ran:script"}; !slices.Equal(got, want) || !slices.Equal(res.Argv, want) {
		t.Errorf("starter saw %q, result %q, want %q", got, res.Argv, want)
	}
	if strings.TrimSpace(res.Output()) != "ran:script" {
		t.Errorf("output %q", res.Output())
	}
}

func TestProcessStarterRewrites(t *testing.T) {
	var sawEnv []string
	starter := cmdrunner.ProcessStarterFunc(func(_ context.Context, cmd *exec.Cmd) (func(), error) {
		sawEnv = cmd.Env
		cmd.Args = []string{"echo", "rewritten"}
		cmd.Path, _ = exec.LookPath("echo")
		return nil, cmd.Start()
	})
	r := cmdrunner.NewProcessRunner(cmdrunner.WithProcessStarter(starter))
	res, err := r.Exec(t.Context(), cmdrunner.Spec{Name: "echo", Args: []string{"orig"}, Env: []string{"K=V"}})
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(res.Output()) != "rewritten" {
		t.Errorf("output %q", res.Output())
	}
	if !slices.Contains(sawEnv, "K=V") || len(sawEnv) < 2 {
		t.Errorf("starter did not get the full environment: %v", sawEnv)
	}
}

func TestProcessStarterDenied(t *testing.T) {
	starter := cmdrunner.ProcessStarterFunc(func(context.Context, *exec.Cmd) (func(), error) {
		return nil, fmt.Errorf("%w: nope", cmdrunner.ErrDenied)
	})
	r := cmdrunner.NewProcessRunner(cmdrunner.WithProcessStarter(starter))
	c := cmdrunner.New(cmdrunner.WithExecutor(r)).
		Run(t.Context(), "echo", "x").
		Run(t.Context(), "echo", "never")
	if !errors.Is(c.Err(), cmdrunner.ErrDenied) {
		t.Fatalf("got %v, want ErrDenied", c.Err())
	}
	if n := len(c.Results()); n != 1 {
		t.Errorf("got %v results, want 1", n)
	}
}

type denyNamed string

func (d denyNamed) Check(_ context.Context, argv, _ []string) (bool, string) {
	if argv[0] == string(d) {
		return false, "named " + string(d)
	}
	return true, ""
}

func TestDryRunChecker(t *testing.T) {
	var seen []string
	dry := cmdrunner.NewDryRunExecutor(func(s cmdrunner.Spec) { seen = append(seen, s.CommandLine()) },
		cmdrunner.WithChecker(denyNamed("rm")), cmdrunner.WithDryRunShell(cmdrunner.ShellPath("zsh", "-c")))
	c := cmdrunner.New(cmdrunner.WithExecutor(dry)).
		Run(t.Context(), "ls").
		Run(t.Context(), "rm", "-rf", "/").
		Run(t.Context(), "ls")
	if !errors.Is(c.Err(), cmdrunner.ErrDenied) || !strings.Contains(c.Err().Error(), "named rm") {
		t.Errorf("got %v", c.Err())
	}
	if len(seen) != 2 {
		t.Errorf("seen %v", seen)
	}
	res, err := dry.Exec(t.Context(), cmdrunner.Spec{Name: "echo hi", Shell: true})
	if err != nil || !slices.Equal(res.Argv, []string{"zsh", "-c", "echo hi"}) {
		t.Errorf("got %v, %v", res.Argv, err)
	}
}

func TestProcessStarterFinish(t *testing.T) {
	finished := 0
	starter := cmdrunner.ProcessStarterFunc(func(_ context.Context, cmd *exec.Cmd) (func(), error) {
		return func() { finished++ }, cmd.Start()
	})
	r := cmdrunner.NewProcessRunner(cmdrunner.WithProcessStarter(starter))
	if _, err := r.Exec(t.Context(), cmdrunner.Spec{Name: "echo"}); err != nil {
		t.Fatal(err)
	}
	if _, err := r.Exec(t.Context(), cmdrunner.Spec{Name: "sh", Args: []string{"-c", "exit 3"}}); err == nil {
		t.Fatal("expected an error")
	}
	if finished != 2 {
		t.Errorf("finish called %v times, want 2", finished)
	}
}

func TestShellReturningNothing(t *testing.T) {
	r := cmdrunner.NewProcessRunner(cmdrunner.WithShell(cmdrunner.ShellFunc(func(string) []string { return nil })))
	if _, err := r.Exec(t.Context(), cmdrunner.Spec{Name: "x", Shell: true}); err == nil {
		t.Error("expected an error")
	}
	dry := cmdrunner.NewDryRunExecutor(nil, cmdrunner.WithDryRunShell(cmdrunner.ShellFunc(func(string) []string { return nil })))
	if _, err := dry.Exec(t.Context(), cmdrunner.Spec{Name: "x", Shell: true}); err != nil {
		t.Error(err)
	}
}

func TestProcessStarterFinishOnError(t *testing.T) {
	finished := 0
	starter := cmdrunner.ProcessStarterFunc(func(context.Context, *exec.Cmd) (func(), error) {
		return func() { finished++ }, cmdrunner.ErrDenied
	})
	r := cmdrunner.NewProcessRunner(cmdrunner.WithProcessStarter(starter))
	if _, err := r.Exec(t.Context(), cmdrunner.Spec{Name: "echo"}); !errors.Is(err, cmdrunner.ErrDenied) {
		t.Errorf("got %v", err)
	}
	if finished != 1 {
		t.Errorf("finish called %v times, want 1", finished)
	}
}
