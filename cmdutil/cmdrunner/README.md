# Package [cloudeng.io/cmdutil/cmdrunner](https://pkg.go.dev/cloudeng.io/cmdutil/cmdrunner?tab=doc)

```go
import cloudeng.io/cmdutil/cmdrunner
```

Package cmdrunner provides a monadic, fluent API for executing chains of
subcommands and custom steps in sequence, with pluggable execution (OS
process execution, dry-run, and test fakes), per-step timing and verbose
reporting, directory scoping, concurrent directory fan-out, and optional
template/environment argument expansion.

## Constants
### DefaultWaitDelay
```go
const DefaultWaitDelay = 5 * time.Second
```
DefaultWaitDelay is the default time that OSExecutor waits, after its
context is done, for a command's output to be closed before giving up on it.



## Functions
### Func AppendToOSEnv
```go
func AppendToOSEnv(v ...string) []string
```
AppendToOSEnv returns a copy of os.Environ() with v appended.

### Func ContextWithDir
```go
func ContextWithDir(ctx context.Context, dir string) context.Context
```
ContextWithDir returns a new context carrying dir as the working directory
for commands executed by cmdrunner.

### Func DirFromContext
```go
func DirFromContext(ctx context.Context) string
```
DirFromContext returns the working directory stored in ctx by
ContextWithDir, or an empty string if none was set.

### Func FormatCommand
```go
func FormatCommand(stdin []byte, name string, args ...string) string
```
FormatCommand renders a command along with any standard input formatted as a
shell heredoc, for display.

### Func FormatCommandLine
```go
func FormatCommandLine(name string, args ...string) string
```
FormatCommandLine renders a command and its arguments for logging or error
messages; it is not a shell-safe quoting. Empty arguments and arguments
containing whitespace or quotes are quoted with %q.



## Types
### Type Chain
```go
type Chain struct {
	// contains filtered or unexported fields
}
```
Chain executes a sequence of commands and custom steps in a monadic style,
short-circuiting on the first error while recording all executed Results.
A Chain is not safe for concurrent use; ForEachDir gives each directory its
own Chain.

### Functions

```go
func New(opts ...Option) *Chain
```
New creates a new Chain with the supplied options.



### Methods

```go
func (c *Chain) Do(ctx context.Context, fn func(ctx context.Context, prev Result) error) *Chain
```
Do runs fn with the previous step's Result if no prior step has failed.


```go
func (c *Chain) Err() error
```
Err returns the error that halted the Chain, or nil if all steps succeeded.


```go
func (c *Chain) ForEachDir(dirs []string, concurrent bool, fn func(c *Chain, dir string)) *Chain
```
ForEachDir runs fn across each directory in dirs, with that directory as
the working directory. fn is run for every directory even if an earlier one
failed, and the errors from all directories are aggregated. When concurrent
is true, at most WithConcurrency directories are processed at once,
each directory's output is buffered and flushed atomically as it completes,
and the Executor and any callbacks it uses must be safe for concurrent use.
The recorded Results are always in the order of dirs.


```go
func (c *Chain) InDir(dir string, fn func(c *Chain)) *Chain
```
InDir runs fn(c) with dir as the default working directory, restoring the
previous working directory once fn returns.


```go
func (c *Chain) Last() Result
```
Last returns the Result of the most recently executed step.


```go
func (c *Chain) OnError(fn func(Result) error) *Chain
```
OnError invokes fn(c.Last()) if the Chain is currently in an error state,
replacing the Chain's error with fn's return value.


```go
func (c *Chain) Pipe(ctx context.Context, name string, args ...string) *Chain
```
Pipe executes name with args using the previous step's Stdout as Stdin.


```go
func (c *Chain) Results() Results
```
Results returns all Results recorded by the Chain.


```go
func (c *Chain) Run(ctx context.Context, name string, args ...string) *Chain
```
Run executes name with args if no prior step has failed.


```go
func (c *Chain) RunSpec(ctx context.Context, spec Spec) *Chain
```
RunSpec executes a fully configured Spec if no prior step has failed.


```go
func (c *Chain) Shell(ctx context.Context, script string, opts ...SpecOption) *Chain
```
Shell executes script via "sh -c" if no prior step has failed.


```go
func (c *Chain) Then(ctx context.Context, fn func(ctx context.Context, c *Chain, prev Result)) *Chain
```
Then invokes fn with the Chain and previous Result if no prior step has
failed, allowing callers to inspect prev.Stdout and conditionally append
further steps.


```go
func (c *Chain) When(cond bool, fn func(c *Chain)) *Chain
```
When runs fn(c) if cond is true and no prior step has failed.




