// Copyright 2026 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

package cmdrunner

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"io"
	"os/exec"
	"strings"
	"time"
)

// Spec describes a single command invocation.
type Spec struct {
	Name   string
	Args   []string
	Dir    string    // overrides Chain/context working directory when non-empty
	Env    []string  // KEY=VALUE entries appended to os.Environ()
	Stdin  []byte    // optional standard input
	Stdout io.Writer // optional live stdout writer (stdout is always captured in Result)
	Stderr io.Writer // optional live stderr writer (stderr is always captured in Result)
	Shell  bool      // if true, runs Name as a shell script via "sh -c"
}

// CommandLine returns a human-readable rendering of the command and its
// arguments, as run by "sh -c" for a shell Spec.
func (s Spec) CommandLine() string {
	if s.Shell {
		return FormatCommandLine("sh", "-c", s.Name)
	}
	return FormatCommandLine(s.Name, s.Args...)
}

// SpecOption configures a Spec.
type SpecOption func(*Spec)

// WithSpecDir sets the working directory for a single command Spec.
func WithSpecDir(dir string) SpecOption {
	return func(s *Spec) { s.Dir = dir }
}

// WithSpecEnv appends KEY=VALUE entries to the environment for a single Spec.
func WithSpecEnv(env ...string) SpecOption {
	return func(s *Spec) { s.Env = append(s.Env, env...) }
}

// WithSpecStdin sets the standard input bytes for a single Spec.
func WithSpecStdin(stdin []byte) SpecOption {
	return func(s *Spec) { s.Stdin = stdin }
}

// WithSpecStdout sets an additional live stdout writer for a single Spec.
func WithSpecStdout(w io.Writer) SpecOption {
	return func(s *Spec) { s.Stdout = w }
}

// WithSpecStderr sets an additional live stderr writer for a single Spec.
func WithSpecStderr(w io.Writer) SpecOption {
	return func(s *Spec) { s.Stderr = w }
}

// WithSpecShell runs Spec.Name via "sh -c".
func WithSpecShell(shell bool) SpecOption {
	return func(s *Spec) { s.Shell = shell }
}

// Result captures the outcome of executing a single step.
type Result struct {
	Spec     Spec
	Stdout   []byte
	Stderr   []byte
	Err      error
	Duration time.Duration
}

// CommandLine returns a human-readable rendering of the command and its arguments.
func (r Result) CommandLine() string {
	return r.Spec.CommandLine()
}

// Output returns Stdout as a string.
func (r Result) Output() string {
	return string(r.Stdout)
}

// String formats the command line, any error, and indented stdout/stderr.
func (r Result) String() string {
	var out strings.Builder
	out.WriteString(r.CommandLine())
	if r.Err != nil {
		out.WriteString(" : ")
		out.WriteString(r.Err.Error())
	}
	out.WriteByte('\n')
	writeIndented(&out, r.Stdout)
	writeIndented(&out, r.Stderr)
	return out.String()
}

func writeIndented(out *strings.Builder, data []byte) {
	if len(data) == 0 {
		return
	}
	scanner := bufio.NewScanner(bytes.NewReader(data))
	for scanner.Scan() {
		out.WriteString("  ")
		out.WriteString(scanner.Text())
		out.WriteByte('\n')
	}
}

// Results is the ordered trace of steps in a Chain.
type Results []Result

// Err returns the first non-nil error in rs, or nil.
func (rs Results) Err() error {
	for _, r := range rs {
		if r.Err != nil {
			return r.Err
		}
	}
	return nil
}

// Last returns the final Result in rs, or a zero Result if rs is empty.
func (rs Results) Last() Result {
	if len(rs) == 0 {
		return Result{}
	}
	return rs[len(rs)-1]
}

// TotalDuration returns the sum of all step durations in rs.
func (rs Results) TotalDuration() time.Duration {
	var total time.Duration
	for _, r := range rs {
		total += r.Duration
	}
	return total
}

// Executor executes a single command Spec.
type Executor interface {
	Exec(ctx context.Context, spec Spec) (Result, error)
}

// ExecutorFunc is an adapter to allow the use of ordinary functions as Executors.
type ExecutorFunc func(ctx context.Context, spec Spec) (Result, error)

// Exec calls f(ctx, spec).
func (f ExecutorFunc) Exec(ctx context.Context, spec Spec) (Result, error) {
	return f(ctx, spec)
}

// OSExecutorOption configures an OSExecutor.
type OSExecutorOption func(*OSExecutor)

// WithDefaultStdout sets a default live stdout writer used when Spec.Stdout is nil.
func WithDefaultStdout(w io.Writer) OSExecutorOption {
	return func(e *OSExecutor) { e.stdout = w }
}

// WithDefaultStderr sets a default live stderr writer used when Spec.Stderr is nil.
func WithDefaultStderr(w io.Writer) OSExecutorOption {
	return func(e *OSExecutor) { e.stderr = w }
}

// DefaultWaitDelay is the default time that OSExecutor waits, after its
// context is done, for a command's output to be closed before giving up on it.
const DefaultWaitDelay = 5 * time.Second

