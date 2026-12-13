# Package [cloudeng.io/cmdutil/cmdrunner/cmdperm](https://pkg.go.dev/cloudeng.io/cmdutil/cmdrunner/cmdperm?tab=doc)

```go
import cloudeng.io/cmdutil/cmdrunner/cmdperm
```

Package cmdperm runs cmdrunner commands under a permissions.Policy.
It provides a cmdrunner.ProcessStarter and a cmdrunner.Checker that allow
or refuse a command by its argv, and that give it the environment that the
policy's filters produce.

The argv that is matched is the one that will be run, after the Chain's
prefix and expansion and after any Shell is applied, with argv[0] resolved
to the absolute path of the program, so that a rule applies however the
command names it and patterns are written for paths, such as '^\S*/rm\b'.
A shell script is therefore matched as its shell's argv, for example [sh -c
"make test"], so a policy can control which scripts may run but not what
a permitted script does: that needs an operating system sandbox, which a
ProcessStarter that wraps another can add.

## Types
### Type Policy
```go
type Policy struct {
	// contains filtered or unexported fields
}
```
Policy evaluates commands against a permissions.Policy. It implements
cmdrunner.Checker.

### Functions

```go
func New(p *permissions.Policy) *Policy
```
New returns a Policy that evaluates commands against p.



### Methods

```go
func (p *Policy) Check(ctx context.Context, argv, env []string) (bool, string)
```
Check implements cmdrunner.Checker. It resolves argv[0] to the program that
would run, with exec.LookPath, so that a rule written for a program applies
however the command names it; a command that cannot be resolved is refused.


```go
func (p *Policy) Starter(next cmdrunner.ProcessStarter) cmdrunner.ProcessStarter
```
Starter returns a cmdrunner.ProcessStarter that refuses, with an error
wrapping cmdrunner.ErrDenied, any command that the policy does not allow.
The policy is matched against cmd.Path, the program that will run,
rather than the name that cmd.Args gives it. For a permitted command it sets
cmd.Args and cmd.Env from the policy's decision, with cmd.Env being filtered
as the policy specifies, and then calls next, or cmd.Start if next is nil.







