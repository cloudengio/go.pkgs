# Package [cloudeng.io/cmdutil/cmdyaml](https://pkg.go.dev/cloudeng.io/cmdutil/cmdyaml?tab=doc)

```go
import cloudeng.io/cmdutil/cmdyaml
```


## Constants
### Byte, KB, MB, GB, TB, KiB, MiB, GiB, TiB
```go
const (
	Byte = cmdtypes.Byte

	KB = cmdtypes.KB
	MB = cmdtypes.MB
	GB = cmdtypes.GB
	TB = cmdtypes.TB

	KiB = cmdtypes.KiB
	MiB = cmdtypes.MiB
	GiB = cmdtypes.GiB
	TiB = cmdtypes.TiB
)
```
The byte size units, as per cmdtypes.



## Functions
### Func Diff
```go
func Diff(base, updated any) ([]byte, error)
```
Diff returns a formatted YAML mapping containing only the fields in updated
that differ from base. Nested YAML mappings are diffed recursively;
sequences, scalars, and mismatched types are included in full when unequal.
Comments in the inputs are not carried over.

Keys present in base but absent from updated, as when an omitempty field
is cleared, are emitted as the zero value of the field's Go type if base
is a Go value, since a null does not reset a non-pointer field and an empty
string is not a valid zero for types such as time.Duration. A cleared
pointer is emitted as null. If base is []byte or a *yaml.Node there is
no Go type to consult, and the zero value is inferred from the YAML:
an empty string for a string, so that clearing a field of a type that does
not accept one is not supported. Loading a diff cannot clear a map, whose
entries are merged, nor a struct whose zero value is null, such as Regexp;
removing a map entry sets it to its zero value.

base and updated may be Go structs/maps, []byte, or *yaml.Node. If there are
no differences, Diff returns nil, nil.

### Func Expand
```go
func Expand(cfg any, mapping func(string) string)
```
ExpandEnv recursively expands environment variables in the fields of the
provided struct that have a 'yaml' tag. Embedded structs are also processed.
The provided mapping is used to look up variable values.

### Func ExpandMappingFromEnvFiles
```go
func ExpandMappingFromEnvFiles(filenames ...string) (func(string) string, error)
```
ExpandMappingFromEnvFiles reads the named .env files via cmdutil/envfile and
returns a mapping function suitable for WithExpandMapping.

### Func ParseConfigFiles
```go
func ParseConfigFiles(ctx context.Context, cfg any, filenames ...string) error
```
ParseConfigFiles reads and merges the YAML contents of each named file into
cfg. Files are processed in order; a field present in a later file overrides
the value set by an earlier one, while fields only in an earlier file are
retained. At least one filename must be supplied.

### Func ParseConfigFilesStrict
```go
func ParseConfigFilesStrict(ctx context.Context, cfg any, filenames ...string) error
```
ParseConfigFilesStrict is like ParseConfigFiles but reports an error if any
file contains unknown fields.

### Func ParseConfigs
```go
func ParseConfigs(cfg any, specs ...[]byte) error
```
ParseConfigs merges the YAML content of each spec into cfg. Specs are
processed in order; a field present in a later spec overrides the value set
by an earlier one, while fields only in an earlier spec are retained.

### Func ParseConfigsStrict
```go
func ParseConfigsStrict(cfg any, specs ...[]byte) error
```
ParseConfigsStrict is like ParseConfigs but reports an error if there are
unknown fields in the yaml specification. Mapping fields at any level whose
values carry a YAML anchor (&name) are permitted.

### Func ParseDeferred
```go
func ParseDeferred[T any](d *Deferred) (T, error)
```
ParseDeferred decodes the provided Deferred YAML node into a value of type
T.

### Func Suffixes
```go
func Suffixes() []string
```
Suffixes returns the filename suffixes that this package's configuration
file functions search for, in order of preference. It exists so that a
caller using the cmdutil functions directly, eg. to search for a yaml file
alongside one of some other kind, can ask for the same ones.

### Func ValidateFields
```go
func ValidateFields(cfg any) error
```
ValidateFields calls the Validate method of each of the values of the
fields of cfg, which must be a pointer to a struct, that has one,
and returns the first error, prefixed with the YAML path to the value, eg.
tls_config.hosts[2]: reason. It walks fields that are structs, pointers,
interfaces, slices, arrays and maps, but not into a value that has a
Validate method, which is responsible for its own fields. Fields that are
inlined are walked as if they were fields of cfg. It does not call cfg's own
Validate method, and note that a struct that embeds a type with a Validate
method has one too, as a promoted method. A Validate method with a pointer
receiver is called for values that are addressable, which map values are
not.

