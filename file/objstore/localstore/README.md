# Package [cloudeng.io/file/objstore/localstore](https://pkg.go.dev/cloudeng.io/file/objstore/localstore?tab=doc)

```go
import cloudeng.io/file/objstore/localstore
```

Package localstore provides an objstore.Store backed by files in a local
directory whose guarantees hold across all processes on a host.

## Types
### Type Store
```go
type Store struct {
	// contains filtered or unexported fields
}
```
Store is an objstore.Store and objstore.Lister that stores each object in
its own file below a root directory. Operations that modify an object are
serialized, across goroutines and processes, using a fixed number of lock
stripes: an in-process mutex and a lock file (in the .locks sub-directory
of the root) selected by the object's key. The file operations and locking
are shared with cloudeng.io/file/localfs. Objects are written to a temporary
file that is then renamed into place so that readers never observe partially
written objects and Get requires no lock. Versions are derived from object
contents. Writes are not synced to stable storage.

### Functions

```go
func New(root string) (*Store, error)
```
New returns a Store rooted at root, creating root if necessary.



### Methods

```go
func (s *Store) Delete(ctx context.Context, key string, ifMatch objstore.Version) error
```
Delete implements objstore.Store.


```go
func (s *Store) Get(_ context.Context, key string) ([]byte, objstore.Version, error)
```
Get implements objstore.Store.


```go
func (s *Store) List(ctx context.Context, prefix string) iter.Seq2[string, error]
```
List implements objstore.Lister.


```go
func (s *Store) Put(ctx context.Context, key string, data []byte, opts objstore.PutOptions) (objstore.Version, error)
```
Put implements objstore.Store.


```go
func (s *Store) Root() string
```
Root returns the store's root directory.


```go
func (s *Store) Scope() objstore.Scope
```
Scope implements objstore.Store.


```go
func (s *Store) Take(ctx context.Context, key string) ([]byte, error)
```
Take implements objstore.Store.







