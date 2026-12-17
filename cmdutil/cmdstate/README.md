# Package [cloudeng.io/cmdutil/cmdstate](https://pkg.go.dev/cloudeng.io/cmdutil/cmdstate?tab=doc)

```go
import cloudeng.io/cmdutil/cmdstate
```

Package cmdstate provides persistent, observable application state
backed by cloudeng.io/file/objstore and broadcast to subscribers via
cloudeng.io/sync/patterns.PubSub.

It offers two models sharing the same codec, options, and ordered broadcast
machinery:
  - Store[T] manages a single typed state value at one objstore key, ideal
    for CLI/TUI settings, selections, and single-document application state.
  - Collection[T] manages multiple independent keyed items under a common
    prefix, suitable for multi-entity TUI views or web applications.

## Types
### Type Change
```go
type Change[T any] struct {
	Op      Op
	Prev    T
	Current T
	Version objstore.Version
	Source  string
}
```
Change describes a transition of a Store[T]'s state. Subscribers must treat
Prev and Current as read-only snapshots and not mutate reference fields such
as slices or maps.


### Type Codec
```go
type Codec interface {
	Marshal(v any) ([]byte, error)
	Unmarshal(data []byte, v any) error
}
```
Codec encodes and decodes state values stored in objstore.Store.


### Type Collection
```go
type Collection[T any] struct {
	// contains filtered or unexported fields
}
```
Collection manages multiple independent typed items of type T under a common
key prefix in an objstore.Store and broadcasts item changes in order to
subscribers. It is safe for concurrent use.

### Functions

```go
func NewCollection[T any](s objstore.Store, prefix string, opts ...Option) (*Collection[T], error)
```
NewCollection creates a Collection backed by s under prefix (which may be
empty).



### Methods

```go
func (c *Collection[T]) Close()
```
Close closes the underlying PubSub broadcaster.


```go
func (c *Collection[T]) Delete(ctx context.Context, key, source string, ifMatch objstore.Version) error
```
Delete removes the item at key (subject to ifMatch) and broadcasts an
OpDelete event on success. The event has no Prev or Current, and its Version
is ifMatch.


```go
func (c *Collection[T]) Get(ctx context.Context, key string) (T, objstore.Version, error)
```
Get reads, decodes and validates the item at key.


```go
func (c *Collection[T]) List(ctx context.Context, prefix string) iter.Seq2[string, error]
```
List yields keys under c.prefix matching prefix. The backing store must
implement objstore.Lister.


```go
func (c *Collection[T]) Put(ctx context.Context, key, source string, val T, opts objstore.PutOptions) (objstore.Version, error)
```
Put validates and stores val at key (subject to opts) and broadcasts an
OpPut event, which has no Prev, on success.


```go
func (c *Collection[T]) Subscribe(ctx context.Context, capacity int) *patterns.Subscriber[ItemChange[T]]
```
Subscribe returns a patterns.Subscriber that receives ItemChange[T] events.


```go
func (c *Collection[T]) Unsubscribe(sub *patterns.Subscriber[ItemChange[T]])
```
Unsubscribe removes sub and closes its channel once buffered events drain.


```go
func (c *Collection[T]) Update(ctx context.Context, key, source string, fn func(val *T, exists bool) error) (objstore.Version, error)
```
Update atomically reads the item at key (or initial/zero value if absent),
calls fn(&val, exists), validates, persists via objstore.Update, and
broadcasts an OpPut event on success. A call that leaves an existing item
unchanged writes nothing and publishes nothing,.

Calls for the same key are serialized, and those for keys that share a lock
stripe may be too. fn may be called more than once, if the update is retried
because the item changed in the backing store, so it must have no effects
other than on its argument, and it must not call methods of c.




### Type ItemChange
```go
type ItemChange[T any] struct {
	Key     string
	Op      Op
	Prev    T
	HasPrev bool
	Current T
	Version objstore.Version
	Source  string
}
```
ItemChange describes a change to a keyed item in a Collection[T].
Subscribers must treat Prev and Current as read-only snapshots and not
mutate reference fields such as slices or maps.


