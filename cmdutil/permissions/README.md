# Package [cloudeng.io/cmdutil/permissions](https://pkg.go.dev/cloudeng.io/cmdutil/permissions?tab=doc)

```go
import cloudeng.io/cmdutil/permissions
```

Package permissions provides a configurable, extensible permissions
framework for matching command-line actions, filtering environments,
and evaluating system-interaction permissions against one or more
cmdutil/registry instances.

## Constants
### KindAction, KindEnv
```go
const (
	// KindAction is the Request/Permission kind for child action invocations.
	KindAction = "action"
	// KindEnv is the Request/Permission kind for environment variables.
	KindEnv = "env"
)
```

### FuncAction, FuncEnvAllow, FuncEnvRemove, FuncEnvSet, FuncEnvFile
```go
const (
	FuncAction    = "action"
	FuncEnvAllow  = "env_allow"
	FuncEnvRemove = "env_rm"
	FuncEnvSet    = "env_set"
	FuncEnvFile   = "env_file"
)
```
The canonical names of the permission functions this package implements
itself, which DefaultRegistry provides. They are part of the essential
vocabulary like the rest, so that a program compiling a configuration
without DefaultRegistry is told which functions it is missing rather than
reporting them as unknown when a configuration uses one. See EssentialFuncs.

### GroupAction, GroupEnv, GroupFile, GroupNet, GroupSignal
```go
const (
	// GroupAction is the function by which one action invokes another.
	GroupAction = "action"
	// GroupEnv is the functions governing an action's environment.
	GroupEnv = "env"
	// GroupFile is the functions governing filesystem access.
	GroupFile = "file"
	// GroupNet is the functions governing outbound network access.
	GroupNet = "net"
	// GroupSignal is the function governing the sending of signals.
	GroupSignal = "signal"
)
```
The groups of essential permission functions. A group is a dimension of
a command's access to the system, and is the unit a program implements or
declines as a whole: an implementation that enforced read_regex but not
write_regex would accept configurations whose writes it was never going to
confine.

GroupAction and GroupEnv are implemented by this package, and are listed
among the essentials so that a program which compiles a configuration
without DefaultRegistry is told so rather than reporting the standard
functions as unknown.

### KindFileRead, KindFileWrite, KindFileExec
```go
const (
	// KindFileRead is the kind for reading a path, including any access needed
	// to load it as code.
	KindFileRead = "file-read"
	// KindFileWrite is the kind for creating, modifying or removing a path.
	KindFileWrite = "file-write"
	// KindFileExec is the kind for executing a path.
	KindFileExec = "file-exec"
)
```
The kinds of filesystem access a configuration can describe. They are part
of the contract between a config and whatever enforces it: a platform
implementation registers the functions returned by FileFuncs under these
kinds, so that the same configuration describes the same intent wherever it
is enforced, and a config can be reviewed without knowing which mechanism
will carry it out.

Three operations rather than more, because they are the three every
mechanism worth targeting can express, and a kind that only one platform can
enforce would be silently ignored on the others.

### FuncReadGlob, FuncReadRegex, FuncWriteGlob, FuncWriteRegex, FuncExecGlob, FuncExecRegex
```go
const (
	FuncReadGlob   = "read_glob"
	FuncReadRegex  = "read_regex"
	FuncWriteGlob  = "write_glob"
	FuncWriteRegex = "write_regex"
	FuncExecGlob   = "exec_glob"
	FuncExecRegex  = "exec_regex"
)
```
The canonical names of the filesystem permission functions. They are part
of the essential vocabulary, so a platform implementation must register
all of them and a configuration naming one is either enforced as written or
refused, never accepted and ignored. See EssentialFuncs.

The canonical names of the filesystem permission functions. The _glob
forms translate each pattern via ParseFileGlob to a regular expression and
invoke the corresponding _regex function; the _regex forms are part of the
essential vocabulary (see EssentialFuncs) and match cleaned paths against
regular expressions.

### NetTCP, NetUDP
```go
const (
	NetTCP = "tcp"
	NetUDP = "udp"
)
```
The transport protocols a target may name. A target that names neither
matches both, which is what a configuration usually means.

### ToSelf, ToGroupMember, ToOutsider
```go
const (
	// ToSelf is the confined process itself.
	ToSelf = "self"
	// ToGroupMember is a process other than the confined process that is in its
	// process group.
	ToGroupMember = "group-member"
	// ToOutsider is a process that is not in the confined process's process
	// group.
	ToOutsider = "outsider"
)
```
The relationships a signalled process can have to the confined process,
as they are reported in a SignalRequest. Unlike the targets of a permission
they are mutually exclusive, so that every process is described by exactly
one of them.

### FuncNetConnect
```go
const FuncNetConnect = "net_connect"
```
FuncNetConnect is the canonical name of the outbound network permission
function. It takes one or more targets in the form accepted by
ParseNetTarget. See EssentialFuncs.

### FuncSignal
```go
const FuncSignal = "signal"
```
FuncSignal is the canonical name of the signal permission function.
It takes exactly one of the targets below, and is part of the essential
vocabulary: a platform implementation must register it, or refuse it with
UnsupportedFuncs, so that a configuration is never accepted and its signal
rules ignored. See EssentialFuncs.

### KindNetConnect
```go
const KindNetConnect = "net-connect"
```
KindNetConnect is the kind for making an outbound network connection.

Outbound only. Inbound access is not part of the essential vocabulary
because the programs this is for - confining a command that was asked to do
something - have no business listening, and because a function that only one
mechanism can enforce would be ignored everywhere else. An implementation
that can confine inbound access registers its own function for it.

