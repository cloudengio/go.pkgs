# Package [cloudeng.io/file/objstore](https://pkg.go.dev/cloudeng.io/file/objstore?tab=doc)

```go
import cloudeng.io/file/objstore
```

Package objstore provides interfaces, implementations and helpers for
storing small named objects such as session and login state, OAuth 2.0 state
and refresh tokens, key store items and leases.

Two contracts are provided:

  - ObjectFS offers no locking or atomicity guarantees and is intended for
    bulk or cache storage where concurrent access either does not occur or
    does not matter.
  - Store offers atomic operations, conditional (compare-and-swap) writes
    against an opaque Version, and an atomic single-use Take. Each Store
    reports the Scope over which these guarantees hold: a single process,
    all processes on a single host, or all clients.

The Store contract is defined in terms of conditional operations rather than
locks so that it can be implemented by backends that cannot hold locks,
such as cloud object stores, as well as by local filesystems that use locks
internally. Update, Acquire (leases) and Expiring (values with a time to
live) are implemented once, in terms of Store, and hence work with any
implementation.

Locker is an interface for distributed locks that implementations of Store
can use to extend their Scope, and NewLeaseLocker implements it using leases
held in a Store.

NewMemory provides an in-memory Store, FromObjectFS adapts an ObjectFS to
a Store whose guarantees hold within a single process, and the localstore
sub-package provides a Store backed by local files whose guarantees hold
across all processes on a host. The objstoretest sub-package provides a
conformance test suite for Store implementations.

## Constants
### DefaultLeasePollInterval
```go
const DefaultLeasePollInterval = 50 * time.Millisecond
```
DefaultLeasePollInterval is the default interval at which Acquire checks
whether a held lease has been released or has expired.

### DefaultPerm
```go
const DefaultPerm fs.FileMode = 0600
```
DefaultPerm is the permission used for objects written by Put when
PutOptions.Perm is zero, for implementations that support permissions.

### DefaultUpdateAttempts
```go
const DefaultUpdateAttempts = 100
```
DefaultUpdateAttempts is the default maximum number of attempts made by
Update.



## Variables
### ErrLeaseHeld, ErrLeaseLost
```go
// ErrLeaseHeld is returned by TryAcquire when the lease is held by
// another owner and has not expired.
ErrLeaseHeld = errors.New("objstore: lease is held by another owner")
// ErrLeaseLost is returned by Lease.Release and Lease.Extend when the
// lease has expired and been acquired, or deleted, by another owner.
ErrLeaseLost = errors.New("objstore: lease lost")

```

### ErrNotExist, ErrConflict, ErrInvalidKey, ErrInvalidOptions
```go
// ErrNotExist is returned when an object does not exist.
ErrNotExist = fs.ErrNotExist
// ErrConflict is returned when a conditional operation's precondition
// is not met.
ErrConflict = errors.New("objstore: precondition failed")
// ErrInvalidKey is returned for keys that do not satisfy ValidateKey.
ErrInvalidKey = errors.New("objstore: invalid key")
// ErrInvalidOptions is returned for inconsistent PutOptions.
ErrInvalidOptions = errors.New("objstore: invalid options")

```

### ErrNotExpiring
```go
ErrNotExpiring = errors.New("objstore: object has no expiry header")

```
ErrNotExpiring is returned for objects that were not written by Expiring.



## Functions
### Func HashedKey
```go
func HashedKey(prefix string, parts ...string) string
```
HashedKey returns a valid key, below prefix, that uniquely identifies parts.
Distinct values of parts always yield distinct keys (with overwhelming
probability), even when they contain characters that are not valid in keys.
The key is made up of a readable, sanitized, form of parts followed by a
digest of parts. prefix must be empty or a valid key.

### Func ValidateKey
```go
func ValidateKey(key string) error
```
ValidateKey returns an error wrapping ErrInvalidKey unless key is a
non-empty, relative, '/' separated name whose segments are non-empty,
do not start with '.' (which is reserved for use by implementations) and do
not contain NUL or '\' characters.



