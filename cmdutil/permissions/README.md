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
<<<<<<< HEAD
or via per-token regular expressions for Program and Args. Command is an
unanchored search, so should use ^ and $ as needed, whereas Program and each
of Args must match the whole of their token. If Args is specified the number
of arguments must match exactly.
=======
or via per-token regular expressions for Program and Args.
>>>>>>> main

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
<<<<<<< HEAD
As for all regular expression permissions, patterns are unanchored searches:
use ^ and $ to match whole names. Empty patterns are rejected.
=======
>>>>>>> main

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
<<<<<<< HEAD
	Actions     ActionsConfig       `yaml:"actions" json:"actions"`
=======
	Actions     ActionsConfig       `yaml:"actions" json:"actions,omitempty"`
>>>>>>> main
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
supplied, DefaultRegistry() is used.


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
<<<<<<< HEAD
using cmdutil/envfile. The files are read once, when the configuration is
compiled, so later changes to them are not seen by the resulting Policy.
=======
using cmdutil/envfile.
>>>>>>> main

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






## Examples
### [ExampleRegister](https://pkg.go.dev/cloudeng.io/cmdutil/permissions?tab=doc#example-Register)




