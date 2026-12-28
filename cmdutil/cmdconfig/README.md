# Package [cloudeng.io/cmdutil/cmdconfig](https://pkg.go.dev/cloudeng.io/cmdutil/cmdconfig?tab=doc)

```go
import cloudeng.io/cmdutil/cmdconfig
```


## Constants
### ConfigExtensionName
```go
const ConfigExtensionName = "config"
```
ConfigExtensionName is the name of the extension returned by
ConfigExtension, for use in the YAML template of a command tree:

    {{range subcmdExtension "config"}}{{.}}
    {{end}}



## Variables
### ErrInvalidParseOrder
```go
ErrInvalidParseOrder = errors.New("unsupported parse order")

```
ErrInvalidParseOrder is returned, wrapped, for an unsupported
LoadOptions.Order.

### ErrNoOverrideStore
```go
ErrNoOverrideStore = errors.New("cmdconfig: no override store configured")

```
ErrNoOverrideStore is returned by Store.Update, Store.Reload, and
Store.Reset when the Store was opened without an objstore.Store.



## Functions
### Func ConfigExtension
```go
func ConfigExtension[T any](cc ConfigCommands[T]) subcmd.Extension
```
ConfigExtension returns an Extension that adds the 'config show',
'config describe', and (when cc.Editor is non-nil) 'config edit' commands,
implemented by cc, to a command tree. It is used with ConfigHook, which
makes the configuration available to Show.

### Func LoadFiles
```go
func LoadFiles(ctx context.Context, cfg any, loc *Located, opts ...cmdyaml.Option) error
```
LoadFiles is like Load for files that have already been located. Callers can
add to or edit the files in loc first, for example to add a YAML file that
is not named by a FilesFlag.

### Func LoadFilesWithOptions
```go
func LoadFilesWithOptions(ctx context.Context, cfg any, loc *Located, opts LoadOptions) error
```
LoadFilesWithOptions is like LoadFiles but accepts LoadOptions to configure
both YAML and JSON parsing and the order in which they are applied.
It records opts.Order in loc.ParseOrder.

### Func LocateFile
```go
func LocateFile(name, appDir string, suffixes ...string) string
```
LocateFile searches for a configuration file with the given name using the
search path returned by SearchPath, ie. it is LocateFilePath applied to that
path. If name is an absolute path it is used directly. If no matching file
is found an empty string is returned.

### Func LocateFilePath
```go
func LocateFilePath(name, searchPath string, suffixes ...string) string
```
LocateFilePath searches for the first configuration file that matches the
given name in path (as expected by filepath.SplitList). The suffixes are the
filename suffixes to try, in order of preference, and include any leading
'.', eg. ".yaml", ".yml". The search order is as follows:
 1. If name is an absolute path and the file exists, it is returned, if it
    does not exist an empty string is returned. If it exists and an error
    other than "file not found" occurs, the filename is returned so that the
    caller can attempt to open it and handle the error.
 2. For each directory in path, the following are checked in order: a.
    dir/name<suffix> for each suffix b. dir/.name<suffix> for each suffix,
    where any directory part of name precedes the '.', ie. dir/sub/.name for
    sub/name

3. If no matching file is found, an empty string is returned.

If name already ends in one of the suffixes then only that suffix is used,
so that dir/name.yaml is never tested for as dir/name.yaml.yml.
If no suffixes are supplied then name is used as is, ie. only dir/name and
dir/.name are tested for.

The suffixes play no part when name is an absolute path: such a name is used
exactly as given, so /dir/name is never tested for as /dir/name.yaml.

### Func LocateFilePathCtx
```go
func LocateFilePathCtx(ctx context.Context, fsys file.FS, name string, dirs []string, suffixes ...string) string
```
LocateFilePathCtx searches for the first configuration file that matches
name in dirs using fsys (defaulting to localfs.New() when fsys is nil).
For non-local filesystems (fsys.Scheme() != "file"), slash-separated paths
and URI prefixes (e.g. "s3://bucket/dir") are preserved rather than passed
through filepath.Join.