### KindSignal
```go
const KindSignal = "signal"
```
KindSignal is the kind for sending a signal to a process.



## Variables
### ErrMissingEssentialFuncs, ErrFuncUnsupported
```go
// ErrMissingEssentialFuncs is returned by Config.Compile when the
// registries it was given do not provide every function in EssentialFuncs.
// See EssentialFuncs for why they are required rather than optional, and
// UnsupportedFuncs for a program that has no way to enforce some of them.
ErrMissingEssentialFuncs = errors.New("essential permission functions are not implemented")
// ErrFuncUnsupported is returned when a configuration uses a permission
// function that the program registered as unsupported, which is to say one
// it has no means of enforcing. See UnsupportedFuncs.
ErrFuncUnsupported = errors.New("permission function is not supported by this program")

```

### ErrInvalidFileGlob, ErrInvalidFileRegex
```go
// ErrInvalidFileGlob is returned by ParseFileGlob for a pattern it cannot parse.
ErrInvalidFileGlob = errors.New("invalid file glob")
// ErrInvalidFileRegex is returned by ParseFileRegex for a pattern it cannot compile.
ErrInvalidFileRegex = errors.New("invalid file regex")

```

### ErrInvalidNetTarget
```go
ErrInvalidNetTarget = errors.New("invalid network target")

```
ErrInvalidNetTarget is returned by ParseNetTarget for a target it cannot
parse.

### ErrInvalidSignalTarget
```go
ErrInvalidSignalTarget = errors.New("invalid signal target")

```
ErrInvalidSignalTarget is returned by ParseSignalTarget for a target it
cannot parse.

### EssentialFuncs
```go
EssentialFuncs = []EssentialFunc{
	{Name: FuncAction, Kind: KindAction, Group: GroupAction, Builtin: true},

	{Name: FuncEnvAllow, Kind: KindEnv, Group: GroupEnv, Builtin: true},
	{Name: FuncEnvRemove, Kind: KindEnv, Group: GroupEnv, Builtin: true},
	{Name: FuncEnvSet, Kind: KindEnv, Group: GroupEnv, Builtin: true},
	{Name: FuncEnvFile, Kind: KindEnv, Group: GroupEnv, Builtin: true},

	{Name: FuncReadRegex, Kind: KindFileRead, Group: GroupFile, Builtin: true, Regex: true},
	{Name: FuncWriteRegex, Kind: KindFileWrite, Group: GroupFile, Builtin: true, Regex: true},
	{Name: FuncExecRegex, Kind: KindFileExec, Group: GroupFile, Builtin: true, Regex: true},

	{Name: FuncNetConnect, Kind: KindNetConnect, Group: GroupNet},

	{Name: FuncSignal, Kind: KindSignal, Group: GroupSignal},
}

```
EssentialFuncs is the vocabulary a configuration may rely on existing:
the functions every program that compiles a configuration must provide.

Config.Compile requires all of them, so a program either provides the
whole vocabulary or says plainly which parts of it are unimplemented
by registering UnsupportedFuncs for those groups. Requiring them is the
difference between a contract and a convention: a configuration is portable
only if a function it names is either enforced as written or refused
wherever it is compiled, and the outcome worth ruling out is a program that
accepts a configuration whose rules it was never going to apply.

What belongs here is deliberately narrow. A function is essential when a
configuration cannot describe a useful confinement without it, and when
every mechanism worth targeting can either enforce it or be seen not to.
A dimension only one platform can express belongs in that platform's own
registry, where a configuration using it names the platform it needs;
put here, it would be silently ignored everywhere else. That is why the
filesystem has three operations rather than the dozen a given mechanism
distinguishes, why the network has outbound connections and not inbound
ones, why signals are described by the relationship of their target to the
confined process rather than by process or signal number, and why the rest
of process control - which no two mechanisms describe alike - is left to the
implementations.

Registering from this table rather than from a list of literals is
what makes "must provide" checkable in an implementation's own tests;
see VerifyEssentialFuncs.



## Functions
### Func AllowOf
```go
func AllowOf[T any](d *Decision) []T
```
AllowOf returns all allow permissions on d matching type T. It uses d.Allow,
and so can be called once for a Decision: to extract several types, call Of
on the result of Allow.

### Func DenyExpr
```go
func DenyExpr(name string, args ...string) string
```
DenyExpr formats a negated permission expression "!name('arg1', ...)" as per
Expr.

### Func DenyOf
```go
func DenyOf[T any](d *Decision) []T
```
DenyOf returns all deny permissions on d matching type T. It uses d.Deny,
and so can be called once for a Decision.

### Func EssentialGroups
```go
func EssentialGroups() []string
```
EssentialGroups returns the groups of EssentialFuncs, in the order they
first appear.

### Func Expr
```go
func Expr(name string, args ...string) string
```
Expr formats a permission expression "name('arg1', 'arg2', ...)" with
arguments quoted so paths containing spaces, commas, parentheses or quotes
round-trip through Config.Compile.

### Func FileOps
```go
func FileOps() []string
```
FileOps returns the distinct kinds of filesystem access, in the order the
functions governing them appear in EssentialFuncs.

### Func KillSwitch
```go
func KillSwitch()
```
KillSwitch permanently disables all permission grants for the remainder of
the process. Once called, Decision.Allowed returns false, Decision.Allow
returns nil, Decision.Env returns nil, and Decision.Permits denies all
requests.

### Func KillSwitchActive
```go
func KillSwitchActive() bool
```
KillSwitchActive reports whether KillSwitch has been activated.

### Func Of
```go
func Of[T any](perms []Permission) []T
```
Of returns every Permission in perms that implements or has concrete type T.

