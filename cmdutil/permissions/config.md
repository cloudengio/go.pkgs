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
