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
a command's access to the system, and is the unit a program implements
or declines as a whole: an implementation that enforced read_fs but not
write_fs would accept configurations whose writes it was never going to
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

### FuncReadFS, FuncReadFile, FuncWriteFS, FuncWriteFile, FuncExecFS, FuncExecFile
```go
const (
	FuncReadFS    = "read_fs"
	FuncReadFile  = "read_file"
	FuncWriteFS   = "write_fs"
	FuncWriteFile = "write_file"
	FuncExecFS    = "exec_fs"
	FuncExecFile  = "exec_file"
)
```
The canonical names of the filesystem permission functions. They are part
of the essential vocabulary, so a platform implementation must register
all of them and a configuration naming one is either enforced as written or
refused, never accepted and ignored. See EssentialFuncs.

The _fs forms name a directory and everything below it; the _file forms
name exactly one path. Both take one or more absolute paths, and an
implementation is expected to reject a relative one when the configuration
is compiled rather than when a command is run.

### NetTCP, NetUDP
```go
const (
	NetTCP = "tcp"
	NetUDP = "udp"
)
```
The transport protocols a target may name. A target that names neither
matches both, which is what a configuration usually means.

### SignalNone, SignalAny, SignalSelf, SignalProcessGroup, SignalOthers
```go
const (
	// SignalNone permits signalling no process. It is the same as having no
	// signal permission, and is accepted so that a configuration can say so
	// explicitly. It cannot be combined with other targets.
	SignalNone = "none"
	// SignalAny permits signalling any process, including the confined process
	// itself.
	SignalAny = "any"
	// SignalSelf permits signalling the confined process itself.
	SignalSelf = "self"
	// SignalProcessGroup permits signalling the processes in the confined
	// process's process group, which includes the process itself.
	SignalProcessGroup = "process-group"
	// SignalOthers permits signalling any process other than the confined
	// process itself, whether or not it is in the same process group.
	SignalOthers = "others"
)
```
The processes a signal permission may name, as they are written in a
configuration. They are relative to the confined process, which is the only
frame of reference a configuration has.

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
It takes one or more of the targets below, and is part of the essential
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
ErrInvalidSignalTarget is returned by ParseSignalTargets for a target it
cannot parse.

### EssentialFuncs
```go
EssentialFuncs = []EssentialFunc{
	{Name: FuncAction, Kind: KindAction, Group: GroupAction, Builtin: true},

	{Name: FuncEnvAllow, Kind: KindEnv, Group: GroupEnv, Builtin: true},
	{Name: FuncEnvRemove, Kind: KindEnv, Group: GroupEnv, Builtin: true},
	{Name: FuncEnvSet, Kind: KindEnv, Group: GroupEnv, Builtin: true},
	{Name: FuncEnvFile, Kind: KindEnv, Group: GroupEnv, Builtin: true},

	{Name: FuncReadFS, Kind: KindFileRead, Group: GroupFile, Subtree: true},
	{Name: FuncReadFile, Kind: KindFileRead, Group: GroupFile},
	{Name: FuncWriteFS, Kind: KindFileWrite, Group: GroupFile, Subtree: true},
	{Name: FuncWriteFile, Kind: KindFileWrite, Group: GroupFile},
	{Name: FuncExecFS, Kind: KindFileExec, Group: GroupFile, Subtree: true},
	{Name: FuncExecFile, Kind: KindFileExec, Group: GroupFile},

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
func AllowOf[T any](d Decision) []T
```
AllowOf returns all allow permissions on d matching type T.

### Func DenyOf
```go
func DenyOf[T any](d Decision) []T
```
DenyOf returns all deny permissions on d matching type T.

### Func EssentialGroups
```go
func EssentialGroups() []string
```
EssentialGroups returns the groups of EssentialFuncs, in the order they
first appear.

