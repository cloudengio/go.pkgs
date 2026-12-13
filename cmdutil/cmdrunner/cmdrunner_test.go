// Copyright 2026 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

package cmdrunner_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"text/template"

	"cloudeng.io/cmdutil/cmdrunner"
	"cloudeng.io/cmdutil/cmdrunner/cmdrunnertest"
)

func TestChainMonadAndShortCircuit(t *testing.T) {
	ctx := t.Context()
	fake := cmdrunnertest.NewFake(t).
		Expect("step1 a", "out1\n", nil).
		Expect("step2", "", errors.New("boom")).
		Expect("step3", "unreachable", nil)

	var out bytes.Buffer
	c := cmdrunner.New(
		cmdrunner.WithExecutor(fake),
		cmdrunner.WithVerbose(true),
		cmdrunner.WithOutput(&out),
	)

	var thenCalled, doCalled bool
	c.Run(ctx, "step1", "a").
		Then(ctx, func(_ context.Context, _ *cmdrunner.Chain, prev cmdrunner.Result) {
			thenCalled = true
			if got, want := prev.Output(), "out1\n"; got != want {
				t.Errorf("prev.Output() = %q, want %q", got, want)
			}
		}).
		Run(ctx, "step2").
		Run(ctx, "step3").
		Do(ctx, func(_ context.Context, _ cmdrunner.Result) error {
			doCalled = true
			return nil
		})

	if !thenCalled {
		t.Fatal("expected Then to be called before failure")
	}
	if doCalled {
		t.Fatal("expected Do to be skipped after failure")
	}
	if c.Err() == nil || !strings.Contains(c.Err().Error(), "boom") {
		t.Fatalf("unexpected Err(): %v", c.Err())
	}
	if fake.Ran("step3") {
		t.Fatal("step3 should not have been executed after step2 failed")
	}
	if got := len(c.Results()); got != 2 {
		t.Fatalf("len(Results()) = %d, want 2", got)
	}
	if !strings.Contains(out.String(), "step: 1: step2") || !strings.Contains(out.String(), "step: 1: failed: boom") {
		t.Errorf("expected failing step to be logged in verbose output, got:\n%s", out.String())
	}
	fake.AssertNoUnexpected()
}

func TestPipeWhenInDirOnError(t *testing.T) {
	ctx := t.Context()
	fake := cmdrunnertest.NewFake(t).
		Expect("git diff", "diff-bytes", nil).
		Expect("summarize", "summary", nil).
		Expect("optional", "ok", nil).
		Expect("fail-cmd", "", errors.New("bad"))

	c := cmdrunner.New(
		cmdrunner.WithExecutor(fake),
		cmdrunner.WithDir("/root"),
	)

	c.Run(ctx, "git", "diff").
		Pipe(ctx, "summarize").
		When(false, func(c *cmdrunner.Chain) {
			c.Run(ctx, "never")
		}).
		InDir("/sub", func(c *cmdrunner.Chain) {
			c.When(true, func(c *cmdrunner.Chain) {
				c.Run(ctx, "optional")
			})
		}).
		Run(ctx, "fail-cmd").
		OnError(func(res cmdrunner.Result) error {
			return fmt.Errorf("wrapped(%s): %w", res.CommandLine(), res.Err)
		})

	if c.Err() == nil || !strings.Contains(c.Err().Error(), "wrapped(fail-cmd): bad") {
		t.Fatalf("unexpected OnError result: %v", c.Err())
	}
	if got := string(fake.StdinFor("summarize")); got != "diff-bytes" {
		t.Errorf("Pipe stdin = %q, want %q", got, "diff-bytes")
	}
	if got := fake.DirFor("git diff"); got != "/root" {
		t.Errorf("git diff dir = %q, want /root", got)
	}
	if got := fake.DirFor("optional"); got != "/sub" {
		t.Errorf("optional dir = %q, want /sub", got)
	}
	if fake.Ran("never") {
		t.Fatal("When(false) should not have run")
	}
}

func TestShellAndDryRun(t *testing.T) {
	ctx := t.Context()
	var announced []string
	dry := cmdrunner.NewDryRunExecutor(func(spec cmdrunner.Spec) {
		announced = append(announced, cmdrunner.FormatCommandLine(spec.Name, spec.Args...))
	})

	cmdrunner.New(cmdrunner.WithExecutor(dry)).
		Run(ctx, "echo", "hello world").
		Shell(ctx, "gofmt -l .", cmdrunner.WithSpecDir("/repo"))

	if len(announced) != 2 {
		t.Fatalf("announced = %v, want 2 entries", announced)
	}
	if announced[0] != `echo "hello world"` {
		t.Errorf("announced[0] = %q", announced[0])
	}
	if announced[1] != "gofmt -l ." {
		t.Errorf("announced[1] = %q", announced[1])
	}
}

