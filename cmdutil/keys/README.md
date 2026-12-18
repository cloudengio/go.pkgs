# Package [cloudeng.io/cmdutil/keys](https://pkg.go.dev/cloudeng.io/cmdutil/keys?tab=doc)

```go
import cloudeng.io/cmdutil/keys
```

Package keys provides types and utilities for managing API keys/tokens.
A key consists of an identifier, an optional user, a token value, and
optional extra information. The package includes an in-memory key store for
storing and retrieving keys, as well as context utilities for passing key
stores across API boundaries.

## Constants
### DefaultRedactionLimit
```go
const DefaultRedactionLimit = 6
```

### DefaultRefreshInterval
```go
// DefaultRefreshInterval is the default interval at which the
// KeyStoreUpdater will refresh keys from the underlying KeyStore if
// no interval is specified when calling ScheduleRefreshYAML or
// ScheduleRefreshJSON.
const DefaultRefreshInterval = time.Minute
```



## Functions
### Func ClearBytes
```go
func ClearBytes(b []byte)
```
ClearBytes zeroes every byte of b in place.

### Func ClearString
```go
func ClearString(s string)
```
ClearString zeroes the underlying bytes of s in place. The caller must
ensure s was not created from a string literal (read-only memory).

### Func ContextWithKey
```go
func ContextWithKey(ctx context.Context, ki Info) context.Context
```
ContextWithKey returns a new context with the provided KeyInfo added to an
InMemoryKeyStore. If no InMemoryKeyStore exists in the context, a new one is
created.

### Func ContextWithKeyStore
```go
func ContextWithKeyStore(ctx context.Context, ims *InMemoryKeyStore) context.Context
```
ContextWithKeyStore returns a new context with the provided
InMemoryKeyStore.

### Func ContextWithoutKeyStore
```go
func ContextWithoutKeyStore(ctx context.Context) context.Context
```
ContextWithoutKeyStore returns a new context without an InMemoryKeyStore.

### Func IsStdoutPiped
```go
func IsStdoutPiped() bool
```
IsStdoutPiped returns true if stdout is piped or redirected, false if it
is a terminal. Use it to determine whether to output sensitive information
to stdout, generally key values, which should not be printed to a terminal,
should only ever be sent to a pipe or redirected to a file.

### Func RedactBytesHead
```go
func RedactBytesHead(b []byte, keep int) []byte
```
RedactBytesHead returns a redacted copy of b that shows the first keep bytes
followed by "******". If keep is zero or >= len(b), all bytes are replaced
with '*'.

### Func RedactBytesTail
```go
func RedactBytesTail(b []byte, keep int) []byte
```
RedactBytesTail returns a redacted copy of b that hides everything except
the last keep bytes, shown as a suffix after "******". If keep is zero or >=
len(b), all bytes are replaced with '*'.

### Func RedactKeyBytes
```go
func RedactKeyBytes(b []byte, keep int) []byte
```
RedactKeyBytes redacts b, keeping keep visible bytes. A positive keep
preserves a prefix (RedactBytesHead); a negative keep preserves a suffix
(RedactBytesTail).

### Func RedactKeyString
```go
func RedactKeyString(s string, keep int) string
```
RedactKeyString redacts s, keeping keep visible characters. A positive keep
preserves a prefix (RedactStringHead); a negative keep preserves a suffix
(RedactStringTail).

### Func RedactStringHead
```go
func RedactStringHead(s string, keep int) string
```
RedactStringHead returns a redacted copy of s that shows the first keep
bytes followed by "******". If keep is zero or >= len(s), all characters are
replaced with "*".

### Func RedactStringTail
```go
func RedactStringTail(s string, keep int) string
```
RedactStringTail returns a redacted copy of s that hides everything except
the last keep bytes, which are shown as a suffix after "******". If keep is
zero or >= len(s), all characters are replaced with "*".

### Func SafeWriteKeyInfoToStdout
```go
func SafeWriteKeyInfoToStdout(ki Info, marshal func(any) ([]byte, error), redact func([]byte) []byte) error
```
SafeWriteKeyInfoToStdout writes the provided key info to stdout using
marshal to serialize the key info and redact to redact the key value
if stdout is a terminal. It writes the full key info if stdout is not
a terminal. It returns an error if the key info cannot be marshaled or
written.



