// Copyright 2026 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

package cmdrunner

import (
	"bufio"
	"bytes"
	"context"
	"errors"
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
	Shell  bool      // if true, runs Name as a shell script via the Shell in use
}

// CommandLine returns a human-readable rendering of the command and its
// arguments, as run by DefaultShell for a shell Spec. Result.Argv is what was
// actually run.
func (s Spec) CommandLine() string {
	argv := s.argv(nil)
	return FormatCommandLine(argv[0], argv[1:]...)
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

// WithSpecShell runs Spec.Name as a script via the Shell in use.
func WithSpecShell(shell bool) SpecOption {
	return func(s *Spec) { s.Shell = shell }
}

// Result captures the outcome of executing a single step.
type Result struct {
	Spec     Spec
	Stdout   []byte
	Stderr   []byte
	Argv     []string // the command line that was run, after any Shell is applied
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

// ProcessRunnerOption configures a ProcessRunner.
type ProcessRunnerOption func(*ProcessRunner)

// WithDefaultStdout sets a default live stdout writer used when Spec.Stdout is nil.
func WithDefaultStdout(w io.Writer) ProcessRunnerOption {
	return func(e *ProcessRunner) { e.stdout = w }
}

// WithDefaultStderr sets a default live stderr writer used when Spec.Stderr is nil.
func WithDefaultStderr(w io.Writer) ProcessRunnerOption {
	return func(e *ProcessRunner) { e.stderr = w }
}

// DefaultWaitDelay is the default time that ProcessRunner waits, after its
// context is done, for a command's output to be closed before giving up on it.
const DefaultWaitDelay = 5 * time.Second

// WithWaitDelay sets how long a ProcessRunner waits, once the context is done and
// the command has been killed, for processes that it started to close its
// output before returning anyway. The default is DefaultWaitDelay; zero or less
// waits indefinitely.
func WithWaitDelay(d time.Duration) ProcessRunnerOption {
	return func(e *ProcessRunner) { e.waitDelay = d }
}

// WithShell sets the Shell used to run a Spec with Shell set. The default is
// DefaultShell.
func WithShell(s Shell) ProcessRunnerOption {
	return func(e *ProcessRunner) { e.shell = s }
}

// WithProcessStarter sets the ProcessStarter that starts each command. The
// default starts it unchanged.
func WithProcessStarter(s ProcessStarter) ProcessRunnerOption {
	return func(e *ProcessRunner) { e.starter = s }
}

// ErrDenied is wrapped by the errors of a ProcessStarter or Checker that
// refused to run a command, to distinguish a refusal from a failed command.
var ErrDenied = errors.New("command denied")

// ProcessStarter starts cmd, which a ProcessRunner has fully resolved: Path,
// Args, Dir, the complete intended Env and stdio. It may rewrite cmd first or
// refuse to start it by returning an error that wraps ErrDenied. It must have
// started cmd if it returns a nil error. Cmd.Env is the input to any
// environment filtering that it applies, and it may replace it. Cmd.Path is
// the resolved program, which is what a policy should be matched against
// rather than Cmd.Args[0], which may be a bare name.
//
// A non-nil finish is called once the process has exited, or immediately if
// err is non-nil, to release anything that the starter set up for it.
type ProcessStarter interface {
	Start(ctx context.Context, cmd *exec.Cmd) (finish func(), err error)
}

// ProcessStarterFunc is an adapter to allow the use of ordinary functions as
// ProcessStarters.
type ProcessStarterFunc func(ctx context.Context, cmd *exec.Cmd) (finish func(), err error)

// Start calls f(ctx, cmd).
func (f ProcessStarterFunc) Start(ctx context.Context, cmd *exec.Cmd) (func(), error) {
	return f(ctx, cmd)
}

type plainStarter struct{}

func (plainStarter) Start(_ context.Context, cmd *exec.Cmd) (func(), error) {
	return nil, cmd.Start()
}

// ProcessRunner executes commands as child processes via os/exec.
type ProcessRunner struct {
	stdout    io.Writer
	stderr    io.Writer
	waitDelay time.Duration
	shell     Shell
	starter   ProcessStarter
}

// NewProcessRunner returns an Executor that runs commands as child processes.
func NewProcessRunner(opts ...ProcessRunnerOption) *ProcessRunner {
	e := &ProcessRunner{waitDelay: DefaultWaitDelay}
	for _, opt := range opts {
		opt(e)
	}
	if e.shell == nil {
		e.shell = DefaultShell()
	}
	if e.starter == nil {
		e.starter = plainStarter{}
	}
	return e
}

// Exec runs spec, via the configured Shell if it is a shell Spec.
func (e *ProcessRunner) Exec(ctx context.Context, spec Spec) (Result, error) {
	start := time.Now()
	dir := spec.Dir
	if dir == "" {
		dir = DirFromContext(ctx)
	}

	argv := spec.argv(e.shell)
	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...) //nolint:gosec // G204
	cmd.Dir = dir
	cmd.WaitDelay = max(e.waitDelay, 0)
	cmd.Env = AppendToOSEnv(spec.Env...)
	if len(spec.Stdin) > 0 {
		cmd.Stdin = bytes.NewReader(spec.Stdin)
	}

	var stdoutBuf, stderrBuf bytes.Buffer
	cmd.Stdout = teeWriter(&stdoutBuf, spec.Stdout, e.stdout)
	cmd.Stderr = teeWriter(&stderrBuf, spec.Stderr, e.stderr)

	finish, err := e.starter.Start(ctx, cmd)
	if err == nil {
		err = cmd.Wait()
	}
	if finish != nil {
		finish()
	}
	dur := time.Since(start)
	if err != nil {
		cmdLine := FormatCommandLine(argv[0], argv[1:]...)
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
		Argv:     argv,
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

// Checker decides whether a command may run, without running it. argv[0] is
// as the Spec gave it, which may be a bare name, so an implementation must
// resolve it to the program that would run before matching it.
type Checker interface {
	Check(ctx context.Context, argv, env []string) (allowed bool, reason string)
}

// DryRunOption configures a DryRunExecutor.
type DryRunOption func(*DryRunExecutor)

// WithChecker makes a DryRunExecutor refuse, with an error wrapping ErrDenied,
// the commands that c does not allow.
func WithChecker(c Checker) DryRunOption {
	return func(d *DryRunExecutor) { d.checker = c }
}

// WithDryRunShell sets the Shell used to form the argv that is checked and
// recorded for a shell Spec. The default is DefaultShell.
func WithDryRunShell(s Shell) DryRunOption {
	return func(d *DryRunExecutor) { d.shell = s }
}

// DryRunExecutor records commands without executing them.
type DryRunExecutor struct {
	announce func(Spec)
	checker  Checker
	shell    Shell
}

// NewDryRunExecutor returns an Executor that announces each Spec (if announce
// is non-nil) without spawning a process.
func NewDryRunExecutor(announce func(Spec), opts ...DryRunOption) *DryRunExecutor {
	d := &DryRunExecutor{announce: announce}
	for _, opt := range opts {
		opt(d)
	}
	return d
}

// Exec implements Executor for dry-run mode.
func (d *DryRunExecutor) Exec(ctx context.Context, spec Spec) (Result, error) {
	argv := spec.argv(d.shell)
	if d.announce != nil {
		d.announce(spec)
	}
	res := Result{Spec: spec, Argv: argv}
	if d.checker != nil {
		if ok, reason := d.checker.Check(ctx, argv, AppendToOSEnv(spec.Env...)); !ok {
			res.Err = fmt.Errorf("%s: %w: %s", FormatCommandLine(argv[0], argv[1:]...), ErrDenied, reason)
			return res, res.Err
		}
	}
	return res, nil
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