## Types
### Type Expiring
```go
type Expiring struct {
	// contains filtered or unexported fields
}
```
Expiring stores objects with an expiry time in an underlying Store. Expired
objects are treated as not existing, are deleted when they are read and can
be deleted in bulk using Sweep. Expiry is determined using the clock of each
client.

### Functions

```go
func NewExpiring(s Store, now func() time.Time) *Expiring
```
NewExpiring returns an Expiring that uses s and the clock now, or time.Now
if now is nil.



### Methods

```go
func (e *Expiring) Delete(ctx context.Context, key string, ifMatch Version) error
```
Delete removes key, see Store.Delete.


```go
func (e *Expiring) Get(ctx context.Context, key string) ([]byte, Version, time.Time, error)
```
Get returns the contents, version and expiry time of key. ErrNotExist is
returned if the object does not exist or has expired, in which case it is
deleted. ErrNotExpiring is returned for objects not written by Put.


```go
func (e *Expiring) Put(ctx context.Context, key string, data []byte, ttl time.Duration, opts PutOptions) (Version, error)
```
Put writes data to key, to expire ttl from now, subject to opts; a ttl of
zero or less means that the object never expires. An object that exists but
has expired is treated as not existing by opts.IfAbsent.


```go
func (e *Expiring) Store() Store
```
Store returns the underlying Store.


```go
func (e *Expiring) Sweep(ctx context.Context, prefix string) (int, error)
```
Sweep deletes the expired objects whose keys start with prefix and returns
the number deleted. Objects not written by Put are ignored. It returns an
error if the underlying Store does not implement Lister.


```go
func (e *Expiring) Take(ctx context.Context, key string) ([]byte, error)
```
Take atomically reads and removes key, returning ErrNotExist if it does not
exist or has expired.




### Type Lease
```go
type Lease struct {
	// contains filtered or unexported fields
}
```
Lease represents a lease, ie. a lock with an expiry time, held on a key in a
Store. Leases are advisory: they exclude only other clients that use leases
on the same key. Since expiry is determined using each client's clock, the
clocks of clients that share a lease must be loosely synchronized relative
to the lease's duration.

### Functions

```go
func Acquire(ctx context.Context, s Store, key string, ttl time.Duration, opts ...LeaseOption) (*Lease, error)
```
Acquire is like TryAcquire, but waits until the lease can be acquired or ctx
is done.


```go
func TryAcquire(ctx context.Context, s Store, key string, ttl time.Duration, opts ...LeaseOption) (*Lease, error)
```
TryAcquire acquires a lease on key, valid for ttl, if it is not held by
another owner or the other owner's lease has expired, otherwise it returns
an error wrapping ErrLeaseHeld.



### Methods

```go
func (l *Lease) Expires() time.Time
```
Expires returns the time at which the lease expires.


```go
func (l *Lease) Extend(ctx context.Context, ttl time.Duration) error
```
Extend extends the lease to expire ttl from now. It returns an error
wrapping ErrLeaseLost if the lease is no longer held.


```go
func (l *Lease) Key() string
```
Key returns the key that the lease is held on.


```go
func (l *Lease) Release(ctx context.Context) error
```
Release releases the lease. It returns an error wrapping ErrLeaseLost if the
lease is no longer held.




### Type LeaseOption
```go
type LeaseOption func(*leaseOptions)
```
LeaseOption represents an option to TryAcquire and Acquire.

### Functions

```go
func WithLeaseClock(now func() time.Time) LeaseOption
```
WithLeaseClock sets the clock used to set and check lease expiry.


```go
func WithLeasePollInterval(d time.Duration) LeaseOption
```
WithLeasePollInterval sets the interval at which Acquire checks whether a
held lease has become available.




### Type Lister
```go
type Lister interface {
	// List returns the keys that start with prefix. The order of the
	// keys is unspecified, and keys created or deleted concurrently may
	// or may not be returned.
	List(ctx context.Context, prefix string) iter.Seq2[string, error]
}
```
Lister is implemented by Stores that can list their keys.