### Type JSONCodec
```go
type JSONCodec struct{}
```
JSONCodec is the default Codec, encoding state as indented JSON.

### Methods

```go
func (JSONCodec) Marshal(v any) ([]byte, error)
```
Marshal implements Codec.


```go
func (JSONCodec) Unmarshal(data []byte, v any) error
```
Unmarshal implements Codec.




### Type Op
```go
type Op int
```
Op identifies the kind of state change delivered to subscribers.

### Constants
### OpPut, OpDelete, OpReload, OpReset
```go
const (
	// OpPut indicates state was created or updated.
	OpPut Op = iota
	// OpDelete indicates a keyed item was deleted.
	OpDelete
	// OpReload indicates state was refreshed from the backing store.
	OpReload
	// OpReset indicates state was reset to its initial value.
	OpReset
)
```



### Methods

```go
func (op Op) String() string
```
String implements fmt.Stringer.




### Type Option
```go
type Option func(*rawOptions)
```
Option configures a Store or Collection.

### Functions

```go
func WithCodec(c Codec) Option
```
WithCodec sets the Codec used to serialize and deserialize state values.
Defaults to JSONCodec.


```go
func WithInitial[T any](v T) Option
```
WithInitial sets the initial state used when a key does not yet exist in the
underlying store (or after Store.Reset). v must be of the type of the Store
or Collection that it is used with, or Open or NewCollection fail.


```go
func WithPerm(perm fs.FileMode) Option
```
WithPerm sets the file permissions passed to objstore.PutOptions. Defaults
to objstore.DefaultPerm (0600).


```go
func WithUpdateOptions(opts ...objstore.UpdateOption) Option
```
WithUpdateOptions appends objstore.UpdateOption values passed to
objstore.Update.




### Type Store
```go
type Store[T any] struct {
	// contains filtered or unexported fields
}
```
Store manages a single typed state value T persisted at one key in an
objstore.Store and broadcasts committed changes to subscribers in commit
order. It is safe for concurrent use.

### Functions

```go
func Open[T any](ctx context.Context, s objstore.Store, key string, opts ...Option) (*Store[T], error)
```
Open opens a Store backed by s at key, loading existing state if present or
initializing from WithInitial / SetDefaults otherwise.



### Methods

```go
func (s *Store[T]) Close()
```
Close closes the underlying PubSub broadcaster.


```go
func (s *Store[T]) Get() T
```
Get returns a snapshot of the current state. Callers should not mutate
slices or maps inside the returned value.


```go
func (s *Store[T]) Key() string
```
Key returns the objstore key used by this Store.


```go
func (s *Store[T]) Reload(ctx context.Context) error
```
Reload re-reads the state from the backing objstore.Store. If the version
changed, it updates the in-memory state and publishes an OpReload event.


```go
func (s *Store[T]) Reset(ctx context.Context, source string) error
```
Reset deletes the persisted key (if present), resets the in-memory state to
the initial/default value, and publishes an OpReset event.


```go
func (s *Store[T]) Subscribe(ctx context.Context, capacity int) *patterns.Subscriber[Change[T]]
```
Subscribe returns a patterns.Subscriber that receives Change[T] events.
A capacity of 1 is typical for UI/TUI renderers so slow consumers coalesce
bursts and always receive the latest state.


```go
func (s *Store[T]) Unsubscribe(sub *patterns.Subscriber[Change[T]])
```
Unsubscribe removes sub and closes its channel once buffered events drain.


```go
func (s *Store[T]) Update(ctx context.Context, source string, fn func(*T) error) error
```
Update atomically reads the latest state from the backing objstore.Store,
invokes fn(&state), validates via Validate() error if implemented, persists
the updated state via objstore.Update, updates the in-memory snapshot, and
publishes a Change[T] to subscribers. A call that leaves the state unchanged
writes nothing and publishes nothing.

Calls are serialized. fn may be called more than once, if the update is
retried because the state changed in the backing store, so it must have no
effects other than on its argument, and it must not call methods of s.


```go
func (s *Store[T]) Version() objstore.Version
```
Version returns the objstore.Version of the current state, or empty if the
key has not yet been persisted.