### Func LocateFiles
```go
func LocateFiles(appDir string, suffixes []string, names ...string) (files, missing []string)
```
LocateFiles searches for each of the named configuration files using
the search path returned by SearchPath, resolving each name exactly as
LocateFile resolves it. It returns the files that were found, in the order
their names were supplied, and the names that were not found.

### Func LocateFilesPath
```go
func LocateFilesPath(searchPath string, suffixes []string, names ...string) (files, missing []string)
```
LocateFilesPath searches for each of the named configuration files using the
specified search path and suffixes. It returns the files that were found,
in the order their names were supplied, and the names that were not found.

### Func LocateFilesPathCtx
```go
func LocateFilesPathCtx(ctx context.Context, fsys file.FS, dirs, suffixes []string, names ...string) (files, missing []string)
```
LocateFilesPathCtx searches for each of the named configuration files in
dirs using fsys (defaulting to localfs.New() when nil) and suffixes.

### Func SearchPath
```go
func SearchPath(appDir string) string
```
SearchPath returns the search path for configuration files for the
application directory appDir, in the form expected by filepath.SplitList and
hence by LocateFilePath. It contains, in order:

 1. the current directory
 2. appDir within the user's configuration directory as reported by
    os.UserConfigDir, ie. $HOME/Library/Application Support/appDir on macOS,
    $XDG_CONFIG_HOME/appDir or $HOME/.config/appDir elsewhere on unix,
    and %AppData%\appDir on windows
 3. on unix, including macOS, $HOME/.config/appDir

Every directory in the path belongs to the user: no machine-wide location,
such as /etc/appDir, is searched. Duplicates are omitted, so on a unix
system where os.UserConfigDir is itself $HOME/.config the directory appears
once rather than twice.

A directory is included whether or not it exists; locating a file in one
that does not is simply a miss.

See SearchPathUserDirs for a path that leaves the current directory out.

### Func SearchPathFor
```go
func SearchPathFor(userDir, xdgDir string) string
```
SearchPathFor is like SearchPath for an application that uses a different
directory name in the user's configuration directory, userDir, than in
$HOME/.config, xdgDir.

### Func SearchPathUserDirs
```go
func SearchPathUserDirs(appDir string) string
```
SearchPathUserDirs is SearchPath without the current directory: it contains
the directories that belong to the user, ie. items 2 and 3 of the list in
SearchPath, and nothing else.

It is for a command that is run in arbitrary directories, where a
configuration file in the current one is more likely to belong to whatever
is being worked on, or to another application, than to the command itself;
reading it means at best ignoring its contents and at worst failing to parse
them. Such a command can still be pointed at a file in the current directory
by being given its name, which it resolves against SearchPath instead.

The result is empty when the user has no configuration directory at all,
which takes os.UserConfigDir failing and, on unix, $HOME being unset.
Both Spec and LocateFilePath read an empty path as the current directory,
so a command that must not fall back to it has to say so itself.



## Types
### Type ConfigCommands
```go
type ConfigCommands[T any] struct {
	// Summary is written at the top of the output of Describe.
	Summary string
	// Describers are called by Describe, in order, after the documentation
	// for T, to write further documentation to the output.
	Describers []func(io.Writer) error
	// Output is where the output is written, os.Stdout if nil.
	Output io.Writer
	// Editor optionally implements the Edit command. When non-nil,
	// ConfigExtension exposes a 'config edit' subcommand wired to Edit.
	Editor subcmd.Runner
	// EditFlags optionally provides the flag struct for the 'config edit'
	// subcommand; defaults to &struct{}{} when nil.
	EditFlags any
}
```
ConfigCommands implements commands to show, document, and optionally
edit the YAML configuration of type T. The methods are subcmd.Runners;
see ConfigExtension for adding them to a command set.