### Type Locker
```go
type Locker interface {
	// Lock waits until the lock for key is held, or ctx is done, and returns
	// the function to release it. The release function takes its own
	// context so that the lock can be released after the context passed to
	// Lock is done. It reports an error if the lock was no longer held, for
	// example because a lease on it expired, in which case mutual exclusion
	// may have been violated while it was held.
	Lock(ctx context.Context, key string) (unlock func(ctx context.Context) error, err error)
}
```
Locker provides mutual exclusion on named keys, typically across processes
and hosts, and is used by Store implementations that cannot otherwise make
a read-modify-write sequence atomic to widen their Scope. A Locker excludes
only clients that use the same Locker implementation, and the same lock
namespace.

### Functions

```go
func NewLeaseLocker(s Store, prefix string, ttl time.Duration, opts ...LeaseOption) Locker
```
NewLeaseLocker returns a Locker that holds a lease, using Acquire,
on prefix+key in s for the duration of the lock. Its Scope is that of s,
and since the leases expire after ttl, ttl must exceed the time for which
a lock is held. Unlock reports an error wrapping ErrLeaseLost if the lease
expired and was taken by another client. prefix, and each key, must form a
valid Store key.




### Type Memory
```go
type Memory struct {
	// contains filtered or unexported fields
}
```
Memory is an in-memory Store and Lister whose guarantees hold within a
single process. Versions are never reused, even for identical contents.

### Functions

```go
func NewMemory() *Memory
```
NewMemory returns a new, empty, in-memory Store.



### Methods

```go
func (m *Memory) Delete(_ context.Context, key string, ifMatch Version) error
```
Delete implements Store.


```go
func (m *Memory) Get(_ context.Context, key string) ([]byte, Version, error)
```
Get implements Store.


```go
func (m *Memory) Len() int
```
Len returns the number of objects in the store.


```go
func (m *Memory) List(_ context.Context, prefix string) iter.Seq2[string, error]
```
List implements Lister. The keys are returned in lexical order as of the
time that List is called.


```go
func (m *Memory) Put(_ context.Context, key string, data []byte, opts PutOptions) (Version, error)
```
Put implements Store.


```go
func (m *Memory) Scope() Scope
```
Scope implements Store.


```go
func (m *Memory) Take(_ context.Context, key string) ([]byte, error)
```
Take implements Store.




### Type ObjectFS
```go
type ObjectFS interface {
	Get(ctx context.Context, path string) ([]byte, error)
	Put(ctx context.Context, path string, perm fs.FileMode, data []byte) error
	EnsurePrefix(ctx context.Context, path string, perm fs.FileMode) error
	Delete(ctx context.Context, path string) error
	// DeleteAll deletes all objects with the specified prefix.
	DeleteAll(ctx context.Context, prefix string) error
}
```
ObjectFS represents a writeable object store. It is intended to be backed
by cloud or local filesystems. The permissions may be ignored by some
implementations.

ObjectFS makes no guarantees regarding concurrent access: operations need
not be atomic, a concurrent Get may observe a partially written object and
concurrent Puts may interleave. Use Store when such guarantees are required.


### Type PutOptions
```go
type PutOptions struct {
	// IfMatch, if non-empty, requires that the object exists and that its
	// current version is IfMatch.
	IfMatch Version
	// IfAbsent requires that the object does not exist.
	IfAbsent bool
	// Perm is the permission used for the object where supported;
	// DefaultPerm is used if it is zero.
	Perm fs.FileMode
}
```
PutOptions specifies the preconditions and permissions for Put. IfMatch and
IfAbsent are mutually exclusive; if neither is set, Put is unconditional.

### Methods

```go
func (o PutOptions) Check(exists bool, current Version) error
```
Check returns ErrInvalidOptions if o is inconsistent and ErrConflict if
o's preconditions are not met by an object whose existence and current
version are given by exists and current. It is intended for use by Store
implementations.