### Func Register
```go
func Register[T Permission](r *Registry, key string, factory registry.New[T])
```
Register adapts a factory returning concrete type T (constrained to
implement Permission) and registers it into r under key.

### Func VerifyEssentialFuncs
```go
func VerifyEssentialFuncs(regs ...*Registry) error
```
VerifyEssentialFuncs reports whether regs, searched in order as
Config.Compile searches them, provides every function in EssentialFuncs,
returning an error wrapping ErrMissingEssentialFuncs and naming the ones it
does not.

Config.Compile calls it, so a program that compiles a configuration at all
has already been checked. It is exported for an implementation's own tests,
where it names what is missing without needing a configuration that happens
to use it.



## Types
### Type ActionMatch
```go
type ActionMatch struct {
	Command string   `yaml:"command,omitempty" json:"command,omitempty"`
	Program string   `yaml:"program,omitempty" json:"program,omitempty"`
	Args    []string `yaml:"args,omitempty" json:"args,omitempty"`
	Raw     string   `yaml:"-" json:"-"`
}
```
ActionMatch specifies how a command line (argv) is matched, either via
a single regular expression against the joined command line (Command),
or via per-token regular expressions for Program and Args. Command is an
unanchored search, so should use ^ and $ as needed, whereas Program and each
of Args must match the whole of their token. If Args is specified the number
of arguments must match exactly. Raw holds the original match text from the
configuration when unmarshaled from YAML or JSON.

### Methods

```go
func (m ActionMatch) MarshalJSON() ([]byte, error)
```
MarshalJSON encodes a Command-only match as a JSON string, or as an object
when Program or Args are set.


```go
func (m ActionMatch) MarshalYAML() (any, error)
```
MarshalYAML encodes a Command-only match as a scalar string, or as a mapping
when Program or Args are set.


```go
func (m *ActionMatch) UnmarshalJSON(data []byte) error
```
UnmarshalJSON decodes either a JSON string or a structured {"command" |
"program", "args"} object.


```go
func (m *ActionMatch) UnmarshalYAML(value *yaml.Node) error
```
UnmarshalYAML decodes either a scalar regex string or a structured {command
| program, args} mapping.




### Type ActionPermission
```go
type ActionPermission struct {
	// contains filtered or unexported fields
}
```
ActionPermission matches ActionRequest command lines or action names.
As for all regular expression permissions, patterns are unanchored searches:
use ^ and $ to match whole names. Empty patterns are rejected.

### Methods

```go
func (*ActionPermission) Kind() string
```
Kind returns KindAction.


```go
func (p *ActionPermission) Match(_ context.Context, req Request) (bool, string, error)
```
Match reports whether req.Name or strings.Join(req.Argv, " ") matches any
configured regex.


```go
func (r ActionPermission) Patterns() []string
```
Patterns returns a copy of the configured regular expression strings.


```go
func (r ActionPermission) Regexps() []*regexp.Regexp
```
Regexps returns a copy of the compiled regular expressions.




### Type ActionRequest
```go
type ActionRequest struct {
	Name string
	Argv []string
}
```
ActionRequest checks whether invoking Argv (or a named action) is permitted.

### Methods

```go
func (ActionRequest) Kind() string
```
Kind returns KindAction.




### Type ActionSpec
```go
type ActionSpec struct {
	Name        string      `yaml:"name,omitempty" json:"name,omitempty"`
	Match       ActionMatch `yaml:"match" json:"match"`
	Permissions []string    `yaml:"permissions,omitempty" json:"permissions,omitempty"`
}
```
ActionSpec defines a single action matcher and its associated permissions.
Name is optional and only required when another action references this
action by name or for diagnostics.

### Methods

```go
func (s ActionSpec) NameOrMatch() string
```
NameOrMatch returns s.Name if non-empty, or the text of the match for
anonymous actions.




### Type Config
```go
type Config struct {
	Permissions map[string][]string `yaml:"permissions,omitempty" json:"permissions,omitempty"`
	Deny        []ActionSpec        `yaml:"deny,omitempty" json:"deny,omitempty"`
	Allow       []ActionSpec        `yaml:"allow,omitempty" json:"allow,omitempty"`
}
```
Config defines named permission sets and allow/deny action rules.

### Functions

```go
func ParseJSON(data []byte, opts ...cmdjson.Option) (*Config, error)
```
ParseJSON strictly parses data into a Config, forwarding opts to
cmdjson.NewParser.


```go
func ParseJSONFiles(ctx context.Context, filenames []string, opts ...cmdjson.Option) (*Config, error)
```
ParseJSONFiles strictly parses one or more JSON config files into a Config,
forwarding opts to cmdjson.NewParser.


```go
func ParseYAML(spec []byte, opts ...cmdyaml.Option) (*Config, error)
```
ParseYAML strictly parses spec into a Config, forwarding opts to
cmdyaml.NewParser.


```go
func ParseYAMLFiles(ctx context.Context, filenames []string, opts ...cmdyaml.Option) (*Config, error)
```
ParseYAMLFiles strictly parses one or more YAML config files into a Config,
forwarding opts to cmdyaml.NewParser.



### Methods

```go
func (c *Config) AddAllow(actions ...ActionSpec)
```
AddAllow appends copies of one or more allow ActionSpecs to c.Allow.


```go
func (c *Config) AddAllowPermission(exprs ...string)
```
AddAllowPermission appends exprs to the Permissions of every action in
c.Allow.


```go
func (c *Config) AddDeny(actions ...ActionSpec)
```
AddDeny appends copies of one or more deny ActionSpecs to c.Deny.


```go
func (c *Config) AddPermission(name string, exprs ...string)
```
AddPermission appends exprs to the named permission set name, creating it if
it does not yet exist.