### Methods

```go
func (c ConfigCommands[T]) Describe(_ context.Context, _ any, _ []string) error
```
Describe writes the documentation for the configuration type T, from its
'doc' struct tags, see structdoc.Describe, followed by whatever Describers
write.


```go
func (c ConfigCommands[T]) Edit(ctx context.Context, flagValues any, args []string) error
```
Edit invokes Editor with ctx, flagValues, and args. It returns an error if
Editor is nil.


```go
func (c ConfigCommands[T]) Show(ctx context.Context, _ any, _ []string) error
```
Show writes the configuration of type T carried by ctx, using
cmdutil.ContextWithValue, as YAML preceded by comments naming the files
that it was read from if the context carries the *Located for them,
see Located.ConfigFiles.




### Type ConfigHook
```go
type ConfigHook[T any] struct {
	// ID identifies the hook in error reporting, it defaults to
	// "withConfigPrehook".
	ID string
	// Files is the flag that holds the names of the files.
	Files *FilesFlag
	// Spec determines how the files are located.
	Spec Spec
	// Initial is the value of the configuration before the files are parsed
	// into it, and the value that is used if there are none. It is copied
	// shallowly, so any maps or slices that it holds are modified by parsing.
	Initial T
	// Required causes it to be an error for there to be no configuration file.
	Required bool
	// YAMLParseOptions are passed to LoadWithOptions for YAML files.
	YAMLParseOptions []cmdyaml.Option
	// JSONParseOptions are passed to LoadWithOptions for JSON files.
	JSONParseOptions []cmdjson.Option
	// ParseOrder is LoadOptions.Order.
	ParseOrder string
	// ValidateFields causes cmdyaml.ValidateFields to be called, before the
	// Validate method of the configuration, if it has one.
	ValidateFields bool
	// OverrideStore, if not nil, is called after the static configuration files
	// are parsed to obtain the objstore.Store and key used to open a *Store[T]
	// for dynamic YAML overrides. The opened *Store[T] is added to the context
	// via cmdutil.ContextWithValue and its active configuration becomes the
	// configuration passed to validation, the context, and Store.
	OverrideStore func(ctx context.Context, cfg T, loc *Located) (objstore.Store, string, error)
	// StoreOptions are passed when opening the *Store[T] if OverrideStore is set.
	StoreOptions []StoreOption
	// Store, if not nil, is called with the configuration, and the files it was
	// located in, to add anything else the commands need to the context. The
	// configuration, as a T, and the files, as a *Located, are always
	// added, see cmdutil.ContextWithValue.
	Store func(ctx context.Context, cfg T, loc *Located) context.Context
}
```
ConfigHook is a PreHook, see its Run method, that loads the configuration of
a command from the files named by a FilesFlag, registered as a global flag,
and the environment variables files that go with them.

### Methods

```go
func (h ConfigHook[T]) Run(ctx context.Context) (context.Context, string, subcmd.PostHook, error)
```
Run locates and parses the files, as Load does, and validates the
configuration if it was read from a file: the fields, if ValidateFields
is set, and then the configuration itself if it has a Validate method.
It adds the configuration and the files to the context and calls Store.
Errors from parsing and validating say which files they are in and that they
need to be edited. It implements PreHook.

If OverrideStore is set, a *Store[T] is then opened over the static
configuration, which is what OverrideStore is passed, and added to the
context. The configuration added to the context, validated with the stored
overrides applied and passed to Store is the store's active configuration at
that point; use the *Store[T] to see later changes.




### Type FileType
```go
type FileType int
```
FileType represents the type of configuration file: YAML, .env, or JSON.

### Constants
### FileTypeYAML, FileTypeEnv, FileTypeJSON
```go
const (
	FileTypeYAML FileType = iota
	FileTypeEnv
	FileTypeJSON
)
```



### Methods

```go
func (t FileType) String() string
```
String implements fmt.Stringer.




