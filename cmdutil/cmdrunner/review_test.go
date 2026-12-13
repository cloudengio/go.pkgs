// Copyright 2026 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

package cmdrunner_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"cloudeng.io/cmdutil/cmdrunner"
	"cloudeng.io/cmdutil/cmdrunner/cmdrunnertest"
)

func TestExpanderEscapeAndShell(t *testing.T) {
	ctx := t.Context()
	exp := cmdrunner.NewExpander("t", cmdrunner.WithExpandMapping(func(k string) string {
		if k == "HOME_DIR" {
			return "/home/x"
		}
		return ""
	}))
	got, err := exp.Expand("cost $$5 $$$$ ${HOME_DIR}")
	if err != nil || len(got) != 1 || got[0] != "cost $5 $$ /home/x" {
		t.Fatalf("Expand: %q, %v", got, err)
	}
	got, err = exp.ExpandTemplate("$f {{ \"x\" }}")
	if err != nil || got[0] != "$f x" {
		t.Fatalf("ExpandTemplate: %q, %v", got, err)
	}

	var specs []cmdrunner.Spec
	rec := cmdrunner.ExecutorFunc(func(_ context.Context, s cmdrunner.Spec) (cmdrunner.Result, error) {
		specs = append(specs, s)
		return cmdrunner.Result{Spec: s}, nil
	})
	const script = `for f in a b; do echo "$f"; done`
	c := cmdrunner.New(cmdrunner.WithExecutor(rec), cmdrunner.WithExpander(exp)).
		Shell(ctx, script).
		Run(ctx, "echo", "cost: $$5")
	if err := c.Err(); err != nil {
		t.Fatal(err)
	}
	if specs[0].Name != script {
		t.Errorf("shell script was altered: %q", specs[0].Name)
	}
	if specs[1].Args[0] != "cost: $5" {
		t.Errorf("argument = %q", specs[1].Args[0])
	}
}

func TestProcessRunnerShell(t *testing.T) {
	ctx := t.Context()
	res := cmdrunner.New().Shell(ctx, `for f in a b; do echo "$f"; done`).Last()
	if res.Err != nil || res.Output() != "a\nb\n" {
		t.Errorf("%q, %v", res.Output(), res.Err)
	}
}

func TestProcessRunnerCancelWithBackgroundChild(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 200*time.Millisecond)
	defer cancel()
	start := time.Now()
	c := cmdrunner.New(cmdrunner.WithExecutor(
		cmdrunner.NewProcessRunner(cmdrunner.WithWaitDelay(100*time.Millisecond)))).
		Shell(ctx, "sleep 3 & sleep 3")
	if c.Err() == nil {
		t.Fatal("expected an error")
	}
	if d := time.Since(start); d > 2*time.Second {
		t.Errorf("returned after %v, want shortly after the context was done", d)
	}
}

func TestProcessRunnerErrors(t *testing.T) {
	ctx := t.Context()
	// A shell failure has the same context as a non-shell one.
	err := cmdrunner.New().Shell(ctx, "echo oops >&2; exit 3").Err()
	if err == nil || !strings.Contains(err.Error(), "sh -c") || !strings.Contains(err.Error(), "oops") {
		t.Errorf("shell error: %v", err)
	}
	// A bad directory is reported by the command itself.
	for _, c := range []*cmdrunner.Chain{
		cmdrunner.New(cmdrunner.WithDir("/no/such/dir")).Shell(ctx, "true"),
		cmdrunner.New(cmdrunner.WithDir("/no/such/dir")).Run(ctx, "true"),
	} {
		if c.Err() == nil {
			t.Error("expected an error for a missing directory")
		}
	}
	// The stderr in an error is capped.
	err = cmdrunner.New().Shell(ctx, "head -c 20000 /dev/zero | tr '\\0' x >&2; exit 1").Err()
	if err == nil || len(err.Error()) > 2000 {
		t.Errorf("error length %d, want it capped", len(fmt.Sprint(err)))
	}
}

func TestFormatCommand(t *testing.T) {
	if got, want := cmdrunner.FormatCommand(nil, "cat", "a b"), `cat "a b"`; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	if got, want := cmdrunner.FormatCommand([]byte("x"), "cat"), "cat << 'EOF'\nx\nEOF"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	for _, in := range []string{"EOF\nx", "x\nEOF\ny\n", "EOF\nCMDRUNNER_EOF_1\n"} {
		out := cmdrunner.FormatCommand([]byte(in), "cat")
		lines := strings.Split(out, "\n")
		delim := strings.Trim(strings.TrimPrefix(lines[0], "cat << "), "'")
		if lines[len(lines)-1] != delim {
			t.Errorf("%q: not terminated by %q: %q", in, delim, out)
		}
		for _, l := range lines[1 : len(lines)-1] {
			if l == delim {
				t.Errorf("%q: delimiter %q appears in the input: %q", in, delim, out)
			}
		}
	}
}

func TestDoIsReported(t *testing.T) {
	var out bytes.Buffer
	c := cmdrunner.New(cmdrunner.WithVerbose(true), cmdrunner.WithOutput(&out)).
		Do(t.Context(), func(context.Context, cmdrunner.Result) error { return errors.New("nope") })
	if c.Err() == nil || !strings.Contains(out.String(), "step: 0: do") || !strings.Contains(out.String(), "failed: nope") {
		t.Errorf("err %v, output %q", c.Err(), out.String())
	}
	if got := len(c.Results()); got != 1 {
		t.Errorf("got %d results", got)
	}
}