// WithWaitDelay sets how long an OSExecutor waits, once the context is done and
// the command has been killed, for processes that it started to close its
// output before returning anyway. The default is DefaultWaitDelay; zero or less
// waits indefinitely.
func WithWaitDelay(d time.Duration) OSExecutorOption {
	return func(e *OSExecutor) { e.waitDelay = d }
}

// OSExecutor executes commands via os/exec.
type OSExecutor struct {
	stdout    io.Writer
	stderr    io.Writer
	waitDelay time.Duration
}

// NewOSExecutor returns an Executor that runs commands as OS processes.
func NewOSExecutor(opts ...OSExecutorOption) *OSExecutor {
	e := &OSExecutor{waitDelay: DefaultWaitDelay}
	for _, opt := range opts {
		opt(e)
	}
	return e
}

// Exec runs spec using os/exec.CommandContext.
func (e *OSExecutor) Exec(ctx context.Context, spec Spec) (Result, error) {
	start := time.Now()
	dir := spec.Dir
	if dir == "" {
		dir = DirFromContext(ctx)
	}

	var cmd *exec.Cmd
	if spec.Shell {
		cmd = exec.CommandContext(ctx, "sh", "-c", spec.Name) //nolint:gosec // G204
	} else {
		cmd = exec.CommandContext(ctx, spec.Name, spec.Args...) //nolint:gosec // G204
	}

	cmd.Dir = dir
	cmd.WaitDelay = max(e.waitDelay, 0)
	if len(spec.Env) > 0 {
		cmd.Env = AppendToOSEnv(spec.Env...)
	}
	if len(spec.Stdin) > 0 {
		cmd.Stdin = bytes.NewReader(spec.Stdin)
	}

	var stdoutBuf, stderrBuf bytes.Buffer
	cmd.Stdout = teeWriter(&stdoutBuf, spec.Stdout, e.stdout)
	cmd.Stderr = teeWriter(&stderrBuf, spec.Stderr, e.stderr)

	err := cmd.Run()
	dur := time.Since(start)
	if err != nil {
		cmdLine := spec.CommandLine()
		if msg := strings.TrimSpace(tail(stderrBuf.String(), maxErrStderr)); msg != "" {
			err = fmt.Errorf("%s: %w: %s", cmdLine, err, msg)
		} else {
			err = fmt.Errorf("%s: %w", cmdLine, err)
		}
	}
	res := Result{
		Spec:     spec,
		Stdout:   stdoutBuf.Bytes(),
		Stderr:   stderrBuf.Bytes(),
		Err:      err,
		Duration: dur,
	}
	return res, err
}

// maxErrStderr is the most stderr that is included in an error message.
const maxErrStderr = 1024

// tail returns the last n bytes of s.
func tail(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return "..." + s[len(s)-n:]
}

func teeWriter(buf *bytes.Buffer, primary, fallback io.Writer) io.Writer {
	w := primary
	if w == nil {
		w = fallback
	}
	if w == nil {
		return buf
	}
	return io.MultiWriter(buf, w)
}

// DryRunExecutor records commands without executing them.
type DryRunExecutor struct {
	announce func(Spec)
}

// NewDryRunExecutor returns an Executor that announces each Spec (if announce
// is non-nil) without spawning a process.
func NewDryRunExecutor(announce func(Spec)) *DryRunExecutor {
	return &DryRunExecutor{announce: announce}
}

// Exec implements Executor for dry-run mode.
func (d *DryRunExecutor) Exec(_ context.Context, spec Spec) (Result, error) {
	if d.announce != nil {
		d.announce(spec)
	}
	return Result{Spec: spec}, nil
}

// FormatCommandLine renders a command and its arguments for logging or error
// messages; it is not a shell-safe quoting. Empty arguments and arguments
// containing whitespace or quotes are quoted with %q.
func FormatCommandLine(name string, args ...string) string {
	var sb strings.Builder
	sb.WriteString(name)
	for _, arg := range args {
		sb.WriteByte(' ')
		if arg == "" || strings.ContainsAny(arg, " \t\n\"'") {
			fmt.Fprintf(&sb, "%q", arg)
			continue
		}
		sb.WriteString(arg)
	}
	return sb.String()
}

// FormatCommand renders a command along with any standard input formatted as a
// shell heredoc, for display.
func FormatCommand(stdin []byte, name string, args ...string) string {
	cmd := FormatCommandLine(name, args...)
	if len(stdin) == 0 {
		return cmd
	}
	in := string(stdin)
	if !strings.HasSuffix(in, "\n") {
		in += "\n"
	}
	lines := make(map[string]bool)
	for line := range strings.SplitSeq(in, "\n") {
		lines[line] = true
	}
	eof := "EOF"
	for i := 1; lines[eof]; i++ {
		eof = fmt.Sprintf("CMDRUNNER_EOF_%d", i)
	}
	return fmt.Sprintf("%s << '%s'\n%s%s", cmd, eof, in, eof)
}