### Type FilesFlag
```go
type FilesFlag struct {
	// contains filtered or unexported fields
}
```
FilesFlag represents a command-line flag that can hold multiple YAML, json
and .env files. It accepts comma-separated values and can also be repeated.
The type of each file is determined by its suffix. Files that are set,
on the command line, replace the defaults, see SetDefaults, and are located
using Locate.

### Methods

```go
func (f *FilesFlag) DefaultValues() string
```
DefaultValues returns a comma-separated string of all default file paths for
YAML, JSON, and .env files, with the YAML and JSON files in the order they
were added.


```go
func (f *FilesFlag) Files(typ FileType, ignoreDefaults bool) []string
```
Files returns a copy of the list of files of the specified type set in the
flag or the default files if none were set. Use HasSet to check if any were
explicitly set.


```go
func (f *FilesFlag) HasSet(typ FileType) bool
```
HasSet returns true if any files of the specified type were explicitly set
in the flag.


```go
func (f *FilesFlag) Locate(spec Spec) (*Located, error)
```
Locate locates the files of each type held by the flag, as per spec.
The files of a type are, in order of precedence, those set in the flag,
those named by the environment variable for that type, and the defaults.
Files that are set, in the flag or by the environment variable, must exist
and an error is returned for any that does not. Defaults are optional:
the ones that do not exist are omitted, and it is for the caller to decide
whether it is an error for there to be none.


```go
func (f *FilesFlag) LocateCtx(ctx context.Context, spec Spec) (*Located, error)
```
LocateCtx is like Locate, passing ctx to spec.FS.Stat when locating files.


```go
func (f *FilesFlag) LocateFilesPath(typ FileType, ignoreDefault bool, path string) ([]string, []string)
```
LocateFilesPath locates the files of the specified type, in path, returning
those that were found and the names of those that were not. The files are
those set in the flag, or the defaults if none were set unless ignoreDefault
is true.


```go
func (f *FilesFlag) Set(vals string) error
```
Set parses a comma-separated list of file paths and categorizes them into
YAML, .env, and JSON files based on their suffixes. The flag may be repeated
on the command line.


```go
func (f *FilesFlag) SetDefault(vals string) error
```
SetDefault replaces the default files with the comma-separated
list of file paths, categorizing them as Set does. It is called by
flags.RegisterFlagsInStruct to set the default from the struct tag or from
DefaultValues, and so is idempotent.


```go
func (f *FilesFlag) SetDefaults(files ...string)
```
SetDefaults adds comma-separated lists of file paths, categorized as Set
does, to the default files. Files with an unsupported suffix are ignored.


```go
func (f *FilesFlag) String() string
```
String implements flag.Value, and returns the files that were set, with the
YAML and JSON files in the order they were set.




### Type LoadOptions
```go
type LoadOptions struct {
	YAML []cmdyaml.Option
	JSON []cmdjson.Option
	// Order controls which configuration file types are parsed and in what
	// order: "yaml,json" (default when empty), "json,yaml", "yaml", "json",
	// or "-" (the order in which files appeared in FilesFlag, followed by any
	// that did not, such as those named by Spec.EnvVars or defaults of a type
	// that the flag also has values for, YAML before JSON). Where several
	// files set a value the last one parsed takes precedence. Files of a type
	// that is not named are not parsed. Any other value is an
	// ErrInvalidParseOrder.
	Order string
}
```
LoadOptions configures how LoadWithOptions and LoadFilesWithOptions parse
YAML and JSON configuration files.


### Type Located
```go
type Located struct {
	YAML, Env, JSON []string
	// Ordered holds the located YAML and JSON files in the order they appeared
	// in the FilesFlag. It is used only for the "-" parse order, in which any
	// file in YAML or JSON that is missing from it, such as one added by the
	// caller, is parsed after those that are present, YAML first, and any file
	// that is no longer in YAML or JSON is skipped.
	Ordered []string
	// SearchPath is the path that the files were searched for in.
	SearchPath string
	// SearchDirs holds the individual search directories/prefixes used.
	SearchDirs []string
	// ParseOrder is the order, see LoadOptions.Order, that the files were most
	// recently loaded with.
	ParseOrder string
	// FS is the filesystem used to locate and read the configuration files.
	FS file.FS
}
```
Located is the result of locating the files of a FilesFlag.