## Types
### Type InMemoryKeyStore
```go
type InMemoryKeyStore struct {
	// contains filtered or unexported fields
}
```
InMemoryKeyStore is a simple in-memory key store intended for passing a
small number of keys within an application. It will typically be stored in a
context.Context to ease passing it across API boundaries.

### Functions

```go
func KeyStoreFromContext(ctx context.Context) (*InMemoryKeyStore, bool)
```
KeyStoreFromContext retrieves the InMemoryKeyStore from the context.


```go
func NewInMemoryKeyStore() *InMemoryKeyStore
```
NewInMemoryKeyStore creates a new InMemoryKeyStore instance.



### Methods

```go
func (ims *InMemoryKeyStore) Add(key Info)
```
Add adds a key to the store. If a key with the same user and ID already
exists, it will be overwritten.


```go
func (ims *InMemoryKeyStore) Clear()
```
Clear zeroes the tokens of all of the keys in the store and removes them.
Tokens previously returned by Info.Token are copies and are not affected.


```go
func (ims *InMemoryKeyStore) Delete(user, id string)
```
Delete removes a key from the store by its user and ID.


```go
func (ims *InMemoryKeyStore) Get(user, id string) (Info, bool)
```
Get retrieves a key by its user and ID. It returns the key and a boolean
indicating whether the key was found. If user is not specified it will
search for a unique key by ID alone. If there are multiple keys with the
same id Get will return false and it is left to the caller to use GetOwned
with a user specified.


```go
func (ims *InMemoryKeyStore) GetOwned(user, id string) (Info, bool)
```
GetOwned retrieves a key by its exact user and ID, performing no fallback
even when user is empty: by definition only one or zero keys can exist for
any specific user (even the empty, "unowned", one) and ID. See Get for a
lenient lookup that also matches by ID alone when the ID is unambiguous.


```go
func (ims *InMemoryKeyStore) GetSpecs(specs ...KeySpec) ([]Info, error)
```
GetSpecs retrieves keys for the provided specs under a single read lock,
ensuring an atomic view across all requested keys. If any key cannot be
found or is ambiguous, or if any spec has an empty ID, an error is returned.


```go
func (ims *InMemoryKeyStore) GetUnique(id string) (Info, bool)
```
GetUnique retrieves a key by its ID only if it is unique across all users.
It returns the key and a boolean indicating whether a unique key was found.


```go
func (ims *InMemoryKeyStore) KeySpecs() []KeySpec
```
KeySpecs returns the owners of keys in the store, sorted by ID and User.


```go
func (ims *InMemoryKeyStore) Keys() []Info
```


```go
func (ims *InMemoryKeyStore) Len() int
```


```go
func (ims *InMemoryKeyStore) MarshalJSON() ([]byte, error)
```
MarshalJSON implements the json.Marshaler interface to allow marshaling the
InMemoryKeyStore to JSON.


```go
func (ims *InMemoryKeyStore) MarshalYAML() (any, error)
```
MarshalYAML implements the yaml.Marshaler interface to allow marshaling the
InMemoryKeyStore to YAML.


```go
func (ims *InMemoryKeyStore) ReadJSON(ctx context.Context, fs file.ReadFileFS, name string) error
```
ReadJSON reads key information from a JSON file using the provided
file.ReadFileFS and unmarshals it into the InMemoryKeyStore.


```go
func (ims *InMemoryKeyStore) ReadYAML(ctx context.Context, fs file.ReadFileFS, name string) error
```
ReadYAML reads key information from a YAML file using the provided
file.ReadFileFS and unmarshals it into the InMemoryKeyStore.


```go
func (ims *InMemoryKeyStore) UnmarshalJSON(data []byte) error
```
UnmarshalJSON implements the json.Unmarshaler interface to allow
unmarshaling from both a list and a map of keys. The unmarshaled
keys update any existing keys in the store, using User+ID as the key.
textutil.TrimUnicodeQuotes is used on the ID, User, and Token fields.


```go
func (ims *InMemoryKeyStore) UnmarshalYAML(node *yaml.Node) error
```
UnmarshalYAML implements the yaml.Unmarshaler interface to allow
unmarshaling from both a list and a map of keys. The unmarshaled
keys update any existing keys in the store, using User+ID as the key.
textutil.TrimUnicodeQuotes is used on the ID, User, and Token fields.


