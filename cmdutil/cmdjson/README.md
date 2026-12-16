# Package [cloudeng.io/cmdutil/cmdjson](https://pkg.go.dev/cloudeng.io/cmdutil/cmdjson?tab=doc)

```go
import cloudeng.io/cmdutil/cmdjson
```


## Functions
### Func Diff
```go
func Diff(base, updated any) ([]byte, error)
```
Diff returns a formatted JSON object containing only the fields in updated
that differ from base. Nested JSON objects are diffed recursively;
slices, scalars, and mismatched types are included in full when unequal.
Keys present in base but absent from updated, as when an omitempty field is
cleared, are emitted as the zero value of their type in base, since a null
does not reset a non-pointer field. Removing a map entry cannot be expressed
and sets it to its zero value.

base and updated may be Go structs/maps, []byte, or json.RawMessage.
If there are no differences, Diff returns nil, nil.

### Func ExpandMappingFromEnvFiles
```go
func ExpandMappingFromEnvFiles(filenames ...string) (func(string) string, error)
```
ExpandMappingFromEnvFiles reads the named .env files via cmdutil/envfile and
returns a mapping function suitable for WithExpandMapping.



## Types
### Type Option
```go
type Option func(*parserOptions)
```
Option configures a Parser.

### Functions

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
func WithStrictFields(strict bool) Option
```
WithStrictFields causes Parse and ParseFiles to report an error for any JSON
field that does not map to a struct field.


```go
func WithUnresolvedEmpty() Option
```
WithUnresolvedEmpty causes a reference expanded using WithExpandMapping that
returns an empty string to be replaced by "", rather than left as ${NAME}.




### Type Parser
```go
type Parser struct {
	// contains filtered or unexported fields
}
```
Parser parses JSON configurations into a destination struct, optionally
expanding variable references. Create one with NewParser.

### Functions

```go
func NewParser(opts ...Option) *Parser
```
NewParser returns a Parser configured with the supplied options.



### Methods

```go
func (p *Parser) Parse(cfg any, specs ...[]byte) error
```
Parse decodes each JSON spec into cfg in order.


```go
func (p *Parser) ParseFiles(ctx context.Context, cfg any, filenames ...string) error
```
ParseFiles reads and decodes each named JSON file into cfg in order.




### Type RFC3339Time
```go
type RFC3339Time time.Time
```
RFC3339Time is a time.Time that marshals to and from RFC3339 format.

### Methods

```go
func (t RFC3339Time) MarshalJSON() ([]byte, error)
```


```go
func (t RFC3339Time) MarshalJSONTo(enc *jsontext.Encoder) error
```
MarshalJSONTo implements json.MarshalerTo from encoding/json/v2, writing the
time directly to the encoder rather than through an intermediate value.


```go
func (t RFC3339Time) String() string
```


```go
func (t *RFC3339Time) UnmarshalJSON(data []byte) error
```


```go
func (t *RFC3339Time) UnmarshalJSONFrom(dec *jsontext.Decoder) error
```
UnmarshalJSONFrom implements json.UnmarshalerFrom from encoding/json/v2.
A null leaves the value unchanged, as it does for UnmarshalJSON.