### Func WriteConfig
```go
func WriteConfig(wr io.Writer, cfg any) error
```
WriteConfig writes cfg as YAML to wr. Returns an error if the write fails.



## Types
### Type ByteSize
```go
type ByteSize = cmdtypes.ByteSize
```
ByteSize is an alias for cmdtypes.ByteSize, which is decoded from YAML via
its UnmarshalText method. It is retained here because other packages refer
to it by this name.

### Functions

```go
func ParseByteSize(s string) (ByteSize, error)
```
ParseByteSize parses s into a ByteSize, as per cmdtypes.ParseByteSize.




### Type Deferred
```go
type Deferred yaml.Node
```
Deferred represents a YAML node that has been captured for deferred
decoding.

### Methods

```go
func (d *Deferred) Decode(v any) error
```
Decode decodes the captured YAML node into the provided value.


```go
func (d Deferred) MarshalYAML() (any, error)
```
MarshalYAML marshals Deferred as the underlying YAML node.


```go
func (d *Deferred) UnmarshalYAML(value *yaml.Node) error
```
UnmarshalYAML captures the raw YAML node for deferred decoding.


```go
func (d *Deferred) ValueFor(key string) (*yaml.Node, bool)
```
ValueFor retrieves the value associated with the specified key from a
mapping node.




### Type Option
```go
type Option func(*parserOptions)
```
Option configures a Parser.

### Functions

```go
func WithAppendSequences() Option
```
WithAppendSequences causes Parse and ParseFiles to append the elements of
sequences (lists) with the same key in later specs/files to those of earlier
ones, instead of replacing them. Mappings are merged by key and any other
value, such as a scalar, is replaced by the later one. A merge key (<<) is
treated as an ordinary key, and aliases are expanded before merging so that
appending to one sequence does not change another that was an alias for it.

The specs are decoded into cfg once all of them have been merged, so a slice
already in cfg is replaced by the merged result rather than appended to,
and cfg is not modified if any spec is invalid. Each spec is also decoded on
its own to report errors against its file and line, so custom unmarshalers
may be called twice.


```go
func WithExpandMapping(fn func(string) string) Option
```
WithExpandMapping expands ${VAR} and $VAR references in the spec using fn
before parsing. Multiple calls are chained in order.


```go
func WithFS(fs file.ReadFileFS) Option
```
WithFS sets the file system used by ParseFiles. Defaults to the local OS
file system rooted at the current working directory.


```go
func WithSequenceMerge(mergeKey string) Option
```
WithSequenceMerge enables list merging via a special single-key mapping
element. When a sequence contains an element of the form {key: *anchor}
where key matches mergeKey and *anchor resolves to another sequence, the
referenced sequence's items are inlined at that position. Cross-spec anchors
are supported: an anchor defined in an earlier spec can be merged into a
sequence in a later spec. The conventional value for mergeKey is "<<",
mirroring YAML's map merge key.


```go
func WithStrictFields(strict bool) Option
```
WithStrictFields causes Parse and ParseFiles to report an error for any YAML
field that does not map to a struct field. Mapping fields at any level whose
values carry a YAML anchor (&name) are permitted.


```go
func WithUnresolvedEmpty() Option
```
WithUnresolvedEmpty causes a reference that is expanded using the mapping of
WithExpandMapping, and for which it returns an empty string, to be replaced
by it, ie. to expand to nothing, as os.Expand does, rather than being left
in the spec as ${NAME}.


```go
func WithYAMLVariables(mapName string) Option
```
WithYAMLVariables instructs the parser to collect scalar key-value pairs
from the named top-level mapping and expand $VAR and ${VAR} references in
specs before parsing.




### Type Parser
```go
type Parser struct {
	// contains filtered or unexported fields
}
```
Parser parses and merges YAML configurations into a destination struct,
optionally expanding environment variables and YAML-defined variables.
Create one with NewParser.

### Functions

```go
func NewParser(opts ...Option) *Parser
```
NewParser returns a Parser configured with the supplied options.



### Methods