```go
func (ims *InMemoryKeyStore) WriteJSON(ctx context.Context, wfs file.WriteFileFS, name string, perm fs.FileMode) error
```
WriteJSON marshals the InMemoryKeyStore to JSON and writes it to a file
using the provided file.WriteFileFS.


```go
func (ims *InMemoryKeyStore) WriteYAML(ctx context.Context, wfs file.WriteFileFS, name string, perm fs.FileMode) error
```
WriteYAML marshals the InMemoryKeyStore to YAML and writes it to a file
using the provided file.WriteFileFS.




### Type Info
```go
type Info struct {
	User string
	ID   string
	// contains filtered or unexported fields
}
```
Info represents a specific key and associated information and is intended
to be reused and referred to by it's ID. It can be parsed from json or yaml
representations with the following fields:
  - user: optional user associated with the key
  - key_id: the identifier for the key
  - token: the token value
  - extra: optional extra information as a json or yaml object

In addition, extra information can be set directly using WithExtra and
retrieved using UnmarshalExtra. If WithExtra is called and the KeyInfo
instance has already been unmarshaled from json or yaml then the extra
information from unmarshaling will be deleted and the new extra information
will be stored in its place.

An Info instance can be created/populated using NewInfo or by unmarshaling
from json or yaml.

### Functions

```go
func KeyInfoFromContext(ctx context.Context, user, id string) (Info, bool)
```
KeyInfoFromContext retrieves the KeyInfo for the specified user and key ID
from the context. If the user is not specified, it will attempt to retrieve
a unique key with the given ID. An empty ID will result in a failure.


```go
func KeyInfosFromContext(ctx context.Context, specs ...KeySpec) ([]Info, error)
```
KeyInfosFromContext retrieves the KeyInfo for each specified KeySpec from
the context. If any key is not found, it returns an error.


```go
func NewInfo(user, id string, token []byte) Info
```
NewInfo creates a new Info instance with the specified user, id, token.
The token slice is cloned and the input slice is zeroed. Extra information
can be set using WithExtra and accessed using UnmarshalExtra.



### Methods

```go
func (k Info) CloneNoToken() Info
```
CloneNoToken returns a copy of the key info without the token. This is
generally useful for extracting metadata without exposing the sensitive
token.


```go
func (k Info) Format(f fmt.State, _ rune)
```
Format implements fmt.Formatter so that all verbs, including %s, %x, %v,
%+v and %#v, print the redacted representation of k. Width and flags are
ignored.


```go
func (k Info) GetExtra() any
```
GetExtra returns the extra information for the key.


```go
func (k Info) KeySpec() KeySpec
```


```go
func (k Info) LogValue() slog.Value
```
LogValue implements slog.LogValuer to log the redacted representation of k.
Without it, slog's JSON handler would log the token via MarshalJSON.


```go
func (k Info) MarshalJSON() ([]byte, error)
```


```go
func (k Info) MarshalYAML() (any, error)
```


```go
func (k Info) String() string
```
String returns a string representation of the KeyInfo with the Token and
Extra fields redacted.


```go
func (k Info) Token() Token
```


```go
func (k Info) UnmarshalExtra(v any) error
```
UnmarshalExtra unmarshals the extra json, yaml, or explicitly stored extra
information into the provided value. It does not modify the stored extra
information. If the extra information is stored as a json.RawMessage then
it will be unmarshaled into the provided value. If the extra information is
stored as a yaml.Node then it will be decoded into the provided value. If
the extra information was provided using WithExtra then it will be assigned
to the supplied value v, provided that v is a pointer to a type to which the
extra information is assignable.


```go
func (k *Info) UnmarshalJSON(data []byte) error
```
UnmarshalJSON implements the json.Unmarshaler interface and calls
textutil.TrimUnicodeQuotes on the ID, User, and Token fields.


```go
func (k *Info) UnmarshalYAML(node *yaml.Node) error
```
UnmarshalYAML implements the yaml.Unmarshaler interface and calls
textutil.TrimUnicodeQuotes on the ID, User, and Token fields.


```go
func (k *Info) WithExtra(v any)
```
WithExtra sets the extra information for the key. Extra information can be
accessed using UnmarshalExtra or GetExtra. WithExtra is intended to be used
to associate extra information that is not obtained via unmarshaling from
json or yaml.




