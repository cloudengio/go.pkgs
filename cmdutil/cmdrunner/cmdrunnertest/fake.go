// Copyright 2026 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

// Package cmdrunnertest provides a scripted fake cmdrunner.Executor for tests.
package cmdrunnertest

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"testing"

	"cloudeng.io/cmdutil/cmdrunner"
)

// FakeResult is a scripted response for a command in Fake.
type FakeResult struct {
	Stdout string
	Stderr string
	Err    error
}

// Fake is a thread-safe scripted cmdrunner.Executor for testing command chains
// without spawning OS processes.
type Fake struct {
	tb      testing.TB
	mu      sync.Mutex
	script  map[string]FakeResult
	queue   map[string][]FakeResult
	prefix  map[string]FakeResult
	calls   []cmdrunner.Spec
	unknown []string
}

// NewFake creates a new Fake executor.
func NewFake(tb testing.TB) *Fake {
	return &Fake{
		tb:     tb,
		script: map[string]FakeResult{},
		queue:  map[string][]FakeResult{},
		prefix: map[string]FakeResult{},
	}
}

// Expect scripts an exact command line (as rendered by cmdrunner.FormatCommandLine).
func (f *Fake) Expect(cmdLine, stdout string, err error) *Fake {
	return f.ExpectResult(cmdLine, FakeResult{Stdout: stdout, Err: err})
}

// ExpectResult is like Expect but scripts stderr as well.
func (f *Fake) ExpectResult(cmdLine string, result FakeResult) *Fake {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.script[cmdLine] = result
	return f
}

// ExpectSeq scripts successive responses for one command line, consumed in
// FIFO order before falling back to Expect.
func (f *Fake) ExpectSeq(cmdLine string, results ...FakeResult) *Fake {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.queue[cmdLine] = append(f.queue[cmdLine], results...)
	return f
}

// ExpectPrefix scripts any command line starting with prefix. If several
// prefixes match a command line, the longest wins.
func (f *Fake) ExpectPrefix(prefix, stdout string, err error) *Fake {
	return f.ExpectPrefixResult(prefix, FakeResult{Stdout: stdout, Err: err})
}

// ExpectPrefixResult is like ExpectPrefix but scripts stderr as well.
func (f *Fake) ExpectPrefixResult(prefix string, result FakeResult) *Fake {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.prefix[prefix] = result
	return f
}

// Exec implements cmdrunner.Executor.
func (f *Fake) Exec(_ context.Context, spec cmdrunner.Spec) (cmdrunner.Result, error) {
	cmdLine := commandLineFor(spec)

	f.mu.Lock()
	// Defensive copy of slices in Spec before recording.
	recorded := spec
	recorded.Args = append([]string(nil), spec.Args...)
	recorded.Env = append([]string(nil), spec.Env...)
	recorded.Stdin = append([]byte(nil), spec.Stdin...)
	f.calls = append(f.calls, recorded)

	var (
		fr    FakeResult
		found bool
	)
	if q := f.queue[cmdLine]; len(q) > 0 {
		fr = q[0]
		f.queue[cmdLine] = q[1:]
		found = true
	} else if r, ok := f.script[cmdLine]; ok {
		fr = r
		found = true
	} else {
		longest := -1
		for p, r := range f.prefix {
			if strings.HasPrefix(cmdLine, p) && len(p) > longest {
				fr, found, longest = r, true, len(p)
			}
		}
	}
	if !found {
		f.unknown = append(f.unknown, cmdLine)
	}
	f.mu.Unlock()

	if !found {
		err := fmt.Errorf("cmdrunnertest.Fake: no result scripted for %s", cmdLine)
		return cmdrunner.Result{Spec: spec, Err: err}, err
	}

	if len(fr.Stdout) > 0 && spec.Stdout != nil {
		_, _ = spec.Stdout.Write([]byte(fr.Stdout))
	}
	if len(fr.Stderr) > 0 && spec.Stderr != nil {
		_, _ = spec.Stderr.Write([]byte(fr.Stderr))
	}

	res := cmdrunner.Result{
		Spec:   spec,
		Stdout: []byte(fr.Stdout),
		Stderr: []byte(fr.Stderr),
		Err:    fr.Err,
	}
	return res, fr.Err
}

// Calls returns a copy of all recorded Specs in call order.
func (f *Fake) Calls() []cmdrunner.Spec {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]cmdrunner.Spec, len(f.calls))
	copy(out, f.calls)
	return out
}

// Ran reports whether an exact command line was executed.
func (f *Fake) Ran(cmdLine string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, c := range f.calls {
		if commandLineFor(c) == cmdLine {
			return true
		}
	}
	return false
}

// RanPrefix reports whether any executed command line starts with prefix.
func (f *Fake) RanPrefix(prefix string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, c := range f.calls {
		if strings.HasPrefix(commandLineFor(c), prefix) {
			return true
		}
	}
	return false
}

// StdinFor returns the Stdin of the first call matching prefix.
func (f *Fake) StdinFor(prefix string) []byte {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, c := range f.calls {
		if strings.HasPrefix(commandLineFor(c), prefix) {
			return c.Stdin
		}
	}
	return nil
}

// EnvFor returns the Env of the first call matching prefix.
func (f *Fake) EnvFor(prefix string) []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, c := range f.calls {
		if strings.HasPrefix(commandLineFor(c), prefix) {
			return c.Env
		}
	}
	return nil
}

// DirFor returns the Dir of the first call matching prefix.
func (f *Fake) DirFor(prefix string) string {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, c := range f.calls {
		if strings.HasPrefix(commandLineFor(c), prefix) {
			return c.Dir
		}
	}
	return ""
}

// AssertNoUnexpected fails the test if any unscripted command was executed.
func (f *Fake) AssertNoUnexpected() {
	f.tb.Helper()
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.unknown) > 0 {
		f.tb.Fatalf("unexpected commands executed:\n  %s", strings.Join(f.unknown, "\n  "))
	}
}

func commandLineFor(spec cmdrunner.Spec) string {
	return spec.CommandLine()
}