func TestProcessRunnerRealCommands(t *testing.T) {
	ctx := t.Context()
	tmpDir := t.TempDir()

	var liveOut bytes.Buffer
	c := cmdrunner.New(
		cmdrunner.WithDir(tmpDir),
		cmdrunner.WithEnv("CMDRUNNER_TEST=hello"),
		cmdrunner.WithStdout(&liveOut),
		cmdrunner.WithTiming(true),
		cmdrunner.WithOutput(&bytes.Buffer{}),
	)

	c.Shell(ctx, `printf "%s" "$CMDRUNNER_TEST"`).
		Pipe(ctx, "tr", "a-z", "A-Z")

	if err := c.Err(); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got, want := c.Last().Output(), "HELLO"; got != want {
		t.Errorf("Last().Output() = %q, want %q", got, want)
	}
	if !strings.Contains(liveOut.String(), "HELLO") {
		t.Errorf("expected liveOut to contain HELLO, got %q", liveOut.String())
	}
}

func TestProcessRunnerStderrInError(t *testing.T) {
	ctx := t.Context()
	res, err := cmdrunner.NewProcessRunner().Exec(ctx, cmdrunner.Spec{
		Name: "sh",
		Args: []string{"-c", "echo bad-err >&2; exit 2"},
	})
	if err == nil {
		t.Fatal("expected error")
	}
	if !strings.Contains(err.Error(), "bad-err") {
		t.Errorf("expected stderr in error, got: %v", err)
	}
	if got := strings.TrimSpace(string(res.Stderr)); got != "bad-err" {
		t.Errorf("res.Stderr = %q, want %q", got, "bad-err")
	}
}

func TestExpander(t *testing.T) {
	ctx := t.Context()
	t.Setenv("os_env_var", "something")

	exp := cmdrunner.NewExpander("test",
		cmdrunner.WithExpandMapping(func(k string) string {
			switch k {
			case "MINE":
				return "YOURS"
			case "MY_VAR":
				return "ENV_VAR"
			default:
				return os.Getenv(k)
			}
		}),
		cmdrunner.WithTemplateVars(struct {
			A string
			B int
			V string
		}{A: "A", B: 42, V: "${MY_VAR}"}),
		cmdrunner.WithTemplateFuncs(template.FuncMap{
			"add": func(a, b int) int { return a + b },
		}),
	)

	fake := cmdrunnertest.NewFake(t).
		Expect(`go run helper.go world A 42 43 "YOURS something" ENV_VAR`, "ok", nil)

	c := cmdrunner.New(
		cmdrunner.WithExecutor(fake),
		cmdrunner.WithPrefix("go", "run"),
		cmdrunner.WithExpander(exp),
	).Run(ctx, "helper.go", "world", "{{.A}}", "{{.B}}", "{{add .B 1}}", "${MINE} ${os_env_var}", "{{.V}}")

	if err := c.Err(); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	fake.AssertNoUnexpected()
}

func TestForEachDirConcurrent(t *testing.T) {
	ctx := t.Context()
	dirs := []string{
		filepath.Join("mod", "a"),
		filepath.Join("mod", "b"),
		filepath.Join("mod", "c"),
	}

	var mu sync.Mutex
	seen := map[string]bool{}
	exec := cmdrunner.ExecutorFunc(func(_ context.Context, spec cmdrunner.Spec) (cmdrunner.Result, error) {
		mu.Lock()
		seen[spec.Dir] = true
		mu.Unlock()
		return cmdrunner.Result{Spec: spec, Stdout: []byte(spec.Dir + "\n")}, nil
	})

	var out bytes.Buffer
	c := cmdrunner.New(
		cmdrunner.WithExecutor(exec),
		cmdrunner.WithVerbose(true),
		cmdrunner.WithOutput(&out),
	).ForEachDir(dirs, true, func(c *cmdrunner.Chain, _ string) {
		c.Run(ctx, "go", "test", "./...")
	})

	if err := c.Err(); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(seen) != len(dirs) {
		t.Fatalf("seen = %v, want all %d dirs", seen, len(dirs))
	}
	if got := len(c.Results()); got != len(dirs) {
		t.Fatalf("len(Results()) = %d, want %d", got, len(dirs))
	}
}

func TestContextWithDir(t *testing.T) {
	ctx := cmdrunner.ContextWithDir(t.Context(), "/tmp/work")
	if got := cmdrunner.DirFromContext(ctx); got != "/tmp/work" {
		t.Errorf("DirFromContext = %q, want /tmp/work", got)
	}
}