```go
func (o PutOptions) FileMode() fs.FileMode
```
FileMode returns o.Perm, or DefaultPerm if it is zero.




### Type Scope
```go
type Scope int
```
Scope describes the set of clients across which a Store's atomicity
guarantees hold.

### Constants
### ScopeProcess, ScopeHost, ScopeGlobal
```go
const (
	// ScopeProcess guarantees hold only within a single process.
	ScopeProcess Scope = iota
	// ScopeHost guarantees hold across all processes on a single host.
	ScopeHost
	// ScopeGlobal guarantees hold across all clients of the store.
	ScopeGlobal
)
```



### Methods

```go
func (s Scope) String() string
```




### Type Store
```go
type Store interface {
	// Get returns the contents and current version of key, or ErrNotExist.
	Get(ctx context.Context, key string) ([]byte, Version, error)
	// Put atomically writes data to key subject to opts and returns its
	// new version. ErrConflict is returned if a precondition is not met.
	Put(ctx context.Context, key string, data []byte, opts PutOptions) (Version, error)
	// Delete removes key. If ifMatch is non-empty the object is only
	// removed if its current version is ifMatch, otherwise ErrConflict is
	// returned. ErrNotExist is returned if key does not exist.
	Delete(ctx context.Context, key string, ifMatch Version) error
	// Take atomically reads and removes key. Of any number of concurrent
	// calls for the same key, at most one succeeds and the others return
	// ErrNotExist.
	Take(ctx context.Context, key string) ([]byte, error)
	// Scope returns the scope over which the Store's guarantees hold.
	Scope() Scope
}
```
Store is a store of small objects that supports atomic, conditional
operations. All methods return ErrInvalidKey for keys that do not satisfy
ValidateKey. The data passed to Put is copied, and the data returned by Get
and Take is owned by the caller.

### Functions

```go
func FromObjectFS(ofs ObjectFS) Store
```
FromObjectFS returns a Store backed by ofs whose guarantees hold only
within the current process and only for access made via the returned Store:
operations on the same key are serialized using in-process locks
and versions are derived from object contents (see ContentVersion).
Keys are used as paths within ofs, which should therefore be rooted at
an appropriate location (eg. using localfs.NewRoot). Not-exist errors are
recognized via errors.Is(err, fs.ErrNotExist) or, if ofs implements it,
an IsNotExist(error) bool method.




### Type UpdateFunc
```go
type UpdateFunc func(old []byte, exists bool) ([]byte, error)
```
UpdateFunc computes the new contents of an object from its current contents.
exists is false if the object does not exist. Returning an error abandons
the update. It may be called multiple times and must not retain or modify
old.


### Type UpdateOption
```go
type UpdateOption func(*updateOptions)
```
UpdateOption represents an option to Update.

### Functions

```go
func WithUpdateAttempts(n int) UpdateOption
```
WithUpdateAttempts sets the maximum number of attempts made by Update.


```go
func WithUpdatePerm(perm fs.FileMode) UpdateOption
```
WithUpdatePerm sets the permissions used when writing the object.




### Type Version
```go
type Version string
```
Version is an opaque identifier for the current contents of an object.
Versions may only be compared for equality. Implementations that derive
the version from an object's contents (see ContentVersion) return the same
version for identical contents.

### Functions

```go
func ContentVersion(data []byte) Version
```
ContentVersion returns a Version derived from the contents of data. It is
intended for implementations that do not maintain versions natively.


```go
func Update(ctx context.Context, s Store, key string, fn UpdateFunc, opts ...UpdateOption) (Version, error)
```
Update atomically replaces the contents of key with the result of fn
applied to its current contents, retrying, with randomized backoff, when
a concurrent update intervenes. It returns the new version of the object,
the error returned by fn, the context's error or, if the maximum number of
attempts is exhausted, an error wrapping ErrConflict.