// peakExecutor fails the directories in failing and records the highest
// number of concurrent calls.
func peakExecutor(peak *atomic.Int32, failing ...string) cmdrunner.Executor {
	var running atomic.Int32
	return cmdrunner.ExecutorFunc(func(_ context.Context, s cmdrunner.Spec) (cmdrunner.Result, error) {
		n := running.Add(1)
		for p := peak.Load(); n > p; p = peak.Load() {
			if peak.CompareAndSwap(p, n) {
				break
			}
		}
		time.Sleep(20 * time.Millisecond)
		running.Add(-1)
		var err error
		if slices.Contains(failing, s.Dir) {
			err = errors.New("failed " + s.Dir)
		}
		return cmdrunner.Result{Spec: s, Err: err}, err
	})
}

func TestForEachDirOrderAndErrors(t *testing.T) {
	ctx := t.Context()
	dirs := []string{"a", "b", "c", "d", "e"}
	for _, concurrent := range []bool{false, true} {
		var peak atomic.Int32
		var mu sync.Mutex
		var ran []string
		c := cmdrunner.New(cmdrunner.WithExecutor(peakExecutor(&peak, "b", "d")), cmdrunner.WithConcurrency(2)).
			ForEachDir(dirs, concurrent, func(c *cmdrunner.Chain, dir string) {
				mu.Lock()
				ran = append(ran, dir)
				mu.Unlock()
				c.Run(ctx, "work").Run(ctx, "not-run-after-failure")
			})
		if len(ran) != len(dirs) {
			t.Errorf("concurrent=%v: ran %v, want every directory", concurrent, ran)
		}
		var got []string
		for _, r := range c.Results() {
			got = append(got, r.Spec.Dir)
		}
		// Two steps in the directories that succeed, one in those that fail.
		if want := "a a b c c d e e"; strings.Join(got, " ") != want {
			t.Errorf("concurrent=%v: results for %v, want %v", concurrent, got, want)
		}
		err := c.Err()
		if err == nil || !strings.Contains(err.Error(), "b: failed b") || !strings.Contains(err.Error(), "d: failed d") {
			t.Errorf("concurrent=%v: err %v", concurrent, err)
		}
		if limit := map[bool]int32{false: 1, true: 2}[concurrent]; peak.Load() > limit {
			t.Errorf("concurrent=%v: peak concurrency %d, want at most %d", concurrent, peak.Load(), limit)
		}
	}
}

func TestForEachDirAfterFailure(t *testing.T) {
	fake := cmdrunnertest.NewFake(t).Expect("x", "", errors.New("bad"))
	c := cmdrunner.New(cmdrunner.WithExecutor(fake)).Run(t.Context(), "x")
	called := false
	c.ForEachDir([]string{"a"}, true, func(*cmdrunner.Chain, string) { called = true })
	if called {
		t.Error("ForEachDir ran after a failure")
	}
}

func TestFakeBehaviour(t *testing.T) {
	ctx := t.Context()
	fake := cmdrunnertest.NewFake(t).
		ExpectPrefix("git", "short", nil).
		ExpectPrefixResult("git push", cmdrunnertest.FakeResult{Stdout: "long", Stderr: "warn"}).
		ExpectResult("exact", cmdrunnertest.FakeResult{Stderr: "e"}).
		ExpectSeq("seq", cmdrunnertest.FakeResult{Stdout: "1"}, cmdrunnertest.FakeResult{Stdout: "2"}).
		Expect("seq", "fallback", nil).
		Expect("envcmd", "", nil)
	for range 20 {
		if got := cmdrunner.New(cmdrunner.WithExecutor(fake)).Run(ctx, "git", "push", "origin").Last(); got.Output() != "long" || string(got.Stderr) != "warn" {
			t.Fatalf("longest prefix not chosen: %q %q", got.Output(), got.Stderr)
		}
	}
	if got := cmdrunner.New(cmdrunner.WithExecutor(fake)).Run(ctx, "git", "status").Last(); got.Output() != "short" {
		t.Errorf("got %q", got.Output())
	}
	if got := cmdrunner.New(cmdrunner.WithExecutor(fake)).Run(ctx, "exact").Last(); string(got.Stderr) != "e" {
		t.Errorf("got %q", got.Stderr)
	}
	var seq []string
	for range 3 {
		seq = append(seq, cmdrunner.New(cmdrunner.WithExecutor(fake)).Run(ctx, "seq").Last().Output())
	}
	if strings.Join(seq, ",") != "1,2,fallback" {
		t.Errorf("got %v", seq)
	}
	c := cmdrunner.New(cmdrunner.WithExecutor(fake), cmdrunner.WithEnv("A=b")).
		Run(ctx, "envcmd")
	if env := fake.EnvFor("envcmd"); len(env) == 0 || env[0] != "A=b" || c.Err() != nil {
		t.Errorf("env %v, err %v", env, c.Err())
	}
	if len(fake.Calls()) == 0 || !fake.RanPrefix("git") {
		t.Error("calls not recorded")
	}
	fake.AssertNoUnexpected()
}
