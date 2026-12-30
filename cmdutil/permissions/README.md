# Package [cloudeng.io/cmdutil/permissions](https://pkg.go.dev/cloudeng.io/cmdutil/permissions?tab=doc)

```go
import cloudeng.io/cmdutil/permissions
```

Package permissions provides a configurable, extensible permissions
framework for matching command-line actions, filtering environments,
and evaluating system-interaction permissions against one or more
cmdutil/registry instances.

## Constants
### FuncAction, FuncEnvNew, FuncEnvAllow, FuncEnvRemove, FuncEnvSet, FuncEnvFile
```go
const (
	FuncAction    = "action"
	FuncEnvNew    = "env_new"
	FuncEnvAllow  = "env_allow"
	FuncEnvRemove = "env_rm"
	FuncEnvSet    = "env_set"
	FuncEnvFile   = "env_file"
)
```
The canonical names of the essential action permission function and the
built-in environment functions. FuncAction is part of the essential
vocabulary implemented externally; the FuncEnv* functions are handled
directly by Config.Compile and Policy.CheckAction.

### GroupAction, GroupFile, GroupNet, GroupSignal
```go
const (
	// GroupAction is the function by which one action invokes another.
	GroupAction = "action"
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

### FuncReadWriteGlob, FuncReadWriteRegex
```go
const (
	FuncReadWriteGlob  = "read_write_glob"
	FuncReadWriteRegex = "read_write_regex"
)
```
Config.Compile expands these shorthands, which, like the env functions,
cannot be registered or overridden: read, write and exec are read_glob,
write_glob and exec_glob; read_write and read_write_glob are read_glob and
write_glob, and read_write_regex is read_regex and write_regex, with the
same arguments. Negated, they deny both. They are not part of the essential
vocabulary since an implementation only ever sees the functions they expand
to.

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

### AllActions
```go
const AllActions = "all"
```
AllActions is the name that, in Config.ApplyPermissions, refers to every
allow action. It cannot be used as an action name.

### FuncNetACL
```go
const FuncNetACL = "netacl"
```
FuncNetACL is the built-in reserved function that attaches named network
ACLs from Config.Network to a permission set or action.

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

### KindAction
```go
// KindAction is the Request/Permission kind for child action invocations.
const KindAction = "action"
```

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

### ErrAccessDenied
```go
ErrAccessDenied = errors.New("access denied")

