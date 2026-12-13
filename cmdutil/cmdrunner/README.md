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
DefaultWaitDelay is the default time that ProcessRunner waits, after its
context is done, for a command's output to be closed before giving up on it.



## Variables
### Sh, CmdExe, PowerShell
```go
// Sh runs scripts via "sh -c".
Sh = ShellPath("sh", "-c")
// CmdExe runs scripts via "cmd.exe /C".
CmdExe = ShellPath("cmd.exe", "/C")
// PowerShell runs scripts via "powershell.exe -Command".
PowerShell = ShellPath("powershell.exe", "-NoProfile", "-NonInteractive", "-Command")

```
The shells provided by this package. They are plain data and so can be used,
and tested, on any operating system.

### ErrDenied
```go
ErrDenied = errors.New("command denied")

```
ErrDenied is wrapped by the errors of a ProcessStarter or Checker that
refused to run a command, to distinguish a refusal from a failed command.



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
Shell executes script via the ProcessRunner's Shell (by default "sh -c") if
no prior step has failed.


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




### Type Checker
```go
type Checker interface {
	Check(ctx context.Context, argv, env []string) (allowed bool, reason string)
}
```
Checker decides whether a command may run, without running it. argv[0] is
as the Spec gave it, which may be a bare name, so an implementation must
resolve it to the program that would run before matching it.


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
func NewDryRunExecutor(announce func(Spec), opts ...DryRunOption) *DryRunExecutor
```
NewDryRunExecutor returns an Executor that announces each Spec (if announce
is non-nil) without spawning a process.



### Methods

```go
func (d *DryRunExecutor) Exec(ctx context.Context, spec Spec) (Result, error)
```
Exec implements Executor for dry-run mode.




### Type DryRunOption
```go
type DryRunOption func(*DryRunExecutor)
```
DryRunOption configures a DryRunExecutor.

### Functions

```go
func WithChecker(c Checker) DryRunOption
```
WithChecker makes a DryRunExecutor refuse, with an error wrapping ErrDenied,
the commands that c does not allow.


```go
func WithDryRunShell(s Shell) DryRunOption
```
WithDryRunShell sets the Shell used to form the argv that is checked and
recorded for a shell Spec. The default is DefaultShell.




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
NewProcessRunner().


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




### Type ProcessRunner
```go
type ProcessRunner struct {
	// contains filtered or unexported fields
}
```
ProcessRunner executes commands as child processes via os/exec.

### Functions

```go
func NewProcessRunner(opts ...ProcessRunnerOption) *ProcessRunner
```
NewProcessRunner returns an Executor that runs commands as child processes.



### Methods

```go
func (e *ProcessRunner) Exec(ctx context.Context, spec Spec) (Result, error)
```
Exec runs spec, via the configured Shell if it is a shell Spec.




### Type ProcessRunnerOption
```go
type ProcessRunnerOption func(*ProcessRunner)
```
ProcessRunnerOption configures a ProcessRunner.

### Functions

```go
func WithDefaultStderr(w io.Writer) ProcessRunnerOption
```
WithDefaultStderr sets a default live stderr writer used when Spec.Stderr is
nil.


```go
func WithDefaultStdout(w io.Writer) ProcessRunnerOption
```
WithDefaultStdout sets a default live stdout writer used when Spec.Stdout is
nil.


```go
func WithProcessStarter(s ProcessStarter) ProcessRunnerOption
```
WithProcessStarter sets the ProcessStarter that starts each command.
The default starts it unchanged.


```go
func WithShell(s Shell) ProcessRunnerOption
```
WithShell sets the Shell used to run a Spec with Shell set. The default is
DefaultShell.


```go
func WithWaitDelay(d time.Duration) ProcessRunnerOption
```
WithWaitDelay sets how long a ProcessRunner waits, once the context is
done and the command has been killed, for processes that it started to
close its output before returning anyway. The default is DefaultWaitDelay;
zero or less waits indefinitely.




### Type ProcessStarter
```go
type ProcessStarter interface {
	Start(ctx context.Context, cmd *exec.Cmd) (finish func(), err error)
}
```
ProcessStarter starts cmd, which a ProcessRunner has fully resolved:
Path, Args, Dir, the complete intended Env and stdio. It may rewrite cmd
first or refuse to start it by returning an error that wraps ErrDenied.
It must have started cmd if it returns a nil error. Cmd.Env is the input to
any environment filtering that it applies, and it may replace it. Cmd.Path
is the resolved program, which is what a policy should be matched against
rather than Cmd.Args[0], which may be a bare name.

A non-nil finish is called once the process has exited, or immediately if
err is non-nil, to release anything that the starter set up for it.


### Type ProcessStarterFunc
```go
type ProcessStarterFunc func(ctx context.Context, cmd *exec.Cmd) (finish func(), err error)
```
ProcessStarterFunc is an adapter to allow the use of ordinary functions as
ProcessStarters.

### Methods

```go
func (f ProcessStarterFunc) Start(ctx context.Context, cmd *exec.Cmd) (func(), error)
```
Start calls f(ctx, cmd).




### Type Result
```go
type Result struct {
	Spec     Spec
	Stdout   []byte
	Stderr   []byte
	Argv     []string // the command line that was run, after any Shell is applied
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




### Type Shell
```go
type Shell interface {
	Argv(script string) []string
}
```
Shell turns a script into the argv that runs it, which must not be empty. It
is used for a Spec with Shell set, and is the only part of command execution
that differs between operating systems. It uses only standard types so that
it can be satisfied by types in packages that do not import this one.

### Functions

```go
func DefaultShell() Shell
```
DefaultShell returns the shell used when none is configured: PowerShell on
Windows and Sh elsewhere.




### Type ShellCommand
```go
type ShellCommand struct {
	Path  string
	Flags []string
}
```
ShellCommand is a Shell that runs a script as the last argument to the
executable Path, after Flags.

### Functions

```go
func ShellPath(path string, flags ...string) ShellCommand
```
ShellPath returns a ShellCommand that runs path with flags followed by the
script, for example ShellPath("bash", "-euo", "pipefail", "-c").



### Methods

```go
func (s ShellCommand) Argv(script string) []string
```
Argv implements Shell.




### Type ShellFunc
```go
type ShellFunc func(script string) []string
```
ShellFunc is an adapter to allow the use of ordinary functions as Shells.

### Methods

```go
func (f ShellFunc) Argv(script string) []string
```
Argv calls f(script).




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
	Shell  bool      // if true, runs Name as a shell script via the Shell in use
}
```
Spec describes a single command invocation.

### Methods

```go
func (s Spec) CommandLine() string
```
CommandLine returns a human-readable rendering of the command and its
arguments, as run by DefaultShell for a shell Spec. Result.Argv is what was
actually run.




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
WithSpecShell runs Spec.Name as a script via the Shell in use.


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