```go
func (c *Config) Clone() *Config
```
Clone returns a deep copy of c so a base Config can be extended per
invocation without mutating the original.


```go
func (c *Config) Compile(ctx context.Context, regs ...*Registry) (*Policy, error)
```
Compile validates and compiles c against regs in order. If no registries are
supplied, DefaultRegistry() and UnsupportedFuncs() are used, which is to say
a program that enforces only the environment and action functions.

The registries must between them provide every function in EssentialFuncs,
or an error wrapping ErrMissingEssentialFuncs is returned before anything
is compiled. The requirement is on the program rather than on the
configuration: a program that cannot enforce the essential vocabulary
should say so the first time it compiles anything, rather than at whichever
configuration first happens to use it. A program with no means of enforcing
part of it registers UnsupportedFuncs for those groups, and they are then
refused explicitly instead of being unimplemented silently.


```go
func (c *Config) MergePermissions(src map[string][]string)
```
MergePermissions copies any named permission sets from src into c, appending
expressions when a name already exists in c.


```go
func (c *Config) UseForAllAllow(names ...string)
```
UseForAllAllow appends use(names...) to the Permissions of every action in
c.Allow.


```go
func (c *Config) WriteJSON(w io.Writer) error
```
WriteJSON encodes c as formatted JSON to w.


```go
func (c *Config) WriteYAML(w io.Writer) error
```
WriteYAML encodes c as YAML to w.




### Type Decision
```go
type Decision struct {
	// contains filtered or unexported fields
}
```
Decision describes the outcome of Policy.CheckAction. It is opaque and
non-copyable, and the methods that are essential to running an action (Argv,
Env, Allow, Deny, Permits) can only be called once each, the other methods
(Allowed, Action, Reason) are considered informational and can be called
multiple times as can Expired. Second and subsequent calls to an 'expired'
method return nil. This behaviour prevents a Decision from being used
more than once and hence enables a kill switch that can disable all future
actions without concern for cached previous decisions.

A Decision is also disabled by KillSwitch, which is process-wide and cannot
be undone. Once the KillSwitch is activated all future decisions are created
as immediately expired.

### Methods

```go
func (d *Decision) Action() string
```
Action returns the matched action name, if any.


```go
func (d *Decision) Allow() []Permission
```
Allow returns a copy of the granted allow permissions for the matched
action. AllowOf consumes it.


```go
func (d *Decision) Allowed() bool
```
Allowed reports whether the requested action is permitted.


```go
func (d *Decision) Argv() []string
```
Argv returns a copy of the requested command line.


```go
func (d *Decision) Deny() []Permission
```
Deny returns a copy of the deny permissions for the matched action. DenyOf
consumes it.


```go
func (d *Decision) Env() []string
```
Env returns a copy of the resolved environment for the command.


```go
func (d *Decision) Expired() bool
```
Expired reports whether the Decision is already expired — because it
was denied, any of Argv, Env, Allow, Deny or Permits has been called, or
KillSwitch has been activated — leaving its state-bearing methods unusable.
Allowed, Action and Reason are informational and can each still be called
once.


```go
func (d *Decision) Permits(ctx context.Context, req Request) (bool, string, error)
```
Permits reports whether req is permitted by the deny and allow rules carried
on d, returning the matching reason. As it may be called once, it answers
for a single request.


```go
func (d *Decision) Reason() string
```
Reason returns the explanation or matched rule for the decision.




### Type EnvAllowPermission
```go
type EnvAllowPermission struct {
	// contains filtered or unexported fields
}
```
EnvAllowPermission matches EnvRequest names to include from the host env.

### Methods

```go
func (*EnvAllowPermission) Kind() string
```
Kind returns KindEnv.


```go
func (p *EnvAllowPermission) Match(_ context.Context, req Request) (bool, string, error)
```
Match reports whether req.Name matches any configured regex.


```go
func (r EnvAllowPermission) Patterns() []string
```
Patterns returns a copy of the configured regular expression strings.


```go
func (r EnvAllowPermission) Regexps() []*regexp.Regexp
```
Regexps returns a copy of the compiled regular expressions.




### Type EnvFilePermission
```go
type EnvFilePermission struct {
	// contains filtered or unexported fields
}
```
EnvFilePermission loads environment variables from one or more .env files
using cmdutil/envfile. The files are read once, when the configuration is
compiled, so later changes to them are not seen by the resulting Policy.

### Methods

```go
func (p *EnvFilePermission) ApplyEnv(env map[string]string)
```
ApplyEnv sets all variables loaded from the configured .env files in env.


```go
func (p *EnvFilePermission) Files() []string
```
Files returns a copy of the configured .env file paths.


```go
func (*EnvFilePermission) Kind() string
```
Kind returns KindEnv.


```go
func (*EnvFilePermission) Match(context.Context, Request) (bool, string, error)
```
Match returns false; EnvFilePermission applies loaded values via ApplyEnv.


```go
func (p *EnvFilePermission) Vars() map[string]string
```
Vars returns a copy of the variables loaded from the .env files.




### Type EnvRemovePermission
```go
type EnvRemovePermission struct {
	// contains filtered or unexported fields
}
```
EnvRemovePermission matches EnvRequest names to strip from the environment.

### Methods

```go
func (*EnvRemovePermission) Kind() string
```
Kind returns KindEnv.


```go
func (p *EnvRemovePermission) Match(_ context.Context, req Request) (bool, string, error)
```
Match reports whether req.Name matches any configured regex.


```go
func (r EnvRemovePermission) Patterns() []string
```
Patterns returns a copy of the configured regular expression strings.