### Functions

```go
func Load(ctx context.Context, cfg any, ff *FilesFlag, spec Spec, opts ...cmdyaml.Option) (*Located, error)
```
Load locates the files held by ff, as per spec, and parses the YAML and JSON
files among them into cfg. Parsing is strict, see WithStrictFields, and $VAR
and ${VAR} references are expanded from the process environment and, for
any variable that it does not define, from the environment variables files,
see envfile.ExpandingMapping; where several define a variable the later
file takes precedence. opts are applied after, and so can override, those.
The files that were located are returned, even if there was an error parsing
them, so that they can be reported, but not if there was an error locating
them.

Once any files have been parsed, or if there are none, the SetDefaults
method of cfg, if it has one, is called, so that it can fill in whatever
the files did not set, whether or not there were any. It is not an error for
there to be no config file: a caller for which one is required should check
the result.


```go
func LoadWithOptions(ctx context.Context, cfg any, ff *FilesFlag, spec Spec, opts LoadOptions) (*Located, error)
```
LoadWithOptions is like Load but accepts LoadOptions to configure both YAML
and JSON parsing and the order in which they are applied.



### Methods

```go
func (l *Located) ConfigFiles(order string) ([]string, error)
```
ConfigFiles returns the YAML and JSON files that are parsed for order,
see LoadOptions.Order, in the order that they are parsed.


```go
func (l *Located) ExpandMapping(then ...func(string) string) (func(string) string, error)
```
ExpandMapping returns the mapping, with the signature expected by os.Expand,
that Load and LoadFiles expand references in the YAML and JSON files with:
from the process environment and then from the environment variables
files in l, see envfile.ExpandingMapping, followed by then, see
envfile.ChainMapping. It is for a caller that needs to extend that mapping,
for example with defaults, or to record the variables that are not
defined, and passes the result to them via cmdyaml.WithExpandMapping /
cmdjson.WithExpandMapping:

    var unresolved envfile.Unresolved
    mapping, err := loc.ExpandMapping(envfile.DefaultsMapping(defaults), unresolved.Mapping)
    ...
    err = cmdconfig.LoadFiles(ctx, &cfg, loc, cmdyaml.WithUnresolvedEmpty(), cmdyaml.WithExpandMapping(mapping))
    ...
    if err := unresolved.Err(); err != nil { ... }


```go
func (l *Located) ExpandMappingCtx(ctx context.Context, then ...func(string) string) (func(string) string, error)
```
ExpandMappingCtx is like ExpandMapping, reading environment variable files
from l.FS when set (defaulting to local files when l.FS is nil).


```go
func (l *Located) Files(typ FileType) []string
```
Files returns the files of the specified type.




### Type SaveMode
```go
type SaveMode int
```
SaveMode controls what Store.Update writes to the override store.

### Constants
### SaveDiff, SaveFull
```go
const (
	// SaveDiff writes only the YAML fields that differ from the static base
	// configuration (via cmdyaml.Diff), so future changes to unrelated fields
	// in the static configuration files continue to take effect.
	SaveDiff SaveMode = iota
	// SaveFull writes the entire configuration struct as YAML.
	SaveFull
)
```




