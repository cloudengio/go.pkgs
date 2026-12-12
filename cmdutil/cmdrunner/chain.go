// Copyright 2026 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

package cmdrunner

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"runtime"
	"sync"
	"time"

	"cloudeng.io/errors"
	"cloudeng.io/sync/errgroup"
)

type options struct {
	executor Executor
	dir      string
	env      []string
	prefix   []string
	expander *Expander
	verbose  bool
	timing   bool
	output   io.Writer
	stdout   io.Writer
	stderr   io.Writer

	concurrency int
}

// Option configures a Chain.
type Option func(*options)

// WithExecutor sets the Executor used to run commands. Defaults to NewProcessRunner().
func WithExecutor(e Executor) Option {
	return func(o *options) { o.executor = e }
}

// WithDir sets the default working directory for commands in the Chain.
func WithDir(dir string) Option {
	return func(o *options) { o.dir = dir }
}

// WithEnv appends KEY=VALUE entries to the environment of all commands in the Chain.
func WithEnv(env ...string) Option {
	return func(o *options) { o.env = append(o.env, env...) }
}

// WithPrefix prepends common command/argument tokens to non-shell commands.
func WithPrefix(prefix ...string) Option {
	return func(o *options) { o.prefix = append(o.prefix, prefix...) }
}

// WithExpander configures an Expander to expand command names and arguments
// before execution.
func WithExpander(e *Expander) Option {
	return func(o *options) { o.expander = e }
}

// WithVerbose enables printing each step's command line to the Chain output writer.
func WithVerbose(v bool) Option {
	return func(o *options) { o.verbose = v }
}

// WithTiming enables printing each step's duration and command line to the
// Chain output writer.
func WithTiming(v bool) Option {
	return func(o *options) { o.timing = v }
}

// WithOutput sets the writer for verbose and timing output. Defaults to os.Stderr.
func WithOutput(w io.Writer) Option {
	return func(o *options) { o.output = w }
}

// WithStdout sets the default live stdout writer for commands in the Chain.
func WithStdout(w io.Writer) Option {
	return func(o *options) { o.stdout = w }
}

// WithStderr sets the default live stderr writer for commands in the Chain.
func WithStderr(w io.Writer) Option {
	return func(o *options) { o.stderr = w }
}

// WithConcurrency sets the maximum number of directories that ForEachDir
// processes at once; the default is runtime.GOMAXPROCS(0).
func WithConcurrency(n int) Option {
	return func(o *options) { o.concurrency = n }
}

// Chain executes a sequence of commands and custom steps in a monadic style,
// short-circuiting on the first error while recording all executed Results.
// A Chain is not safe for concurrent use; ForEachDir gives each directory its
// own Chain.
type Chain struct {
	opts    options
	results Results
	last    Result
	err     error
}

// New creates a new Chain with the supplied options.
func New(opts ...Option) *Chain {
	o := options{
		executor: NewProcessRunner(),
		output:   os.Stderr,
	}
	for _, opt := range opts {
		opt(&o)
	}
	if o.executor == nil {
		o.executor = NewProcessRunner()
	}
	if o.output == nil {
		o.output = os.Stderr
	}
	return &Chain{opts: o}
}

// Run executes name with args if no prior step has failed.
func (c *Chain) Run(ctx context.Context, name string, args ...string) *Chain {
	return c.RunSpec(ctx, Spec{Name: name, Args: args})
}

// Pipe executes name with args using the previous step's Stdout as Stdin.
func (c *Chain) Pipe(ctx context.Context, name string, args ...string) *Chain {
	return c.RunSpec(ctx, Spec{
		Name:  name,
		Args:  args,
		Stdin: c.last.Stdout,
	})
}

// Shell executes script via the ProcessRunner's Shell (by default "sh -c") if no prior step has failed.
func (c *Chain) Shell(ctx context.Context, script string, opts ...SpecOption) *Chain {
	spec := Spec{
		Name:  script,
		Shell: true,
	}
	for _, opt := range opts {
		opt(&spec)
	}
	return c.RunSpec(ctx, spec)
}