```go
func (r EnvRemovePermission) Regexps() []*regexp.Regexp
```
Regexps returns a copy of the compiled regular expressions.




### Type EnvRequest
```go
type EnvRequest struct{ Name string }
```
EnvRequest checks whether an environment variable named Name is permitted.

### Methods

```go
func (EnvRequest) Kind() string
```
Kind returns KindEnv.




### Type EnvSetPermission
```go
type EnvSetPermission struct {
	// contains filtered or unexported fields
}
```
EnvSetPermission sets explicit KEY=VALUE environment entries for an action.

### Methods

```go
func (p *EnvSetPermission) ApplyEnv(env map[string]string)
```
ApplyEnv sets all configured KEY=VALUE pairs in env.


```go
func (*EnvSetPermission) Kind() string
```
Kind returns KindEnv.


```go
func (*EnvSetPermission) Match(context.Context, Request) (bool, string, error)
```
Match returns false; EnvSetPermission applies explicit values via ApplyEnv.


```go
func (p *EnvSetPermission) Vars() map[string]string
```
Vars returns a copy of the configured KEY=VALUE map.




### Type EnvSetter
```go
type EnvSetter interface {
	ApplyEnv(env map[string]string)
}
```
EnvSetter is optionally implemented by Permission types that inject or
override environment variables when filtering an action's environment.


### Type EssentialFunc
```go
type EssentialFunc struct {
	// Name is the function name as it is written in a configuration.
	Name string
	// Kind is the kind of request the permissions it compiles must report, and
	// so the only kind of request they will ever be asked about.
	Kind string
	// Group is the dimension the function belongs to, one of the Group
	// constants.
	Group string
	// Builtin reports whether this package provides the function itself, via
	// DefaultRegistry, rather than leaving it to a platform implementation.
	Builtin bool
	// Regex reports whether each argument is a regular expression (parsed via
	// ParseFileRegex).
	Regex bool
}
```
EssentialFunc describes one function of the essential vocabulary:
a permission function that every program compiling a configuration must
provide, whether by enforcing it or by refusing it explicitly.

### Functions

```go
func EssentialFuncsIn(groups ...string) []EssentialFunc
```
EssentialFuncsIn returns the functions of EssentialFuncs belonging to any of
groups, in the order they appear in the table, or all of them if no group is
named. It panics for a group that does not exist, which is a mistake in the
program rather than in a configuration.


```go
func FileFuncs() []EssentialFunc
```
FileFuncs returns the essential filesystem permission functions. See
EssentialFuncs for the contract they are part of, and FileRequest for what
the permissions they compile are asked.