### Type KeySpec
```go
type KeySpec struct {
	User string `yaml:"user" json:"user"`
	ID   string `yaml:"key_id" json:"key_id"`
}
```
KeySpec represents the id of a key and the user associated with the key,
if any. It is used as a key in the InMemoryKeyStore.

### Functions

```go
func ParseKeySpecValue(s string) KeySpec
```
ParseKeySpecValue parses a string value into a KeySpec. The expected format
is either "id" or "id[user]".



### Methods

```go
func (ko KeySpec) String() string
```




### Type KeySpecValue
```go
type KeySpecValue string
```
KeySpecValue represents a string value that can be parsed into a KeySpec.
Its format is: "id" or "id[user]".


### Type KeyStoreUpdater
```go
type KeyStoreUpdater struct {
	// contains filtered or unexported fields
}
```
KeyStoreUpdater provides methods to automatically refresh keys in an
InMemoryKeyStore from YAML or JSON files.

### Functions

```go
func NewKeyStoreUpdater(ims *InMemoryKeyStore, interval time.Duration) *KeyStoreUpdater
```
NewKeyStoreUpdater creates a new KeyStoreUpdater that will refresh
keys in the provided InMemoryKeyStore. Call ScheduleRefreshYAML or
ScheduleRefreshJSON to start the refresh process. Call Stop to stop the
refresh process and wait for any in-flight refreshes to complete.



### Methods

```go
func (u *KeyStoreUpdater) ScheduleRefreshJSON(ctx context.Context, fs file.ReadFileFS, files ...string)
```
ScheduleRefreshJSON starts a goroutine that will refresh keys in the
underlying KeyStore from the specified JSON files at the configured refresh
interval. The refresh process will continue until the context is canceled or
Stop is called.


```go
func (u *KeyStoreUpdater) ScheduleRefreshYAML(ctx context.Context, fs file.ReadFileFS, files ...string)
```
ScheduleRefreshYAML starts a goroutine that will refresh keys in the
underlying KeyStore from the specified YAML files at the configured refresh
interval. The refresh process will continue until the context is canceled or
Stop is called.


```go
func (u *KeyStoreUpdater) Stop(ctx context.Context)
```




### Type ObjectFS
```go
type ObjectFS struct {
	// contains filtered or unexported fields
}
```
ObjectFS stores objects as the keys of an InMemoryKeyStore that is kept,
as YAML, in a single item of a file.ReadFileFS and file.ReadWriteFileFS,
such as a keychain item. By default an object's path is the ID of a key
with no user; with WithUserInPath it is "<user>/<id>", so that keys
with commonly used IDs, eg. "github", can be stored for more than one
user. An object's contents are the key's token. ObjectFS implements
cloudeng.io/file/objstore.ObjectFS, and is intended to be used with
objstore.FromObjectFS to keep a small number of secrets, eg. OAuth 2.0
refresh tokens, in one keychain item.

Every operation reads the whole item, and Put, Delete and DeleteAll write it
back. These read-modify-write cycles are serialized for all ObjectFS values
in the process that use the same item, but not across processes. Keys in the
item that cannot be named by a path, those with a user by default and those
without one with WithUserInPath, are preserved but are not visible through
ObjectFS.

### Functions

```go
func NewObjectFS(item string, ro file.ReadFileFS, rw file.ReadWriteFileFS, opts ...ObjectFSOption) *ObjectFS
```
NewObjectFS returns an ObjectFS that stores objects in item. Reads use ro,
or rw if ro is nil; writes use rw. Either may be nil, in which case the
operations that need it return an error.



### Methods

```go
func (o *ObjectFS) Delete(ctx context.Context, path string) error
```
Delete implements objstore.ObjectFS. It returns an error wrapping
fs.ErrNotExist if there is no object at path.


```go
func (o *ObjectFS) DeleteAll(ctx context.Context, prefix string) error
```
DeleteAll implements objstore.ObjectFS. It deletes the objects whose paths
start with prefix; with WithUserInPath, "alice/" deletes all of alice's
keys.


```go
func (o *ObjectFS) EnsurePrefix(context.Context, string, fs.FileMode) error
```
EnsurePrefix implements objstore.ObjectFS; it does nothing since objects are
not stored in a hierarchy.