```go
func (p *Parser) Parse(cfg any, specs ...[]byte) error
```
Parse merges the YAML content of each spec into cfg. Specs are processed in
order; a field present in a later spec overrides the value set by an earlier
one, while fields only in an earlier spec are retained.


```go
func (p *Parser) ParseFiles(ctx context.Context, cfg any, filenames ...string) error
```
ParseFiles reads and merges the YAML contents of each named file into cfg.
Files are processed in order; a field present in a later file overrides
the value set by an earlier one, while fields only in an earlier file are
retained. At least one filename must be supplied.




### Type RFC3339Time
```go
type RFC3339Time time.Time
```
RFC3339Time is a time.Time that marshals to and from RFC3339 format.

### Methods

```go
func (t RFC3339Time) MarshalJSON() ([]byte, error)
```
MarshalJSON implements json.Marshaler, encoding t in RFC3339 format.


```go
func (t RFC3339Time) MarshalYAML() (any, error)
```


```go
func (t RFC3339Time) String() string
```


```go
func (t *RFC3339Time) UnmarshalJSON(data []byte) error
```
UnmarshalJSON implements json.Unmarshaler, decoding an RFC3339 string.


```go
func (t *RFC3339Time) UnmarshalYAML(value *yaml.Node) error
```




### Type Regexp
```go
type Regexp struct {
	*regexp.Regexp
}
```
Regexp wraps a *regexp.Regexp so that it can be marshaled to and unmarshaled
from YAML as the regular expression's source pattern string. The zero value
has a nil *regexp.Regexp.

### Methods

```go
func (r Regexp) MarshalJSON() ([]byte, error)
```
MarshalJSON implements json.Marshaler, encoding r as its source pattern
string, or null if r wraps a nil *regexp.Regexp. It is needed since the
embedded *regexp.Regexp would otherwise supply the text marshaling methods,
which panic when unmarshaling into a nil pointer.


```go
func (r Regexp) MarshalYAML() (any, error)
```
MarshalYAML implements yaml.Marshaler, encoding r as its source pattern
string.


```go
func (r Regexp) String() string
```
String returns the source text of the regular expression, or "" if r wraps a
nil *regexp.Regexp.


```go
func (r *Regexp) UnmarshalJSON(data []byte) error
```
UnmarshalJSON implements json.Unmarshaler, compiling a JSON string as a
regular expression and setting r to the zero value for null.


```go
func (r *Regexp) UnmarshalYAML(value *yaml.Node) error
```
UnmarshalYAML implements yaml.Unmarshaler, compiling the YAML scalar string
value as a regular expression.




### Type RegexpList
```go
type RegexpList []Regexp
```
RegexpList is a list of Regexp values that can be marshaled to and
unmarshaled from a YAML sequence of regular expression strings.

### Methods

```go
func (rl RegexpList) MarshalYAML() (any, error)
```
MarshalYAML implements yaml.Marshaler, encoding rl as a sequence of source
pattern strings.


```go
func (rl RegexpList) Regexps() []*regexp.Regexp
```
Regexps returns a slice of the *regexp.Regexp values in rl.


```go
func (rl *RegexpList) UnmarshalYAML(value *yaml.Node) error
```
UnmarshalYAML implements yaml.Unmarshaler, compiling each element of the
YAML sequence as a regular expression.




### Type Variables
```go
type Variables struct {
	// contains filtered or unexported fields
}
```
Variables accumulates scalar key-value pairs parsed from YAML mappings.
Multiple calls to Load merge into the same map; later values overwrite
earlier ones for duplicate keys.

### Functions

```go
func NewVariables() *Variables
```



### Methods

```go
func (v *Variables) Load(spec []byte, mapName string) error
```
Load parses spec, locates the top-level YAML mapping named mapName,
and merges its entries into v. All values must be scalar (string, number, or
boolean); aggregate types (mappings, sequences) are rejected with an error.
If mapName is not present in spec Load is a no-op.


```go
func (v *Variables) Mapping(key string) string
```
Mapping returns the value stored for key, or "" if key is not present.
It is safe to call on a nil or zero-value Variables.






## Examples
### [ExampleDeferred](https://pkg.go.dev/cloudeng.io/cmdutil/cmdyaml?tab=doc#example-Deferred)

### [ExampleDeferred_valueFor](https://pkg.go.dev/cloudeng.io/cmdutil/cmdyaml?tab=doc#example-Deferred_valueFor)