### Type FileGlob
```go
type FileGlob struct {
	// contains filtered or unexported fields
}
```
FileGlob represents a parsed glob pattern for read_glob or write_glob.
A trailing /** matches an entire directory tree; otherwise the base element
is a single-directory path.Match pattern (or an exact filename).

### Functions

```go
func ParseFileGlob(pattern string) (FileGlob, error)
```
ParseFileGlob parses an absolute file glob pattern. Paths are slash
separated, and a caller on a platform that does otherwise converts them,
for example with filepath.ToSlash.

Supported forms:
  - /dir/** — the directory /dir and everything below it (Subtree() ==
    true).
  - /dir/*.log — files in /dir matching a single-directory path.Match
    pattern.
  - /dir/file — an exact file path.

Relative paths, paths that are not clean (such as those with a trailing
slash, a "." or ".." element, or repeated slashes), wildcards in directory
components, and "**" anywhere other than a trailing "/**" are rejected with
ErrInvalidFileGlob.



### Methods

```go
func (g FileGlob) Dir() string
```
Dir returns the cleaned directory path of the glob.


```go
func (g FileGlob) Matches(p string) bool
```
Matches reports whether path.Clean(p) is matched by g.


```go
func (g FileGlob) Pattern() string
```
Pattern returns the single-directory filename pattern, or "" for a subtree.


```go
func (g FileGlob) Regex() string
```
Regex returns an anchored POSIX-ERE-compatible regular expression equivalent
to g (matching cleaned paths). A subtree is matched with (/[^/]*)* rather
than .* since the latter does not match a newline in some dialects, and a
path containing one would then escape a rule that denies the tree.


```go
func (g FileGlob) String() string
```
String returns the original pattern string.


```go
func (g FileGlob) Subtree() bool
```
Subtree reports whether g matches an entire directory tree (/**).




### Type FileRegex
```go
type FileRegex struct {
	// contains filtered or unexported fields
}
```
FileRegex represents a compiled regular expression for read_regex,
write_regex or exec_regex. It must match the whole of a cleaned path,
so that a pattern such as /tmp does not also match /var/tmpfoo or
/home/x/tmp/y.

### Functions

```go
func ParseFileRegex(pattern string) (FileRegex, error)
```
ParseFileRegex compiles pattern as a FileRegex.



### Methods

```go
func (r FileRegex) Matches(p string) bool
```
Matches reports whether path.Clean(p) matches r.


```go
func (r FileRegex) Regexp() *regexp.Regexp
```
Regexp returns the compiled *regexp.Regexp, which is the original expression
anchored at both ends.


```go
func (r FileRegex) String() string
```
String returns the original regular expression string.




### Type FileRegexPermission
```go
type FileRegexPermission struct {
	// contains filtered or unexported fields
}
```
FileRegexPermission matches FileRequest paths (for KindFileRead or
KindFileWrite) against compiled regular expressions.

### Methods

```go
func (p *FileRegexPermission) Kind() string
```
Kind returns the file operation kind (KindFileRead or KindFileWrite).


```go
func (p *FileRegexPermission) Match(_ context.Context, req Request) (bool, string, error)
```
Match reports whether filepath.Clean(req.Path) matches any configured regex
when req is a FileRequest with matching Op.


```go
func (r FileRegexPermission) Patterns() []string
```
Patterns returns a copy of the configured regular expression strings.


```go
func (r FileRegexPermission) Regexps() []*regexp.Regexp
```
Regexps returns a copy of the compiled regular expressions.




### Type FileRequest
```go
type FileRequest struct {
	Op   string
	Path string
}
```
FileRequest asks whether Path may be accessed in the manner named by Op,
which must be one of KindFileRead, KindFileWrite or KindFileExec.

Path is the path as the caller has it. An implementation that matches
resolved paths is expected to resolve it, since a request about a path and a
request about a link to that path are the same request.

### Methods

```go
func (r FileRequest) Kind() string
```
Kind returns Op, so that a request is only ever evaluated against
permissions governing the same kind of access.




### Type NetRequest
```go
type NetRequest struct {
	Network string
	Host    string
	Port    int
}
```
NetRequest asks whether an outbound connection to Host on Port may be made.

Host is the host as the caller has it, which is whatever the confined
program asked for: an address, or a name if the mechanism sees names.
Network is NetTCP or NetUDP, or empty where the mechanism does not
distinguish them.

### Methods

```go
func (NetRequest) Kind() string
```
Kind returns KindNetConnect.




### Type NetTarget
```go
type NetTarget struct {
	// Network is NetTCP, NetUDP, or empty for either.
	Network string
	// Host is the host the target names, or "*" for any host.
	Host string
	// Port is the port the target names, or 0 for any port.
	Port int
}
```
NetTarget is one parsed argument of net_connect: the set of connections one
expression permits.

It is shared so that a target means the same thing wherever it is enforced.
Matching is by host as written, compared as an address where both sides
are addresses, and never by resolving a name: a rule written against a
name and a connection made to an address it resolves to do not match,
because what a name resolves to is not something a policy can pin down.
A policy that must hold is written against addresses, which is also the form
most mechanisms enforce in.

### Functions

```go
func ParseNetTarget(s string) (NetTarget, error)
```
ParseNetTarget parses a target of the form [network://]host:port, where
network is tcp or udp and may be omitted to mean either, host may be "*"
to mean any host, and port may be "*" to mean any port. An IPv6 address is
written in brackets, as elsewhere in the standard library.

    127.0.0.1:8080        the proxy on the loopback interface
    tcp://10.0.0.0:443    one address, over TCP only
    api.example.com:443   one name, as the caller would write it
    [::1]:*               any port on the IPv6 loopback address
    *:53                  one port anywhere



### Methods

```go
func (t NetTarget) Addr() (netip.Addr, bool)
```
Addr returns the address the target names, and whether it names one at all
rather than a host name or any host. An implementation that can only enforce
addresses uses it to reject a target it would otherwise have to ignore.


```go
func (t NetTarget) AnyHost() bool
```
AnyHost reports whether the target names every host.


```go
func (t NetTarget) AnyPort() bool
```
AnyPort reports whether the target names every port.


```go
func (t NetTarget) IsLoopback() bool
```
IsLoopback reports whether the target names the loopback interface,
by address or by the name reserved for it. It is here because confining a
process to a proxy on the loopback interface is the case every mechanism can
express and several can express only.


```go
func (t NetTarget) Matches(req NetRequest) bool
```
Matches reports whether req is one of the connections the target permits.
A request that does not name a network matches a target for either,
and hosts are compared as written (addresses in canonical notation),
so a deny rule only stops connections whose caller has normalised the host.


```go
func (t NetTarget) String() string
```
String renders the target in the form ParseNetTarget accepts, which is
how it is reported in diagnostics and in the record of what a command was
granted.




### Type Permission
```go
type Permission interface {
	Kind() string
	Match(ctx context.Context, req Request) (matched bool, reason string, err error)
}
```
Permission is a compiled permission rule created by a PermissionFactory from
a function expression in a Config. Polarity (allow vs. deny) is tracked by
the evaluator so implementations only report whether they match req.


### Type PermissionFactory
```go
type PermissionFactory = registry.New[Permission]
```
PermissionFactory constructs a Permission from parsed string arguments.


### Type Policy
```go
type Policy struct {
	// contains filtered or unexported fields
}
```
Policy is a compiled configuration ready to evaluate actions, environments,
and system-interaction permissions. The zero value, and a nil Policy,
permit nothing, as does any Policy once KillSwitch has been called.

### Methods

```go
func (p *Policy) CheckAction(ctx context.Context, argv, environ []string) (*Decision, error)
```
CheckAction evaluates argv against the policy's deny actions and then its
allow actions, returning a Decision containing the requested argv, filtered
environment, and granted/denied Permission instances. Denied decisions
(including when KillSwitch is active) are returned already expired.




### Type Registry
```go
type Registry = registry.T[Permission]
```
Registry maps permission function names (such as "read_glob" or "env_rm") to
factories that compile them from parsed string arguments.

### Functions

```go
func DefaultRegistry() *Registry
```
DefaultRegistry returns a clone of the built-in registry pre-populated
with the standard permission functions (action, env_allow, env_rm, env_set,
env_file).


```go
func RegistryOf[T Permission](r *registry.T[T]) *Registry
```
RegistryOf adapts a typed *registry.T[T] (where T implements Permission)
into a *Registry so it can be passed to Config.Compile alongside other
registries.


```go
func UnsupportedFuncs(groups ...string) *Registry
```
UnsupportedFuncs returns a registry providing the essential functions of
each named group as a refusal, for a program that has no way to enforce
them: a tool that filters environments, or one that only decides whether
a command may run at all. With no group named it refuses every group this
package does not implement itself, which is what a program enforcing nothing
should register. It panics for a group that does not exist.

It satisfies Config.Compile's requirement without pretending to enforce
anything. A configuration that uses one of the functions is then rejected
with ErrFuncUnsupported, which says that this program cannot carry out the
rule, rather than with the unknown-function error, which would suggest the
rule was misspelled.

Registries are searched in order, so a program that implements one group and
not another passes its own registry first and names only the groups it is
declining:

    cfg.Compile(ctx, permissions.DefaultRegistry(), myFileFuncs(),
    	permissions.UnsupportedFuncs(permissions.GroupNet))




### Type Request
```go
type Request interface {
	Kind() string
}
```
Request represents a system interaction or environment check evaluated
against compiled permissions.


### Type SignalRequest
```go
type SignalRequest struct {
	Target string
}
```
SignalRequest asks whether a signal may be sent to a process that has the
relationship Target, one of ToSelf, ToGroupMember or ToOutsider, to the
confined process.

### Methods

```go
func (SignalRequest) Kind() string
```
Kind returns KindSignal.




### Type SignalTarget
```go
type SignalTarget string
```
SignalTarget names the processes a signal permission covers, relative to the
confined process, which is the only frame of reference a configuration has.
It is one of the Signal constants.

There is one per permission rather than a list because the targets form
a lattice - self within process-group, process-group and others together
making up any - so that every combination is already another target.
Several rules may still be written, and are combined as rules always are.

### Constants
### SignalNone, SignalAny, SignalSelf, SignalProcessGroup, SignalOthers
```go
const (
	// SignalNone permits signalling no process. It is the same as having no
	// signal permission, and is accepted so that a configuration can say so
	// explicitly.
	SignalNone SignalTarget = "none"
	// SignalAny permits signalling any process, including the confined process
	// itself.
	SignalAny SignalTarget = "any"
	// SignalSelf permits signalling the confined process itself.
	SignalSelf SignalTarget = "self"
	// SignalProcessGroup permits signalling the processes in the confined
	// process's process group, which includes the process itself.
	SignalProcessGroup SignalTarget = "process-group"
	// SignalOthers permits signalling any process other than the confined
	// process itself, whether or not it is in the same process group.
	SignalOthers SignalTarget = "others"
)
```



### Functions

```go
func ParseSignalTarget(arg string) (SignalTarget, error)
```
ParseSignalTarget validates the argument of a signal expression, which
must be one of the Signal constants. An implementation that cannot enforce
the target it names, for example because its mechanism has no notion of a
process group, rejects the configuration rather than enforcing less than was
written.



### Methods

```go
func (t SignalTarget) Matches(req SignalRequest) bool
```
Matches reports whether req is a signal that the target permits.


```go
func (t SignalTarget) String() string
```
String returns the target as it is written in a configuration.






## Examples
### [ExampleRegister](https://pkg.go.dev/cloudeng.io/cmdutil/permissions?tab=doc#example-Register)






## Configuration

A configuration describes which commands may be run and, for each, what it may
do. It can be written in YAML or JSON, is parsed strictly (unknown fields are
errors) with `ParseYAML`, `ParseYAMLFiles`, `ParseJSON` or `ParseJSONFiles`,
and is turned into a `Policy` by `Config.Compile`.

Everything is denied unless a rule allows it: a configuration with no rules
permits no command, an allowed command with no permissions has an empty
environment and no access to files or the network, and a request that no
allow rule matches is denied.

```yaml
permissions:                        # optional: named, reusable sets of permissions
  go-env:
    - env_allow('^PATH$', '^GOPATH$')
    - env_rm('^AWS_.*$')

deny:                               # evaluated first; a match always denies
  - name: no-push
    match: '^git\s+push\b'
allow:
  - name: inspect
    match: '^mytool\s+inspect(\s+.*)?$'
    permissions:
      - use('go-env')
      - action('^git\s+status$')
      - env_set('MODE=sandboxed')
      - read_glob('/usr/share/doc/**')
      - net_connect('127.0.0.1:8080')
      - signal(process-group)
```

### Structure

| Field | Type | Description |
|-------|------|-------------|
| `permissions` | map of name to list of expressions | Named permission sets, referenced with `use(...)`. Optional. |
| `deny` | list of actions | Commands that are always denied. They have no `permissions`. |
| `allow` | list of actions | Commands that are allowed, and what each may do. |

Each action has:

| Field | Description |
|-------|-------------|
| `name` | Optional, but must be unique across `deny` and `allow` if present. It is reported in the `Decision` and may be matched by `action(...)`. |
| `match` | How the command line is matched, see below. Required. |
| `permissions` | A list of permission expressions. Allowed on `allow` actions only; supplying them on a `deny` action is an error, as is any other configuration that would be silently ignored. |

### Matching commands

`match` is either a string or a mapping, and all patterns are Go
[regular expressions](https://pkg.go.dev/regexp/syntax).

| Form | Meaning |
|------|---------|
| `match: '^git\s+status$'` | `command`: an unanchored search of the command line, which is the arguments joined by single spaces. Use `^` and `$` to match the whole line. |
| `match: {program: '...', args: ['...', ...]}` | `program` must match the whole of `argv[0]` and each of `args` the whole of the corresponding argument, so `program: git` does not match `/usr/bin/git` or `digit`. If `args` is given the number of arguments must be the same; `args: []` allows none. If it is omitted any arguments are accepted. |

`command` cannot be combined with `program` or `args`. Because the command line
is joined with spaces, `["git", "status --x"]` and `["git", "status", "--x"]`
are indistinguishable to `command`; use `program` and `args` where token
boundaries matter. The same applies to JSON, where `match` is a string or an
object with the same fields.

### Permission expressions

A permission is written as a function call, optionally prefixed by `!`:

```
[!]function(arg, arg, ...)
```

Arguments are single-quoted, double-quoted or unquoted tokens that contain no
commas, parentheses or quotes. Within quotes `\\` and an escaped quote stand
for a single character, whereas other escapes such as `\s` and `\.` are
preserved for the regular expression, so a literal backslash in a pattern is
written with four backslashes. Quote expressions in YAML as needed.

`!` inverts the meaning of the permission: `action('^git\s+push')` grants
running that command from this action, whereas `!action('^git\s+push')` denies
it. A deny always takes precedence over an allow. Expressions that set values
(`env_set` and `env_file`) cannot be negated.

`use('name', ...)` includes the permissions of other named sets. References may
be nested but not cyclic, and `use` cannot be negated.

### Functions

Each function has a kind, which determines the requests it is asked about.
Regular expression arguments to `action`, `env_allow` and `env_rm` are
unanchored searches and must not be empty. The file `_regex` functions must
match the whole of the cleaned path, so `read_regex('/tmp')` does not also
permit `/var/tmpfoo`.

| Function | Kind | Arguments | Meaning |
|----------|------|-----------|---------|
| `action` | action | regular expressions | The commands this action may itself run, matched against the command line or an action name. |
| `env_allow` | env | regular expressions | Environment variable names that are passed through from the host. Variables not matched are dropped. |
| `env_rm` | env | regular expressions | Environment variable names that are always removed. It is a deny by default, so `!env_rm` allows rather than removes. |
| `env_set` | env | `KEY=VALUE` | Variables set, or overridden, in the resulting environment. |
| `env_file` | env | file names | Variables loaded from `.env` files, read once when the configuration is compiled. |
| `read_glob` | file-read | absolute globs | Reading a single file (`/etc/hosts`), a directory tree (`/dir/**`), or a single-directory `path.Match` subset (`/var/log/*.log`). Globs are slash separated and must be clean paths: a trailing slash, `.` or `..` is an error. |
| `read_regex` | file-read | regular expressions | Reading paths whose cleaned form matches a regular expression. |
| `write_glob` | file-write | absolute globs | Creating, modifying or removing a single file, a directory tree (`/dir/**`), or a single-directory `path.Match` subset. |
| `write_regex` | file-write | regular expressions | Creating, modifying or removing paths whose cleaned form matches a regular expression. |
| `exec_glob` | file-exec | absolute globs | Executing a single file, anything in a directory tree (`/dir/**`), or a single-directory `path.Match` subset. |
| `exec_regex` | file-exec | regular expressions | Executing paths whose cleaned form matches a regular expression. |
| `signal` | signal | one target | Signalling processes, relative to the confined process: `none`, `any`, `self`, `process-group` or `others`, see below. |
| `net_connect` | net-connect | `[network://]host:port` | Outbound connections. `network` is `tcp` or `udp` and defaults to both, `host` may be `*` and `port` may be `*`; IPv6 addresses are bracketed, as in `[::1]:443`. |

The `signal` targets name which processes may be sent a signal:

| Target | Permits signalling |
|--------|--------------------|
| `none` | no process; the same as having no `signal` permission. |
| `any` | any process, including the confined process itself. |
| `self` | the confined process itself. |
| `process-group` | the processes in the confined process's process group, which includes itself. |
| `others` | any process other than the confined process itself, whether or not it is in its process group. |

Exactly one target is given, since the targets already form a lattice: `self`
is within `process-group`, and `process-group` and `others` together make up
`any`, so any combination is another target. Several `signal` rules may be
written, and `!signal(others)` denies signalling anything but the process
itself. A
request describes the process being signalled by exactly one relationship to the
confined process: itself (`ToSelf`), another member of its process group
(`ToGroupMember`) or a process outside it (`ToOutsider`).

The environment of an allowed command is the host environment reduced to the
variables matching an `env_allow` and no `env_rm`, with the `env_set` and
`env_file` values then applied in the order written.

The `action` and `env` functions are implemented by this package, and are
provided by `DefaultRegistry`. The file and network functions are essential
but not implemented here: they are the vocabulary that a program or platform
enforcing them, for example with an operating system sandbox, must provide, so
that one configuration means the same thing everywhere. `Config.Compile`
requires every essential function (`EssentialFuncs`) to be provided by the
registries it is given, and a program that cannot enforce some of them says so
by including `UnsupportedFuncs`, in which case a configuration using one is
refused with `ErrFuncUnsupported` rather than being accepted and ignored.
Additional functions may be added by registering them in a `Registry`.

### Evaluation

`Policy.CheckAction` evaluates a command line, and the host environment, in
the following order:

1. The `deny` actions, in order. The first match denies the command.
2. The `allow` actions, in order. The first match allows it, and its
   permissions are compiled into the returned `Decision` together with the
   filtered environment.
3. Otherwise the command is denied.

Each method of a `Decision` can be called once only, in any order; a later call
returns the zero value, or for `Permits` a denial, and `Expired` reports when
the decision is denied or `Argv`, `Env`, `Allow`, `Deny` or `Permits` has been
used (`Allowed`, `Action` and `Reason` are informational). `KillSwitch` disables
every `Decision` in the process, permanently.
`Decision.Permits` answers one further request, such as an `ActionRequest`,
`FileRequest` or `NetRequest`: any matching deny permission denies it, otherwise
any matching allow permission permits it, and otherwise it is denied.