### Func FileOps
```go
func FileOps() []string
```
FileOps returns the distinct kinds of filesystem access, in the order the
functions governing them appear in EssentialFuncs.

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
}
```
ActionMatch specifies how a command line (argv) is matched, either via
a single regular expression against the joined command line (Command),
or via per-token regular expressions for Program and Args. Command is an
unanchored search, so should use ^ and $ as needed, whereas Program and each
of Args must match the whole of their token. If Args is specified the number
of arguments must match exactly.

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


### Type ActionsConfig
```go
type ActionsConfig struct {
	Deny  []ActionSpec `yaml:"deny,omitempty" json:"deny,omitempty"`
	Allow []ActionSpec `yaml:"allow,omitempty" json:"allow,omitempty"`
}
```
ActionsConfig groups deny and allow action specifications.


### Type Config
```go
type Config struct {
	Permissions map[string][]string `yaml:"permissions,omitempty" json:"permissions,omitempty"`
	Actions     ActionsConfig       `yaml:"actions" json:"actions"`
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
	Allowed bool
	Action  string       // matched action name, if any
	Argv    []string     // requested command line
	Env     []string     // resolved environment for Argv
	Reason  string       // explanation or matched rule
	Allow   []Permission // granted allow permissions for the matched action
	Deny    []Permission // deny permissions for the matched action
}
```
Decision describes the outcome of Policy.CheckAction or PermissionSet.Check.

### Methods

```go
func (d Decision) Check(ctx context.Context, req Request) (Decision, error)
```
Check evaluates req against the Allow and Deny permissions carried on d.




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
	// Subtree reports whether each argument names a tree rather than an exact
	// value. It distinguishes the _fs forms of the filesystem functions from
	// the _file forms, and is meaningless for the other groups.
	Subtree bool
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


### Type PermissionSet
```go
type PermissionSet struct {
	Deny  RuleList
	Allow RuleList
}
```
PermissionSet holds the compiled deny and allow rules for an action or named
permission set.

### Methods

```go
func (ps *PermissionSet) Check(ctx context.Context, req Request) (Decision, error)
```
Check evaluates req using the same Evaluate surface for Deny and then Allow:
any Deny match denies the request; otherwise any Allow match permits it.


```go
func (ps *PermissionSet) FilterEnv(ctx context.Context, environ []string) ([]string, error)
```
FilterEnv filters environ ("KEY=VALUE") by evaluating each variable name
against Deny then Allow for KindEnv, and then applying any EnvSetter rules
(such as env_set) in order.




### Type Policy
```go
type Policy struct {
	// contains filtered or unexported fields
}
```
Policy is a compiled configuration ready to evaluate actions, environments,
and system-interaction permissions.

### Methods

```go
func (p *Policy) CheckAction(ctx context.Context, argv, environ []string) (Decision, error)
```
CheckAction evaluates argv against the policy's deny actions and then its
allow actions, returning a Decision containing the requested Argv, filtered
Env, and granted/denied Permission instances.




### Type Registry
```go
type Registry = registry.T[Permission]
```
Registry maps permission function names (such as "read_fs" or "env_rm") to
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


### Type RuleList
```go
type RuleList struct {
	Rules []Permission
}
```
RuleList holds compiled Permission instances evaluated uniformly for either
a deny or an allow pass.

### Methods

```go
func (rl RuleList) Evaluate(ctx context.Context, req Request) (bool, string, error)
```
Evaluate checks req against every rule matching req.Kind() in rl, returning
true and the matching reason on the first match.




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




### Type SignalTargets
```go
type SignalTargets []string
```
SignalTargets is the set of processes that one signal expression permits:
the validated, canonical targets of its arguments, in the order written and
without duplicates. It is empty for SignalNone.

It is shared so that the targets mean the same thing wherever they are
enforced. An implementation that cannot enforce one of them, for example
because its mechanism has no notion of a process group, rejects the
configuration rather than enforcing less than was written.

### Functions

```go
func ParseSignalTargets(args ...string) (SignalTargets, error)
```
ParseSignalTargets validates the arguments of a signal expression, each of
which must be one of SignalNone, SignalAny, SignalSelf, SignalProcessGroup
or SignalOthers.



### Methods

```go
func (t SignalTargets) Includes(target string) bool
```
Includes reports whether the target, one of the Signal constants other than
SignalNone, was named.


```go
func (t SignalTargets) Matches(req SignalRequest) bool
```
Matches reports whether req is a signal that the targets permit.


```go
func (t SignalTargets) String() string
```
String renders the targets as they are written in a configuration.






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

actions:
  deny:                             # evaluated first; a match always denies
    - name: no-push
      match: '^git\s+push\b'
  allow:
    - name: inspect
      match: '^mytool\s+inspect(\s+.*)?$'
      permissions:
        - use('go-env')
        - action('^git\s+status$')
        - env_set('MODE=sandboxed')
        - read_fs('/usr/share/doc')
        - net_connect('127.0.0.1:8080')
        - signal(self, process-group)
```

### Structure

| Field | Type | Description |
|-------|------|-------------|
| `permissions` | map of name to list of expressions | Named permission sets, referenced with `use(...)`. Optional. |
| `actions.deny` | list of actions | Commands that are always denied. They have no `permissions`. |
| `actions.allow` | list of actions | Commands that are allowed, and what each may do. |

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
Regular expression arguments are unanchored searches and must not be empty.

| Function | Kind | Arguments | Meaning |
|----------|------|-----------|---------|
| `action` | action | regular expressions | The commands this action may itself run, matched against the command line or an action name. |
| `env_allow` | env | regular expressions | Environment variable names that are passed through from the host. Variables not matched are dropped. |
| `env_rm` | env | regular expressions | Environment variable names that are always removed. It is a deny by default, so `!env_rm` allows rather than removes. |
| `env_set` | env | `KEY=VALUE` | Variables set, or overridden, in the resulting environment. |
| `env_file` | env | file names | Variables loaded from `.env` files, read once when the configuration is compiled. |
| `read_fs`, `read_file` | file-read | absolute paths | Reading a directory tree (`_fs`) or exactly one path (`_file`). |
| `write_fs`, `write_file` | file-write | absolute paths | Creating, modifying or removing a tree or one path. |
| `exec_fs`, `exec_file` | file-exec | absolute paths | Executing anything within a tree or one path. |
| `signal` | signal | targets | Signalling processes, relative to the confined process: `none`, `any`, `self`, `process-group` or `others`, see below. |
| `net_connect` | net-connect | `[network://]host:port` | Outbound connections. `network` is `tcp` or `udp` and defaults to both, `host` may be `*` and `port` may be `*`; IPv6 addresses are bracketed, as in `[::1]:443`. |

The `signal` targets name which processes may be sent a signal:

| Target | Permits signalling |
|--------|--------------------|
| `none` | no process; the same as having no `signal` permission, and cannot be combined with other targets. |
| `any` | any process, including the confined process itself. |
| `self` | the confined process itself. |
| `process-group` | the processes in the confined process's process group, which includes itself. |
| `others` | any process other than the confined process itself, whether or not it is in its process group. |

Several targets may be given, `signal(self, others)` being the same as `any`,
and `!signal(others)` denies signalling anything but the process itself. A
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

The `Decision` can then be asked about further requests, such as `ActionRequest`,
`FileRequest` or `NetRequest`, with `Decision.Check`: any matching deny
permission denies the request, otherwise any matching allow permission permits
it, and otherwise it is denied.