### Type CommandConfig
```go
type CommandConfig struct {
	Name    string   `yaml:"name,omitempty" doc:"optional name for the command used in log and error messages"`
	Command string   `yaml:"command" doc:"executable (with optional space-separated arguments, e.g. 'go vet ./...', quoting is not supported), or shell script when shell is true"`
	Args    []string `yaml:"args,omitempty" doc:"optional additional arguments for command (disallowed when shell is true)"`
	Shell   bool     `yaml:"shell,omitempty" doc:"run command via sh -c"`
	Dir     string   `yaml:"dir,omitempty" doc:"working directory for the command, relative to the base directory (or the current directory if there is none), or absolute"`
}
```
CommandConfig describes a single command or shell script to run. Commands
are run as written: shell scripts, in particular, are run by "sh -c",
so configuration must come from a trusted source.

### Methods

```go
func (c CommandConfig) Label(index int) string
```
Label returns c.Name if non-empty, or "#<index+1>".


```go
func (c CommandConfig) Spec(baseDir string, expand func(string) (string, error)) (Spec, error)
```
Spec builds a Spec from c relative to baseDir. If expand is non-nil,
it is called on Dir and (for non-shell commands) on the executable and each
argument, after the command has been split on white space; each expanded
word remains a single argument. Shell scripts are not passed to expand so
that the shell handles its own variables.


```go
func (c CommandConfig) Validate() error
```
Validate checks that c has a non-empty command and does not combine shell
with args.




### Type CommandsConfig
```go
type CommandsConfig []CommandConfig
```
CommandsConfig is an ordered list of CommandConfig entries.

### Methods

```go
func (cc CommandsConfig) Run(ctx context.Context, baseDir string, expand func(string) (string, error), opts ...Option) *Chain
```
Run constructs a Chain with opts and executes all commands in cc in order,
returning the Chain. See RunOn.


```go
func (cc CommandsConfig) RunOn(ctx context.Context, chain *Chain, baseDir string, expand func(string) (string, error)) *Chain
```
RunOn validates cc and, if it is valid, executes all commands in cc in order
on chain, stopping at the first failure, and returns chain. An invalid cc,
or a command that cannot be built, is reported as the error of chain
without running anything further. See CommandConfig.Spec for how baseDir
and expand are applied. If chain has an Expander (see WithExpander) then it,
not expand, expands each executable and argument, and expand is used only
for directories, so that values are never expanded twice. expand may be
called concurrently if chain is used with ForEachDir.


```go
func (cc CommandsConfig) Validate() error
```
Validate validates every entry in cc.




### Type DryRunExecutor
```go
type DryRunExecutor struct {
	// contains filtered or unexported fields
}
```
DryRunExecutor records commands without executing them.

### Functions

```go
func NewDryRunExecutor(announce func(Spec)) *DryRunExecutor
```
NewDryRunExecutor returns an Executor that announces each Spec (if announce
is non-nil) without spawning a process.



### Methods

```go
func (d *DryRunExecutor) Exec(_ context.Context, spec Spec) (Result, error)
```
Exec implements Executor for dry-run mode.




### Type Executor
```go
type Executor interface {
	Exec(ctx context.Context, spec Spec) (Result, error)
}
```
Executor executes a single command Spec.


### Type ExecutorFunc
```go
type ExecutorFunc func(ctx context.Context, spec Spec) (Result, error)
```
ExecutorFunc is an adapter to allow the use of ordinary functions as
Executors.

### Methods

```go
func (f ExecutorFunc) Exec(ctx context.Context, spec Spec) (Result, error)
```
Exec calls f(ctx, spec).




### Type Expander
```go
type Expander struct {
	// contains filtered or unexported fields
}
```
Expander expands command-line arguments using Go's text/template followed by
environment variable expansion via os.Expand. Template expansion runs first,
so a template expression may evaluate to an environment variable reference
(e.g. "${MY_VAR}"). Environment expansion replaces every $name or ${name},
including unset ones, with the variable's value, so use "$$" for a literal
"$". Shell scripts are expanded with ExpandTemplate so that their own
variables are left to the shell.

### Functions

```go
func NewExpander(name string, opts ...ExpanderOption) *Expander
```
NewExpander creates a new Expander with the supplied name and options.



### Methods

```go
func (e *Expander) Expand(args ...string) ([]string, error)
```
Expand expands each argument in args using text/template and then os.Expand.
"$$" expands to a literal "$".


```go
func (e *Expander) ExpandTemplate(args ...string) ([]string, error)
```
ExpandTemplate expands each argument in args using text/template only.




### Type ExpanderOption
```go
type ExpanderOption func(*Expander)
```
ExpanderOption configures an Expander.

### Functions

```go
func WithExpandMapping(fn func(string) string) ExpanderOption
```
WithExpandMapping sets the variable lookup function used by os.Expand.
The default is os.Getenv.


```go
func WithTemplateFuncs(funcs template.FuncMap) ExpanderOption
```
WithTemplateFuncs sets the template.FuncMap available during template
expansion.


```go
func WithTemplateVars(v any) ExpanderOption
```
WithTemplateVars sets the data passed to text/template execution.




### Type OSExecutor
```go
type OSExecutor struct {
	// contains filtered or unexported fields
}
```
OSExecutor executes commands via os/exec.

### Functions