```go
func (o *ObjectFS) Get(ctx context.Context, path string) ([]byte, error)
```
Get implements objstore.ObjectFS. It returns an error wrapping
fs.ErrNotExist if there is no object at path.


```go
func (o *ObjectFS) Put(ctx context.Context, path string, _ fs.FileMode, data []byte) error
```
Put implements objstore.ObjectFS. The permissions are ignored. data is not
modified.




### Type ObjectFSOption
```go
type ObjectFSOption func(*ObjectFS)
```
ObjectFSOption represents an option to NewObjectFS.

### Functions

```go
func WithUserInPath() ObjectFSOption
```
WithUserInPath names objects by "<user>/<id>": the path's first element
is the key's user, and the remainder, which may contain further slashes,
its ID. A path without a non-empty user and ID is rejected with an error
wrapping fs.ErrInvalid.




### Type Token
```go
type Token struct {
	KeySpec
	// contains filtered or unexported fields
}
```
Token represents an API token. It is intended for temporary use with the
Clear() method being called to zero the token value when it is no longer
needed, typically using a defer statement. It consists of an ID and a token
value with the ID purely for identification purposes.

### Functions

```go
func NewToken(user, id string, value []byte) Token
```
NewToken creates a new Token instance, cloning the provided value and
zeroing the input slice.


```go
func TokenFromContext(ctx context.Context, user, id string) (Token, bool)
```
TokenFromContext retrieves the Token for the specified user and key ID from
the context.



### Methods

```go
func (t Token) Clear()
```
Clear zeros the token value.


```go
func (t Token) FirstN(keep int) string
```
FirstN returns a string representation of the token value with all but the
first N characters redacted, N is capped at DefaultRedactionLimit. If the
token value is shorter than N characters then the entire value is redacted.


```go
func (t Token) Format(f fmt.State, _ rune)
```
Format implements fmt.Formatter so that all verbs, including %s, %x, %v,
%+v and %#v, print the redacted representation of t. Width and flags are
ignored.


```go
func (t Token) LastN(keep int) string
```
LastN returns a string representation of the token value with all but the
last N characters redacted, N is capped at DefaultRedactionLimit. If the
token value is shorter than N characters then the entire value is redacted.


```go
func (t Token) LogValue() slog.Value
```
LogValue implements slog.LogValuer to log the redacted representation of t.


```go
func (t Token) String() string
```


```go
func (t Token) Value() []byte
```
Value returns the value of the token.




### Type TokenBytes
```go
type TokenBytes []byte
```
TokenBytes is a secret value, such as a password, client secret or API
token, held as a byte slice so that it can be zeroed by calling Clear once
it is no longer needed, typically using a defer statement. Unlike Token it
carries no identifying information and is intended for use as a field in
configuration or credential types that are unmarshaled from JSON or YAML.

The fmt and log/slog representations of a TokenBytes are redacted;
use the slice itself to access the secret. TokenBytes is marshaled to and
unmarshaled from JSON and YAML as a string.

### Functions

```go
func NewTokenBytes(value []byte) TokenBytes
```
NewTokenBytes returns a TokenBytes holding a copy of value and zeroes value.



### Methods

```go
func (t TokenBytes) Clear()
```
Clear zeros the token value.


```go
func (t TokenBytes) Format(f fmt.State, _ rune)
```
Format implements fmt.Formatter so that all verbs, including %s, %x, %v and
%#v, print the redacted representation of t. Width and flags are ignored.


```go
func (t TokenBytes) LogValue() slog.Value
```
LogValue implements slog.LogValuer to log the redacted representation of t.


```go
func (t TokenBytes) MarshalJSON() ([]byte, error)
```
MarshalJSON encodes t as a JSON string.


```go
func (t TokenBytes) MarshalYAML() (any, error)
```
MarshalYAML encodes t as a YAML string.


```go
func (t TokenBytes) String() string
```
String returns a redacted representation of t: the empty string if t is
empty, "****" otherwise.


```go
func (t *TokenBytes) UnmarshalJSON(data []byte) error
```
UnmarshalJSON decodes a JSON string, or null, into t.


```go
func (t *TokenBytes) UnmarshalYAML(node *yaml.Node) error
```
UnmarshalYAML decodes a YAML scalar into t.