```
ErrAccessDenied is wrapped by the errors that Access returns for a request
that the configuration does not allow.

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
	{Name: FuncAction, Kind: KindAction, Group: GroupAction},

	{Name: FuncReadRegex, Kind: KindFileRead, Group: GroupFile, Regex: true},
	{Name: FuncWriteRegex, Kind: KindFileWrite, Group: GroupFile, Regex: true},
	{Name: FuncExecRegex, Kind: KindFileExec, Group: GroupFile, Regex: true},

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
Expr. The "~name(...)" form, and the allow(...) and deny(...) aliases for
action(...) and !action(...), are accepted by Config.Compile as well.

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
the process. Once called, Decision.Allowed returns false, and Decision.Allow
and Decision.Env return nil.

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

### Func ParseCommandLine
```go
func ParseCommandLine(args []string) ([]string, error)
```
ParseCommandLine resolves args[0] using exec.LookPath, ensures the resulting
path is absolute, and returns a copy of args with args[0] replaced by the
resolved path.

### Func Register
```go
func Register[T Permission](r *Registry, key string, factory registry.New[T])
```
Register adapts a factory returning concrete type T (constrained to
implement Permission) and registers it into r under key, replacing any
factory already registered for key. It panics if key is a reserved built-in
function name (use or env_*).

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
### Type Access
```go
type Access struct {
	// contains filtered or unexported fields
}
```
Access evaluates file and network requests against the allow and deny
permissions of one decision. A request is allowed if some allow permission
matches it and no deny permission does, so what is not granted is denied.
It is safe for concurrent use.

Access answers a question; it does not stop a path being replaced by a link
between the answer and the access that follows it. Confining a process that
is hostile needs an operating system sandbox as well.

### Functions

```go
func NewAccess(allow, deny []Permission) *Access
```
NewAccess returns an Access for the permissions of a decision, as returned
by Decision.Allow and Decision.Deny.



### Methods

```go
func (a *Access) CheckFile(req FileRequest) error
```
CheckFile returns nil if req is allowed, or an error wrapping
ErrAccessDenied and fs.ErrPermission.

A request is evaluated against its cleaned path, made absolute, and against
that path with symbolic links resolved, since a link to a path and the path
are the same request. A deny rule matching either denies, but an allow rule
must match the resolved path, so a link cannot be used to reach a location
that is not granted. Patterns should therefore name resolved paths. A path
that does not exist yet is resolved through its parent. Patterns are matched
against slash separated paths, so C:\x is matched as C:/x on Windows.


```go
func (a *Access) CheckNet(req NetRequest) error
```
CheckNet returns nil if req is allowed, or an error wrapping ErrAccessDenied
and fs.ErrPermission.


```go
func (a *Access) CheckPath(req FileRequest) error
```
CheckPath is like CheckFile for a path that is not on the local file system,
such as an object store key. The path is cleaned but not made absolute or
resolved, and is matched as the slash separated, rooted name it is.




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




### Type ActionSpec
```go
type ActionSpec struct {
	Name        string      `yaml:"name,omitempty" json:"name,omitempty"`
	Match       ActionMatch `yaml:"match" json:"match"`
	Permissions []string    `yaml:"permissions,omitempty" json:"permissions,omitempty"`
}
```
ActionSpec defines a single allowed action matcher and its associated
permissions. Name is optional and only required when ApplyPermissions or
another action references this action by name, or for diagnostics.

### Methods

```go
func (s ActionSpec) NameOrMatch() string
```
NameOrMatch returns s.Name if non-empty, or the text of the match for
anonymous actions.




### Type Config
```go
type Config struct {
	Variables        map[string]string           `yaml:"variables,omitempty" json:"variables,omitempty"`
	Permissions      map[string][]string         `yaml:"permissions,omitempty" json:"permissions,omitempty"`
	ApplyPermissions map[string][]string         `yaml:"apply_permissions,omitempty" json:"apply_permissions,omitempty"`
	Network          map[string]NetworkACLConfig `yaml:"network,omitempty" json:"network,omitempty"`
	Deny             []DenySpec                  `yaml:"deny,omitempty" json:"deny,omitempty"`
	Allow            []ActionSpec                `yaml:"allow,omitempty" json:"allow,omitempty"`
}
```
Config defines named permission sets and allow/deny action rules.
ApplyPermissions maps the name of a permission set in Permissions to the
names of the allow actions, or AllActions, that gain use(name) before
their own Permissions, so that an action can refine a shared base such as
env_new(). Sets are applied in sorted name order.

Variables names values that are substituted for $name and ${name} in the
matches, permissions and network ACLs when the configuration is compiled,
so that a value such as a directory is written once. A value may refer to
other variables. A reference to any other name is left as it is, so that a
regular expression can end in $. The configuration is not changed.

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
func (c *Config) AddActionPermissions(action string, exprs ...string) error
```
AddActionPermissions appends exprs to the Permissions of the allow action
called action. It returns an error if there is no such action.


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
func (c *Config) AddApplyPermission(name string, actions ...string)
```
AddApplyPermission adds the named allow actions to ApplyPermissions[name],
applying that permission set to them. Use AllActions to apply it to every
allow action. It does nothing if actions is empty.


```go
func (c *Config) AddDeny(actions ...DenySpec)
```
AddDeny appends copies of one or more DenySpecs to c.Deny.


```go
func (c *Config) AddNetwork(name string, acl NetworkACLConfig)
```
AddNetwork sets the named network ACL in c.Network, creating the map if it
does not yet exist.


```go
func (c *Config) AddPermission(name string, exprs ...string)
```
AddPermission appends exprs to the named permission set name, creating it if
it does not yet exist.


```go
func (c *Config) AllowExecGlob(cwd string, globs ...string)
```
AllowExecGlob appends exec_glob(globs...) to every action in c.Allow.
When cwd is non-empty, relative globs are resolved against cwd.


```go
func (c *Config) AllowExecRegex(cwd string, patterns ...string)
```
AllowExecRegex appends exec_regex(patterns...) to every action in c.Allow.
When cwd is non-empty, relative patterns are prefixed with the escaped cwd.


```go
func (c *Config) AllowFileGlob(cwd string, ops []string, globs ...string)
```
AllowFileGlob appends allow glob expressions for each op in ops
(KindFileRead, KindFileWrite, KindFileExec) to every action in c.Allow.
When cwd is non-empty, relative globs are resolved against cwd, and may
refer outside of it if they contain "..".


```go
func (c *Config) AllowFileRegex(cwd string, ops []string, patterns ...string)
```
AllowFileRegex appends allow regex expressions for each op in ops
(KindFileRead, KindFileWrite, KindFileExec) to every action in c.Allow.
When cwd is non-empty, patterns that are not already anchored at or starting
with "/" have the escaped cwd prefixed, and are grouped so that alternation
stays within it. An absolute pattern must therefore start with "/" or "^/",
a pattern such as "^(/a|/b)$" is taken to be relative.


```go
func (c *Config) AllowReadGlob(cwd string, globs ...string)
```
AllowReadGlob appends read_glob(globs...) to every action in c.Allow.
When cwd is non-empty, relative globs are resolved against cwd.


```go
func (c *Config) AllowReadRegex(cwd string, patterns ...string)
```
AllowReadRegex appends read_regex(patterns...) to every action in c.Allow.
When cwd is non-empty, relative patterns are prefixed with the escaped cwd.


```go
func (c *Config) AllowReadWriteGlob(cwd string, globs ...string)
```
AllowReadWriteGlob appends read_glob(globs...) and write_glob(globs...) to
every action in c.Allow. When cwd is non-empty, relative globs are resolved
against cwd.


```go
func (c *Config) AllowReadWriteRegex(cwd string, patterns ...string)
```
AllowReadWriteRegex appends read_regex(patterns...) and
write_regex(patterns...) to every action in c.Allow. When cwd is non-empty,
relative patterns are prefixed with the escaped cwd.


```go
func (c *Config) AllowWriteGlob(cwd string, globs ...string)
```
AllowWriteGlob appends write_glob(globs...) to every action in c.Allow.
When cwd is non-empty, relative globs are resolved against cwd.


```go
func (c *Config) AllowWriteRegex(cwd string, patterns ...string)
```
AllowWriteRegex appends write_regex(patterns...) to every action in c.Allow.
When cwd is non-empty, relative patterns are prefixed with the escaped cwd.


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
a program that enforces only the environment functions.

The registries must between them provide every function in EssentialFuncs,
or an error wrapping ErrMissingEssentialFuncs is returned before anything
is compiled. The requirement is on the program rather than on the
configuration: a program that cannot enforce the essential vocabulary
should say so the first time it compiles anything, rather than at whichever
configuration first happens to use it. A program with no means of enforcing
part of it registers UnsupportedFuncs for those groups, and they are then
refused explicitly instead of being unimplemented silently.


```go
func (c *Config) DenyExecGlob(cwd string, globs ...string)
```
DenyExecGlob appends !exec_glob(globs...) to every action in c.Allow.
When cwd is non-empty, relative globs are resolved against cwd.


```go
func (c *Config) DenyExecRegex(cwd string, patterns ...string)
```
DenyExecRegex appends !exec_regex(patterns...) to every action in c.Allow.
When cwd is non-empty, relative patterns are prefixed with the escaped cwd.


```go
func (c *Config) DenyFileGlob(cwd string, ops []string, globs ...string)
```
DenyFileGlob appends negated glob expressions for each op in ops
(KindFileRead, KindFileWrite, KindFileExec) to every action in c.Allow.
When cwd is non-empty, relative globs are resolved against cwd, and may
refer outside of it if they contain "..".


```go
func (c *Config) DenyFileRegex(cwd string, ops []string, patterns ...string)
```
DenyFileRegex appends negated regex expressions for each op in ops
(KindFileRead, KindFileWrite, KindFileExec) to every action in c.Allow.
When cwd is non-empty, patterns that are not already anchored at or starting
with "/" have the escaped cwd prefixed, and are grouped so that alternation
stays within it. An absolute pattern must therefore start with "/" or "^/",
a pattern such as "^(/a|/b)$" is taken to be relative.


```go
func (c *Config) DenyReadGlob(cwd string, globs ...string)
```
DenyReadGlob appends !read_glob(globs...) to every action in c.Allow.
When cwd is non-empty, relative globs are resolved against cwd.


```go
func (c *Config) DenyReadRegex(cwd string, patterns ...string)
```
DenyReadRegex appends !read_regex(patterns...) to every action in c.Allow.
When cwd is non-empty, relative patterns are prefixed with the escaped cwd.


```go
func (c *Config) DenyReadWriteGlob(cwd string, globs ...string)
```
DenyReadWriteGlob appends !read_glob(globs...) and !write_glob(globs...) to
every action in c.Allow. When cwd is non-empty, relative globs are resolved
against cwd.


```go
func (c *Config) DenyReadWriteRegex(cwd string, patterns ...string)
```
DenyReadWriteRegex appends !read_regex(patterns...) and
!write_regex(patterns...) to every action in c.Allow. When cwd is non-empty,
relative patterns are prefixed with the escaped cwd.


```go
func (c *Config) DenyWriteGlob(cwd string, globs ...string)
```
DenyWriteGlob appends !write_glob(globs...) to every action in c.Allow.
When cwd is non-empty, relative globs are resolved against cwd.


```go
func (c *Config) DenyWriteRegex(cwd string, patterns ...string)
```
DenyWriteRegex appends !write_regex(patterns...) to every action in c.Allow.
When cwd is non-empty, relative patterns are prefixed with the escaped cwd.


```go
func (c *Config) MergePermissions(src map[string][]string)
```
MergePermissions copies any named permission sets from src into c, appending
expressions when a name already exists in c.


```go
func (c *Config) NetworkACLs(action string) ([]NetworkACLConfig, error)
```
NetworkACLs returns the NetworkACLConfigs configured for the named allow
action (including those inherited via apply_permissions and use(...));
an unnamed action cannot be looked up here. If the action has no netacl(...)
rules, it returns nil, nil (networking is disabled). The ACLs are
alternatives: use MergeNetworkACLs to combine them into one.


```go
func (c *Config) RemoveActionPermissions(action string, exprs ...string) error
```
RemoveActionPermissions removes every occurrence of each of exprs from
the Permissions of the allow action called action. Expressions must match
exactly, as written in the configuration, and those not present are ignored.
It returns an error if there is no such action.


```go
func (c *Config) RemoveApplyPermission(name string, actions ...string)
```
RemoveApplyPermission removes the named allow actions, or AllActions,
from ApplyPermissions[name], deleting the entry once it is empty. It does
nothing if actions is empty.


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
non-copyable. The methods essential to running an action (Argv, Env, Allow
and Deny) may each be called once only; later calls return the zero value.
The other methods (Allowed, Action, Reason and Expired) are informational
and may be called any number of times. This prevents a Decision from being
used more than once, and so allows KillSwitch to disable all future actions
without concern for cached decisions.

A Decision is also disabled by KillSwitch, which is process-wide and cannot
be undone. Decisions created once it is active are already expired.

### Methods

```go
func (d *Decision) Action() string
```
Action returns the name of the matched action, or its match expression if it
has no name. It is empty once KillSwitch has been activated.


```go
func (d *Decision) Allow() []Permission
```
Allow returns a copy of the granted allow permissions for the matched
action. AllowOf consumes it.


```go
func (d *Decision) Allowed() bool
```
Allowed reports whether the requested action is permitted. It is false once
KillSwitch has been activated.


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
Expired reports whether the state-bearing methods are no longer usable:
the Decision was denied, KillSwitch has been activated, or any of Argv, Env,
Allow or Deny has been called. Each of those methods remains independently
single-use. Expired does not use the Decision.


```go
func (d *Decision) NetACLs() []NetworkACLConfig
```
NetACLs returns a copy of the NetworkACLConfigs for the matched action,
or nil when no netacl(...) rules were configured (meaning networking
is disabled). The ACLs are alternatives that are combined as a union;
see MergeNetworkACLs.


```go
func (d *Decision) Reason() string
```
Reason returns the explanation or matched rule for the decision.




### Type DenySpec
```go
type DenySpec struct {
	Name  string      `yaml:"name,omitempty" json:"name,omitempty"`
	Match ActionMatch `yaml:"match" json:"match"`
}
```
DenySpec defines a command that is always denied. Name is optional and is
used for diagnostics.

### Methods

```go
func (s DenySpec) NameOrMatch() string
```
NameOrMatch returns s.Name if non-empty, or the text of the match for
anonymous actions.




### Type DomainACLConfig
```go
type DomainACLConfig struct {
	Allow []string `yaml:"allow,omitempty" json:"allow,omitempty"`
	Deny  []string `yaml:"deny,omitempty" json:"deny,omitempty"`
	// AllowAll permits any domain (subject to Deny).
	AllowAll bool `yaml:"allow_all,omitempty" json:"allow_all,omitempty"`
}
```
DomainACLConfig defines allow and deny lists of domain rules. Entries accept
exact hostnames ("api.example.com"), subdomain wildcards ("*.example.com",
matching subdomains only), or suffix rules (".example.com", matching both
apex and subdomains).

### Methods

```go
func (c DomainACLConfig) Clone() DomainACLConfig
```
Clone returns a deep copy of c.


```go
func (c DomainACLConfig) Validate() error
```
Validate checks that every entry in Allow and Deny is a well-formed domain
rule.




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




### Type FileMatcher
```go
type FileMatcher interface {
	Permission
	// MatchesFile reports whether the permission's patterns match req.Path.
	MatchesFile(req FileRequest) bool
}
```
FileMatcher is implemented by file permissions that can be evaluated by the
program itself, such as those provided by AccessFuncs.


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




### Type IPACLConfig
```go
type IPACLConfig struct {
	Allow []string `yaml:"allow,omitempty" json:"allow,omitempty"`
	Deny  []string `yaml:"deny,omitempty" json:"deny,omitempty"`
	// AllowPrivate disables default blocking of loopback, private (RFC 1918 /
	// RFC 4193), link-local (including 169.254.0.0/16), multicast, and
	// unspecified IP addresses.
	AllowPrivate bool `yaml:"allow_private,omitempty" json:"allow_private,omitempty"`
	// AllowRaw permits literal IP targets when domain allow rules are also
	// configured and the IP is not explicitly matched by Allow.
	AllowRaw bool `yaml:"allow_raw,omitempty" json:"allow_raw,omitempty"`
	// AllowAll permits any address (subject to Deny and AllowPrivate).
	AllowAll bool `yaml:"allow_all,omitempty" json:"allow_all,omitempty"`
}
```
IPACLConfig defines allow and deny lists of IP addresses or CIDR prefixes,
together with policy flags for private/loopback and literal IP targets.

### Methods

```go
func (c IPACLConfig) Clone() IPACLConfig
```
Clone returns a deep copy of c.


```go
func (c IPACLConfig) Validate() error
```
Validate checks that every entry in Allow and Deny is a valid IP address or
CIDR prefix.




### Type NetMatcher
```go
type NetMatcher interface {
	Permission
	// MatchesNet reports whether the permission's targets match req.
	MatchesNet(req NetRequest) bool
}
```
NetMatcher is implemented by network permissions that can be evaluated by
the program itself, such as those provided by AccessFuncs.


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




### Type NetworkACLConfig
```go
type NetworkACLConfig struct {
	Domains DomainACLConfig `yaml:"domains,omitempty" json:"domains,omitempty"`
	IPs     IPACLConfig     `yaml:"ips,omitempty" json:"ips,omitempty"`
	Ports   PortACLConfig   `yaml:"ports,omitempty" json:"ports,omitempty"`
	URLs    URLACLConfig    `yaml:"urls,omitempty" json:"urls,omitempty"`
}
```
NetworkACLConfig combines domain, IP, port, and URL access control list
configurations.

### Functions

```go
func MergeNetworkACLs(acls ...NetworkACLConfig) NetworkACLConfig
```
MergeNetworkACLs combines multiple NetworkACLConfigs (for example,
those returned by Config.NetworkACLs or Decision.NetACLs) into a single
NetworkACLConfig that permits the union of what the inputs allow, and denies
the union of what they deny. Slices are combined preserving first-seen
order without duplicates, and boolean flags are ORed. Because AllowAll
overrides Allow entries, the merged allow lists of Domains, IPs, Ports
and URLs are cleared whenever any input sets the corresponding AllowAll.
This also applies to a single input, so MergeNetworkACLs(x) is x with those
lists normalized.



### Methods

```go
func (c NetworkACLConfig) Clone() NetworkACLConfig
```
Clone returns a deep copy of c.


```go
func (c NetworkACLConfig) Validate() error
```
Validate validates Domains, IPs, Ports, and URLs.




### Type Permission
```go
type Permission interface {
	Kind() string
	Args(args ...string) error
}
```
Permission is a compiled permission rule created by a PermissionFactory
from a function expression in a Config. Polarity (allow vs. deny) is
tracked by the evaluator. Args receives the string arguments from the config
expression.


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




### Type PortACLConfig
```go
type PortACLConfig struct {
	Allow []int `yaml:"allow,omitempty" json:"allow,omitempty"`
	Deny  []int `yaml:"deny,omitempty" json:"deny,omitempty"`
	// AllowAll permits any port (subject to Deny).
	AllowAll bool `yaml:"allow_all,omitempty" json:"allow_all,omitempty"`
}
```
PortACLConfig defines allow and deny lists of TCP/UDP destination ports.

### Methods

```go
func (c PortACLConfig) Clone() PortACLConfig
```
Clone returns a deep copy of c.


```go
func (c PortACLConfig) Validate() error
```
Validate checks that every entry in Allow and Deny is a valid port number in
1..65535.




### Type Registry
```go
type Registry = registry.T[Permission]
```
Registry maps permission function names (such as "read_glob" or "env_rm") to
factories that compile them from parsed string arguments.

### Functions

```go
func AccessFuncs() *Registry
```
AccessFuncs returns a registry providing the file and network functions
of the essential vocabulary as permissions that Access can evaluate,
for a program that enforces them itself rather than by confining a process.
It is passed to Config.Compile along with DefaultRegistry and, for the
groups it does not enforce, UnsupportedFuncs:

    cfg.Compile(ctx, permissions.DefaultRegistry(), permissions.AccessFuncs(),
    	permissions.UnsupportedFuncs(permissions.GroupAction, permissions.GroupSignal))


```go
func DefaultRegistry() *Registry
```
DefaultRegistry returns a clone of the built-in registry.


```go
func RegistryOf[T Permission](r *registry.T[T]) *Registry
```
RegistryOf adapts a typed *registry.T[T] (where T implements Permission)
into a *Registry so it can be passed to Config.Compile alongside other
registries. It panics if r contains a reserved function (see Register).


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




### Type URLACLConfig
```go
type URLACLConfig struct {
	AllowPrefixes []string `yaml:"allow_prefixes,omitempty" json:"allow_prefixes,omitempty"`
	DenyPrefixes  []string `yaml:"deny_prefixes,omitempty" json:"deny_prefixes,omitempty"`
	AllowRegexps  []string `yaml:"allow_regexps,omitempty" json:"allow_regexps,omitempty"`
	DenyRegexps   []string `yaml:"deny_regexps,omitempty" json:"deny_regexps,omitempty"`
	// AllowAll permits any URL (subject to the deny rules).
	AllowAll bool `yaml:"allow_all,omitempty" json:"allow_all,omitempty"`
}
```
URLACLConfig defines allow and deny lists of URL prefixes and regular
expressions. A URL is allowed if it matches any allow prefix or regexp.
Prefixes must be absolute URLs with a host and either a path or
a trailing slash, so that "https://example.com/" cannot match
"https://example.com.evil.net/".

### Methods

```go
func (c URLACLConfig) Clone() URLACLConfig
```
Clone returns a deep copy of c.


```go
func (c URLACLConfig) Validate() error
```
Validate checks that every prefix is a well-formed absolute URL prefix and
every regexp compiles.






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

apply_permissions:                  # optional: apply named sets to allow actions
  go-env: [all]                     # 'all' or a list of allow action names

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
| `variables` | map of name to string | Values substituted for `$name` and `${name}` when the configuration is compiled, see [Variables](#variables). Optional. |
| `permissions` | map of name to list of expressions | Named permission sets, referenced with `use(...)`. Optional. |
| `apply_permissions` | map of name to list of action names | Applies the named permission set to the listed `allow` actions, or to every `allow` action if the list contains `all`. Optional. |
| `network` | map of name to network ACL | Named `NetworkACLConfig` groups (domain, IP, port, and URL ACLs), referenced with `netacl(...)`. Deny entries always win; a target is otherwise permitted if it matches an allow entry or the group sets `allow_all`. Several groups on one action combine as a union. When an action has no `netacl(...)`, networking is disabled. Optional. |
| `deny` | list of actions | Commands that are always denied. They have only a `name` and `match`; a `permissions` field is a parse error. |
| `allow` | list of actions | Commands that are allowed, and what each may do. |

Each action has:

| Field | Description |
|-------|-------------|
| `name` | Optional, but must be unique across `deny` and `allow` if present, and cannot be `all`. It is reported in the `Decision`, may be matched by `action(...)` and is how `apply_permissions` refers to an `allow` action. |
| `match` | How the command line is matched, see below. Required. |
| `permissions` | A list of permission expressions. `allow` actions only. |

Each key of `apply_permissions` must be a set defined in `permissions`, and each
listed action an existing named `allow` action, otherwise compilation fails.
`apply_permissions: {base: [all]}` is equivalent to adding `use('base')` to every
`allow` action, placed before the action's own `permissions` so that an action
can refine a shared base, for example `env_new()` followed by its own
`env_set(...)`. Sets are applied in sorted name order.

### Variables

`variables` lets a value such as a directory be written once and used in
`match`, in permission expressions, and in `network` ACLs, in YAML and JSON
alike:

```yaml
variables:
  root: /srv/app
  data: ${root}/data        # may refer to other variables, in any order