```go
func NewOSExecutor(opts ...OSExecutorOption) *OSExecutor
```
NewOSExecutor returns an Executor that runs commands as OS processes.



### Methods

```go
func (e *OSExecutor) Exec(ctx context.Context, spec Spec) (Result, error)
```
Exec runs spec using os/exec.CommandContext.




### Type OSExecutorOption
```go
type OSExecutorOption func(*OSExecutor)
```
OSExecutorOption configures an OSExecutor.

### Functions

```go
func WithDefaultStderr(w io.Writer) OSExecutorOption
```
WithDefaultStderr sets a default live stderr writer used when Spec.Stderr is
nil.


```go
func WithDefaultStdout(w io.Writer) OSExecutorOption
```
WithDefaultStdout sets a default live stdout writer used when Spec.Stdout is
nil.


```go
func WithWaitDelay(d time.Duration) OSExecutorOption
```
WithWaitDelay sets how long an OSExecutor waits, once the context is done
and the command has been killed, for processes that it started to close its
output before returning anyway. The default is DefaultWaitDelay; zero or
less waits indefinitely.




### Type Option
```go
type Option func(*options)
```
Option configures a Chain.

### Functions

```go
func WithConcurrency(n int) Option
```
WithConcurrency sets the maximum number of directories that ForEachDir
processes at once; the default is runtime.GOMAXPROCS(0).


```go
func WithDir(dir string) Option
```
WithDir sets the default working directory for commands in the Chain.


```go
func WithEnv(env ...string) Option
```
WithEnv appends KEY=VALUE entries to the environment of all commands in the
Chain.


```go
func WithExecutor(e Executor) Option
```
WithExecutor sets the Executor used to run commands. Defaults to
NewOSExecutor().


```go
func WithExpander(e *Expander) Option
```
WithExpander configures an Expander to expand command names and arguments
before execution.


```go
func WithOutput(w io.Writer) Option
```
WithOutput sets the writer for verbose and timing output. Defaults to
os.Stderr.


```go
func WithPrefix(prefix ...string) Option
```
WithPrefix prepends common command/argument tokens to non-shell commands.


```go
func WithStderr(w io.Writer) Option
```
WithStderr sets the default live stderr writer for commands in the Chain.


```go
func WithStdout(w io.Writer) Option
```
WithStdout sets the default live stdout writer for commands in the Chain.


```go
func WithTiming(v bool) Option
```
WithTiming enables printing each step's duration and command line to the
Chain output writer.


```go
func WithVerbose(v bool) Option
```
WithVerbose enables printing each step's command line to the Chain output
writer.




### Type Result
```go
type Result struct {
	Spec     Spec
	Stdout   []byte
	Stderr   []byte
	Err      error
	Duration time.Duration
}
```
Result captures the outcome of executing a single step.

### Methods

```go
func (r Result) CommandLine() string
```
CommandLine returns a human-readable rendering of the command and its
arguments.


```go
func (r Result) Output() string
```
Output returns Stdout as a string.


```go
func (r Result) String() string
```
String formats the command line, any error, and indented stdout/stderr.




### Type Results
```go
type Results []Result
```
Results is the ordered trace of steps in a Chain.

### Methods

```go
func (rs Results) Err() error
```
Err returns the first non-nil error in rs, or nil.


```go
func (rs Results) Last() Result
```
Last returns the final Result in rs, or a zero Result if rs is empty.


```go
func (rs Results) TotalDuration() time.Duration
```
TotalDuration returns the sum of all step durations in rs.




### Type Spec
```go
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
```
Spec describes a single command invocation.

### Methods

```go
func (s Spec) CommandLine() string
```
CommandLine returns a human-readable rendering of the command and its
arguments, as run by "sh -c" for a shell Spec.




### Type SpecOption
```go
type SpecOption func(*Spec)
```
SpecOption configures a Spec.

### Functions

```go
func WithSpecDir(dir string) SpecOption
```
WithSpecDir sets the working directory for a single command Spec.


```go
func WithSpecEnv(env ...string) SpecOption
```
WithSpecEnv appends KEY=VALUE entries to the environment for a single Spec.


```go
func WithSpecShell(shell bool) SpecOption
```
WithSpecShell runs Spec.Name via "sh -c".


```go
func WithSpecStderr(w io.Writer) SpecOption
```
WithSpecStderr sets an additional live stderr writer for a single Spec.


```go
func WithSpecStdin(stdin []byte) SpecOption
```
WithSpecStdin sets the standard input bytes for a single Spec.


```go
func WithSpecStdout(w io.Writer) SpecOption
```
WithSpecStdout sets an additional live stdout writer for a single Spec.






## Examples
### [ExampleChain](https://pkg.go.dev/cloudeng.io/cmdutil/cmdrunner?tab=doc#example-Chain)

### [ExampleChain_pipeAndThen](https://pkg.go.dev/cloudeng.io/cmdutil/cmdrunner?tab=doc#example-Chain_pipeAndThen)