### Type Spec
```go
type Spec struct {
	// Path is the search path for the files, in the form expected by
	// filepath.SplitList, see SearchPath and SearchPathFor. It defaults to the
	// current directory. Ignored if Dirs is non-empty.
	Path string
	// Dirs specifies the search directories/prefixes directly without splitting
	// on os.PathListSeparator, which is necessary for URI paths such as
	// "s3://bucket/prefix" that contain colons.
	Dirs []string
	// FS is the filesystem used to locate and read the configuration files.
	// Defaults to localfs.New() when nil.
	FS file.FS
	// EnvVars names, per type of file, an environment variable whose value is
	// a comma-separated list of files, which are used in place of the defaults
	// if no files of that type were set in the flag. Files named by the
	// environment variable are treated as having been set.
	EnvVars map[FileType]string
	// FirstOnly lists the types of file for which at most one file is
	// wanted: the first of those named that is found. Otherwise all of
	// those named that are found are returned, in the order named.
	FirstOnly []FileType
}
```
Spec specifies how the files of a FilesFlag are located.


### Type Store
```go
type Store[T any] struct {
	// contains filtered or unexported fields
}
```
Store manages a configuration of type T composed of static configuration
files (loaded via Spec.FS, local or remote) overlaid with dynamic YAML/JSON
overrides persisted in an objstore.Store. It is safe for concurrent use.

### Functions

```go
func Open[T any](ctx context.Context, ff *FilesFlag, spec Spec, overrideStore objstore.Store, overrideKey string, opts ...StoreOption) (*Store[T], error)
```
Open locates and loads the static configuration files named by ff and spec
(using spec.FS, defaulting to local files), then applies any dynamic YAML
overrides stored at overrideKey in overrideStore.

The stored overrides are validated, if T implements Validate() error,
so an override that no longer suits the static configuration is an error:
use Reset to discard it.

If overrideStore is nil, the Store is read-only and Update, Reload,
and Reset return ErrNoOverrideStore.



### Methods

```go
func (s *Store[T]) Get() T
```
Get returns the active configuration. Slices and maps in the result are
shared with the Store and must be treated as read-only; use Update to change
the configuration.


```go
func (s *Store[T]) Located() *Located
```
Located returns the Located static configuration files. It has no search
directories if the Store was opened without a FilesFlag.


```go
func (s *Store[T]) Reload(ctx context.Context) error
```
Reload re-reads overrides from the override store and updates the in-memory
configuration.


```go
func (s *Store[T]) Reset(ctx context.Context) error
```
Reset deletes any dynamic overrides from the override store and resets the
active configuration to the static base.


```go
func (s *Store[T]) Update(ctx context.Context, fn func(*T) error) error
```
Update atomically reads the latest overrides from the override store,
applies them onto the static base configuration, invokes fn(&cfg), validates
cfg if T implements Validate() error, persists the resulting overrides
(as a sparse diff by default, or full YAML with WithSaveMode(SaveFull)),
and updates the in-memory configuration on success. Concurrent calls are
serialized, and fn may be called more than once, if the update is retried
because another process changed the overrides, so it must have no effects
other than on its argument. It must not call back into the Store, other than
Get.

T is cloned via yaml.v3 and so must round-trip through it: fields tagged
yaml:"-" and unexported fields are lost. Overrides are read using yaml tags,
so overrides written when they used JSON tags may need to be Reset. The
persisted overrides are checked to reproduce the updated configuration, if
not, as when clearing a cmdyaml.Regexp, or an omitempty field with SaveFull,
Update returns an error.




### Type StoreOption
```go
type StoreOption func(*storeOptions)
```
StoreOption configures a Store opened by Open.

### Functions

```go
func WithSaveMode(mode SaveMode) StoreOption
```
WithSaveMode sets whether Store.Update writes a sparse diff against the
static base configuration (SaveDiff, the default) or the full configuration
(SaveFull).


```go
func WithStoreLoadOptions(opts LoadOptions) StoreOption
```
WithStoreLoadOptions sets the LoadOptions used when loading the static
configuration files.


```go
func WithStoreUpdateOptions(opts ...objstore.UpdateOption) StoreOption
```
WithStoreUpdateOptions appends objstore.UpdateOptions passed to
objstore.Update when persisting overrides.