allow:
  - match: '^mytool\s+run$'
    permissions:
      - env_set('DATA=${data}')
      - read_glob('${data}/**')
```

Substitution is textual, and takes place when `Config.Compile` runs, so the
`Config` is unchanged and still holds `${data}`. Only the names declared in
`variables` are substituted, so `$` at the end of a regular expression, or
`$5`, are left as they are; names are letters, digits and underscores, and
cannot start with a digit. Values are not escaped: a variable used in a
regular expression must hold a pattern, eg. `\.` rather than `.` for a literal
dot, and one used in a quoted argument should not contain the quote. A variable
that refers to itself, directly or through others, is an error.

References are also expanded when the file is parsed, by the mapping given to
`cmdyaml.WithExpandMapping` or `cmdjson.WithExpandMapping`, for example from
the environment or `.env` files, which leave those that they do not define for
`variables`. A name that both define therefore has the value from the mapping.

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

`!` or `~` inverts the meaning of the permission: `action('^git\s+push')` grants
running that command from this action, whereas `!action('^git\s+push')` or
`~action('^git\s+push')` denies it (`~` avoids YAML's `!` tag quoting).
`allow(...)` and `deny(...)` are aliases for `action(...)` and `!action(...)`.
A deny always takes precedence over an allow. Expressions that operate on
the environment (`env_*`) cannot be negated.

`use('name', ...)` includes the permissions of other named sets. References may
be nested but not cyclic, and `use` cannot be negated.

### Functions

Each function has a kind, which determines the requests it is asked about. The shorthands `read`, `write`, `exec` (the `_glob` functions without the suffix), `read_write` and `read_write_glob` (`read_glob` and `write_glob`) and `read_write_regex` (`read_regex` and `write_regex`) are expanded by `Config.Compile`, as `env_*` and `use` are handled by it, so an implementation sees only the functions that they expand to, and `!read_write(...)` denies both.
Regular expression arguments to `action`, `env_allow` and `env_rm` are
unanchored searches and must not be empty. The file `_regex` functions must
match the whole of the cleaned path, so `read_regex('/tmp')` does not also
permit `/var/tmpfoo`.

| Function | Kind | Arguments | Meaning |
|----------|------|-----------|---------|
| `action` | action | regular expressions | The commands this action may itself run, matched against the command line or an action name. |
| `env_new` | env | none | Resets the action's environment to empty. Without `env_new()`, the action starts with the host environment. |
| `env_allow` | env | regular expressions | Environment variable names to copy from the host environment into the action's environment. |
| `env_rm` | env | regular expressions | Environment variable names to remove from the action's environment. |
| `env_set` | env | `KEY=VALUE` | Variables set, or overridden, in the resulting environment. |
| `env_file` | env | file names | Variables loaded from `.env` files, read once when the configuration is compiled. |
| `read_glob` | file-read | absolute globs | Reading a single file (`/etc/hosts`), a directory tree (`/dir/**`), or a single-directory `path.Match` subset (`/var/log/*.log`). Globs are slash separated and must be clean paths: a trailing slash, `.` or `..` is an error. |
| `read_regex` | file-read | regular expressions | Reading paths whose cleaned form matches a regular expression. |
| `write_glob` | file-write | absolute globs | Creating, modifying or removing a single file, a directory tree (`/dir/**`), or a single-directory `path.Match` subset. |
| `write_regex` | file-write | regular expressions | Creating, modifying or removing paths whose cleaned form matches a regular expression. |
| `read`, `write`, `exec` | as the `_glob` forms | absolute globs | Shorthands for `read_glob`, `write_glob` and `exec_glob`. |
| `read_write`, `read_write_glob` | file-read, file-write | absolute globs | Shorthand for `read_glob` and `write_glob` with the same globs. |
| `read_write_regex` | file-read, file-write | regular expressions | Shorthand for `read_regex` and `write_regex` with the same expressions. |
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

The environment of an allowed command starts from the host environment (or empty
if `env_new()` is called), and `env_new`, `env_allow`, `env_rm`, `env_set`, and
`env_file` are applied in the order written.

The `env_*` functions and `use` are built into the compiler itself and cannot be
overridden by external registries. The `action`, file, network, and signal
functions are essential (`EssentialFuncs`) but not implemented here: they are
the vocabulary that a program or platform enforcing them, for example with an
operating system sandbox, must provide, so that one configuration means the same
thing everywhere. `Config.Compile`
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

The `Argv`, `Env`, `Allow` and `Deny` methods of a `Decision` can each be called
once only, in any order; a later call returns the zero value. `Allowed`,
`Action`, `Reason` and `Expired` are informational and can be called
repeatedly. `Expired` reports when the decision is denied or any of the
once-only methods has been used. `KillSwitch` disables every `Decision` in the
process, permanently. `Allow` and `Deny` (or `AllowOf` and `DenyOf`) return the
compiled `Permission` values for the caller to inspect or translate into sandbox
rules.