// RunSpec executes a fully configured Spec if no prior step has failed.
func (c *Chain) RunSpec(ctx context.Context, spec Spec) *Chain {
	if c.err != nil {
		return c
	}

	resolved, err := c.resolveSpec(ctx, spec)
	if err != nil {
		res := Result{Spec: spec, Err: err}
		c.recordStep(res, err)
		return c
	}

	res, err := c.opts.executor.Exec(ctx, resolved)
	c.recordStep(res, err)
	return c
}

func (c *Chain) resolveSpec(ctx context.Context, spec Spec) (Spec, error) {
	if !spec.Shell && len(c.opts.prefix) > 0 {
		all := make([]string, 0, len(c.opts.prefix)+1+len(spec.Args))
		all = append(all, c.opts.prefix...)
		all = append(all, spec.Name)
		all = append(all, spec.Args...)
		spec.Name = all[0]
		spec.Args = all[1:]
	}

	if c.opts.expander != nil {
		if spec.Shell {
			// Leave $ variables in scripts to the shell.
			expanded, err := c.opts.expander.ExpandTemplate(spec.Name)
			if err != nil {
				return spec, err
			}
			spec.Name = expanded[0]
		} else {
			all := make([]string, 0, 1+len(spec.Args))
			all = append(all, spec.Name)
			all = append(all, spec.Args...)
			expanded, err := c.opts.expander.Expand(all...)
			if err != nil {
				return spec, err
			}
			spec.Name = expanded[0]
			spec.Args = expanded[1:]
		}
	}

	if spec.Dir == "" {
		if c.opts.dir != "" {
			spec.Dir = c.opts.dir
		} else {
			spec.Dir = DirFromContext(ctx)
		}
	}
	if len(c.opts.env) > 0 {
		merged := make([]string, 0, len(c.opts.env)+len(spec.Env))
		merged = append(merged, c.opts.env...)
		merged = append(merged, spec.Env...)
		spec.Env = merged
	}
	if spec.Stdout == nil {
		spec.Stdout = c.opts.stdout
	}
	if spec.Stderr == nil {
		spec.Stderr = c.opts.stderr
	}
	return spec, nil
}

func (c *Chain) recordStep(res Result, err error) {
	idx := len(c.results)
	c.results = append(c.results, res)
	c.last = res
	c.err = err

	switch {
	case c.opts.timing:
		_, _ = fmt.Fprintf(c.opts.output, "  step: %d: %v: %s\n", idx, res.Duration, res.CommandLine())
	case c.opts.verbose:
		_, _ = fmt.Fprintf(c.opts.output, "  step: %d: %s\n", idx, res.CommandLine())
	}
	if err != nil && (c.opts.timing || c.opts.verbose) {
		_, _ = fmt.Fprintf(c.opts.output, "  step: %d: failed: %v\n", idx, err)
	}
}

// Do runs fn with the previous step's Result if no prior step has failed.
func (c *Chain) Do(ctx context.Context, fn func(ctx context.Context, prev Result) error) *Chain {
	if c.err != nil {
		return c
	}
	start := time.Now()
	err := fn(ctx, c.last)
	c.recordStep(Result{
		Spec:     Spec{Name: "do"},
		Err:      err,
		Duration: time.Since(start),
	}, err)
	return c
}

// Then invokes fn with the Chain and previous Result if no prior step has failed,
// allowing callers to inspect prev.Stdout and conditionally append further steps.
func (c *Chain) Then(ctx context.Context, fn func(ctx context.Context, c *Chain, prev Result)) *Chain {
	if c.err != nil {
		return c
	}
	fn(ctx, c, c.last)
	return c
}

// When runs fn(c) if cond is true and no prior step has failed.
func (c *Chain) When(cond bool, fn func(c *Chain)) *Chain {
	if c.err != nil || !cond {
		return c
	}
	fn(c)
	return c
}

// InDir runs fn(c) with dir as the default working directory, restoring the
// previous working directory once fn returns.
func (c *Chain) InDir(dir string, fn func(c *Chain)) *Chain {
	if c.err != nil {
		return c
	}
	prev := c.opts.dir
	c.opts.dir = dir
	defer func() { c.opts.dir = prev }()
	fn(c)
	return c
}

// OnError invokes fn(c.Last()) if the Chain is currently in an error state,
// replacing the Chain's error with fn's return value.
func (c *Chain) OnError(fn func(Result) error) *Chain {
	if c.err == nil {
		return c
	}
	c.err = fn(c.last)
	return c
}

// ForEachDir runs fn across each directory in dirs, with that directory as the
// working directory. fn is run for every directory even if an earlier one
// failed, and the errors from all directories are aggregated. When concurrent
// is true, at most WithConcurrency directories are processed at once, each
// directory's output is buffered and flushed atomically as it completes, and
// the Executor and any callbacks it uses must be safe for concurrent use. The
// recorded Results are always in the order of dirs.
func (c *Chain) ForEachDir(dirs []string, concurrent bool, fn func(c *Chain, dir string)) *Chain {
	if c.err != nil {
		return c
	}
	subs := make([]*Chain, len(dirs))

	if !concurrent {
		for i, dir := range dirs {
			subs[i] = c.cloneForDir(dir, c.opts.output, c.opts.stdout, c.opts.stderr)
			fn(subs[i], dir)
		}
		return c.merge(dirs, subs)
	}

	n := c.opts.concurrency
	if n <= 0 {
		n = runtime.GOMAXPROCS(0)
	}
	var mu sync.Mutex // serializes the flushing of buffered output.
	g := errgroup.WithConcurrency(&errgroup.T{}, n)
	for i, dir := range dirs {
		g.Go(func() error {
			var outBuf, stdoutBuf, stderrBuf bytes.Buffer
			sub := c.cloneForDir(dir, &outBuf, &stdoutBuf, &stderrBuf)
			fn(sub, dir)
			subs[i] = sub

			mu.Lock()
			defer mu.Unlock()
			if outBuf.Len() > 0 && c.opts.output != nil {
				_, _ = io.Copy(c.opts.output, &outBuf)
			}
			if stdoutBuf.Len() > 0 && c.opts.stdout != nil {
				_, _ = io.Copy(c.opts.stdout, &stdoutBuf)
			}
			if stderrBuf.Len() > 0 && c.opts.stderr != nil {
				_, _ = io.Copy(c.opts.stderr, &stderrBuf)
			}
			return nil
		})
	}
	_ = g.Wait()
	return c.merge(dirs, subs)
}

// merge records the Results and errors of the per-directory chains, in order.
func (c *Chain) merge(dirs []string, subs []*Chain) *Chain {
	var errs errors.M
	for i, sub := range subs {
		c.results = append(c.results, sub.results...)
		if len(sub.results) > 0 {
			c.last = sub.last
		}
		if sub.err != nil {
			errs.Append(fmt.Errorf("%s: %w", dirs[i], sub.err))
		}
	}
	c.err = errs.Err()
	return c
}

func (c *Chain) cloneForDir(dir string, output, stdout, stderr io.Writer) *Chain {
	opts := c.opts
	opts.dir = dir
	if opts.output != nil {
		opts.output = output
	}
	if opts.stdout != nil {
		opts.stdout = stdout
	}
	if opts.stderr != nil {
		opts.stderr = stderr
	}
	return &Chain{opts: opts}
}

// Err returns the error that halted the Chain, or nil if all steps succeeded.
func (c *Chain) Err() error {
	return c.err
}

// Last returns the Result of the most recently executed step.
func (c *Chain) Last() Result {
	return c.last
}

// Results returns all Results recorded by the Chain.
func (c *Chain) Results() Results {
	return c.results
}
