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
### DefaultBackoffInterval, DefaultBackoffSteps
```go
const (
	DefaultBackoffInterval = time.Millisecond
	DefaultBackoffSteps    = 6
)
```
DefaultBackoffInterval and DefaultBackoffSteps configure the backoff
returned by DefaultBackoff: each delay is drawn from an interval
that doubles on each retry, from DefaultBackoffInterval up to
DefaultBackoffInterval * 2^(DefaultBackoffSteps-1), ie. (0, 1ms) through (0,
32ms), after which every delay is drawn from (0, 32ms).

### DefaultLeasePollInterval
```go
const DefaultLeasePollInterval = 50 * time.Millisecond
```
DefaultLeasePollInterval is the longest interval between the attempts that
Acquire makes whilst a lease is held by another owner, ie. the interval that
DefaultLeaseBackoff draws each of its delays from.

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

### FileLockStripes
```go
const FileLockStripes = 64
```
FileLockStripes is the number of lock files used by NewFileLocker. Keys
are hashed to one of them, so two unrelated keys may share a lock file and
serialize against each other; this bounds the number of lock files in a lock
directory.

It determines file names on disk and so must be agreed by every process
locking over a given directory: two that disagree map the same key to
different files and both acquire it, which is what [ScopeHost] rules out.
Changing it is therefore an on-disk compatibility break, and every program
over a directory must be built against the same version of this package.

It is also the floor for the stripe count of a private in-process lock here
(see WithPrivateLock): fewer stripes than this make keys with distinct lock
files wait for each other, more add no false contention.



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
### Func ConflictError
```go
func ConflictError(key, reason string) error
```
ConflictError returns an error wrapping ErrConflict that identifies key
and why the precondition was not met. It is intended for use by Store
implementations, so that the errors they return are worded alike.

### Func DefaultBackoff
```go
func DefaultBackoff() ratecontrol.Backoff
```
DefaultBackoff returns the backoff taken between attempts at a conditional
write that lost a race, used by Update and Expiring when no other is
supplied (see WithUpdateBackoff and WithExpiringBackoff). Every delay is
randomized, not just the first, so that clients that begin contending at the
same instant neither retry together nor stay in step thereafter: two that
happen to draw similar delays are separated again by the next draw.

Its retries are unlimited, which leaves terminating the loop entirely to the
caller: each operation has its own attempt limit (see DefaultUpdateAttempts
and maxExpiringAttempts), and those, not the number of distinct delays,
are what bound the retrying. A replacement that limits its own retries is
permitted and shortens the loop accordingly: a done backoff abandons the
operation with the same error as an exhausted attempt limit.

A ratecontrol.Backoff is stateful and is not safe for concurrent use, which
is why the options take a function rather than a value: one instance is made
per operation, as ratecontrol's own WithBackoff and Controller.Backoff do.

### Func DefaultLeaseBackoff
```go
func DefaultLeaseBackoff() ratecontrol.Backoff
```
DefaultLeaseBackoff returns the backoff used by Acquire when no other is
supplied (see WithLeaseBackoff). Each delay is a fresh random duration in
(0, DefaultLeasePollInterval), so Acquire polls at a roughly constant rate
and clients waiting on one lease do not poll in step.

It does not escalate, since the wait is for a holder to release or for its
lease to expire rather than for contention to subside: a longer interval
would only delay noticing that the lease has become free, and the lease's
ttl already bounds the wait. The alternative is worth supplying for a store
that is expensive to poll, where the rate matters more than the latency;
see WithLeaseBackoff.

Its retries are unlimited, so Acquire waits until it holds the lease or ctx
is done. A replacement that limits its own retries bounds the wait instead:
Acquire then returns the last error it saw rather than waiting on.

### Func HashedKey
```go
func HashedKey(prefix string, parts ...string) string
```
HashedKey returns a valid key, below prefix, that uniquely identifies parts.
Distinct values of parts always yield distinct keys (with overwhelming
probability), even when they contain characters that are not valid in keys.
The key is made up of a readable, sanitized, form of parts followed by a
digest of parts. prefix must be empty or a valid key.

### Func InitProcessLock
```go
func InitProcessLock(stripes int) int
```
InitProcessLock initializes the process-wide KeyedMutex that FromObjectFS
uses unless told otherwise, with the specified number of stripes or
ctxsync.DefaultStripes if stripes is not positive, and returns the number of
stripes in use.

NewFileLocker does not use it by default, since for that Locker the file
locks provide the exclusion and the KeyedMutex is only an optimization that
has nothing to gain from being shared; WithProcessLock selects it there.

Only the first call allocates, and the first use of the lock counts as such
a call. The returned value is therefore the authoritative stripe count
and need not equal stripes: a caller that requires a particular number
must compare the result with what it asked for rather than assume it was
honoured, since init order across packages is not generally controllable.

Callers that need a stripe count of their own, or that must not share
stripes with the rest of the process, should pass WithPrivateLock to the
Store or Locker instead of configuring this one.

### Func NotExistError
```go
func NotExistError(key string) error
```
NotExistError returns an error wrapping ErrNotExist that identifies key.
It is intended for use by Store implementations, so that the errors they
return are worded alike.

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
func NewExpiring(s Store, now func() time.Time, opts ...ExpiringOption) *Expiring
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
Take reads and removes key, returning ErrNotExist if it does not exist or
has expired, and ErrNotExpiring for objects not written by Put. An object is
removed only once its contents have been decoded and are being returned to
the caller: an object that Take refuses is left in the store, as Get leaves
it, rather than being destroyed.

Unlike Store.Take this is not a single atomic operation but a read followed
by a conditional delete, retried, with randomized backoff, if the object
changes in between. The object returned is nevertheless the exact object
removed, so no two callers can be given the same object.




### Type ExpiringOption
```go
type ExpiringOption func(*Expiring)
```
ExpiringOption represents an option to NewExpiring.

### Functions

```go
func WithExpiringBackoff(backoff func() ratecontrol.Backoff) ExpiringOption
```
WithExpiringBackoff sets the backoff taken between attempts by Put and
Take, see DefaultBackoff for the default and for what is required of a
replacement. A nil argument, or one that returns nil, selects the default.
It is a function rather than a value because each operation takes its own
instance: one Expiring serves any number of concurrent operations.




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

A Lease is safe for concurrent use, so that a lease may be extended by
one goroutine whilst another uses, or releases, it. Extend and Release
are serialized with respect to each other, and Expires never blocks on the
store.

### Functions

```go
func Acquire(ctx context.Context, s Store, key string, ttl time.Duration, opts ...LeaseOption) (*Lease, error)
```
Acquire is like TryAcquire, but waits until the lease can be acquired or ctx
is done: it retries both while the lease is held by another owner and while
TryAcquire's conditional writes lose races, and so returns only once the
lease is held, ctx is done, or the store fails. The wait between attempts
is taken by the backoff, see DefaultLeaseBackoff and WithLeaseBackoff;
a backoff that limits its own retries bounds the wait, in which case the
last error seen is returned.


```go
func TryAcquire(ctx context.Context, s Store, key string, ttl time.Duration, opts ...LeaseOption) (*Lease, error)
```
TryAcquire acquires a lease on key, valid for ttl from the instant the store
accepts it, if it is not held by another owner or the other owner's lease
has expired.

It returns an error wrapping ErrLeaseHeld if an unexpired lease is held by
another owner, and one wrapping ErrConflict if maxLeaseAttempts conditional
writes each lost a race with another writer without any held lease being
found. The two call for different responses: the first means waiting for a
holder, the second that the lease may well be free and retrying is worth
while, which is what Acquire does with them.



### Methods

```go
func (l *Lease) Expires() time.Time
```
Expires returns the time at which the lease expires. The expiry it reports
is always one that the store accepted: a failed Extend leaves it unchanged.


```go
func (l *Lease) Extend(ctx context.Context, ttl time.Duration) error
```
Extend extends the lease to expire ttl from now, where now is the instant at
which the extension is written rather than that at which Extend was called:
a lease is valid for ttl from the store accepting it, not from before any
wait for a concurrent Extend or Release. It returns an error wrapping
ErrLeaseLost if the lease is no longer held, in which case neither Expires
nor the version used by Release is changed.


```go
func (l *Lease) Key() string
```
Key returns the key that the lease is held on.


```go
func (l *Lease) Release(ctx context.Context) error
```
Release releases the lease. It returns an error wrapping ErrLeaseLost if
the lease is no longer held. A released lease reports a zero Expires;
the version is retained so that a second Release reports ErrLeaseLost rather
than deleting a lease that another owner has since acquired.




### Type LeaseOption
```go
type LeaseOption func(*leaseOptions)
```
LeaseOption represents an option to TryAcquire and Acquire.

### Functions

```go
func WithLeaseBackoff(backoff func() ratecontrol.Backoff) LeaseOption
```
WithLeaseBackoff sets the backoff taken by Acquire between attempts whilst
the lease is held by another owner, see DefaultLeaseBackoff for the default
and for what is required of a replacement. A nil argument, or one that
returns nil, selects the default. It is a function rather than a value
because each Acquire takes its own instance.

It does not affect the conditional writes within a single attempt: those
lose races with other writers rather than waiting for a holder, and back off
as DefaultBackoff describes.


```go
func WithLeaseClock(now func() time.Time) LeaseOption
```
WithLeaseClock sets the clock used to set and check lease expiry.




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


### Type LockOption
```go
type LockOption func(*lockOptions)
```
LockOption selects the in-process locking used by a Store or Locker
constructed by this package.

### Functions

```go
func WithPrivateLock(stripes int) LockOption
```
WithPrivateLock selects a newly allocated KeyedMutex, with the specified
number of stripes or ctxsync.DefaultStripes if stripes is not positive, used
by the returned Store or Locker alone. Keys then cannot contend with those
used elsewhere in the process, at the cost of whatever exclusion the shared
lock was providing: see FromObjectFS and NewFileLocker, for which that cost
differs. It is the default for NewFileLocker, with FileLockStripes stripes.

A stripe count below that of whatever provides the exclusion serializes keys
that need not be: for NewFileLocker, fewer stripes than FileLockStripes make
keys with distinct lock files wait for each other, so a count there should
be FileLockStripes or more.


```go
func WithProcessLock() LockOption
```
WithProcessLock selects the process-wide lock, shared with every other
Store and Locker in this package that uses it, and initialized with
ctxsync.DefaultStripes stripes if InitProcessLock has not been called by the
time it is first used. It is the default for FromObjectFS, where the lock is
the exclusion and sharing it is what makes that exclusion cover the process;
it is not the default for NewFileLocker, see WithPrivateLock.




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
func NewFileLocker(dir string, opts ...LockOption) (Locker, error)
```
NewFileLocker returns a Locker that provides mutual exclusion on keys
using advisory file locks in dir, creating dir if necessary. Its Scope
is [ScopeHost]: it excludes any client, in this or any other process on
the same host, that uses a Locker over the same directory. It does not
exclude clients on other hosts, even when dir is on a shared filesystem,
since advisory file locking over network filesystems is not dependable.

Keys need not be valid Store keys and are never used as path elements:
each lock file is named from a hash of the key, so a key containing a path
separator, or one longer than the filesystem permits, is handled like any
other.

This is the implementation that a Store whose underlying storage cannot make
a read-modify-write sequence atomic — a Store over a keychain, credential
store or similar — needs in order to report [ScopeHost].

No lock may be taken whilst another is held: keys are striped, so any two
keys may map to one lock, and nesting deadlocks whether or not the keys are
equal.

The lock files provide the exclusion on their own, so no LockOption
can weaken [ScopeHost]; opts only choose the in-process lock that keeps
goroutines of this process from queueing on a file, which is faster under
contention on one key. It is private by default, so keys here do not contend
with equal keys used elsewhere in the process.


```go
func NewKeyedLocker(opts ...LockOption) Locker
```
NewKeyedLocker returns a Locker that provides mutual exclusion on keys using
an in-process keyed mutex. Its Scope is [ScopeProcess]: it excludes only
goroutines of this process, and nothing prevents another process, or a tool
operating on the same storage by other means, from interleaving with it.

It is what a Store whose underlying storage cannot make a read-modify-write
sequence atomic uses when it has no lock directory to work with, and so
cannot report [ScopeHost]; such a Store should offer [NewFileLocker] as the
alternative that widens its Scope.

The lock is the exclusion here, rather than an optimization over one, so by
default it is the process-wide lock, as for [FromObjectFS]: sharing it is
what makes the exclusion cover the process when two Stores are constructed
over the same backend. [WithPrivateLock] gives the returned Locker stripes
of its own, which is correct only when nothing else in the process reaches
the same objects.

Keys need not be valid Store keys. No lock may be taken whilst another is
held: keys are striped, so any two keys may map to one lock, and nesting
deadlocks whether or not the keys are equal.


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
func (m *Memory) Delete(ctx context.Context, key string, ifMatch Version) error
```
Delete implements Store.


```go
func (m *Memory) Get(ctx context.Context, key string) ([]byte, Version, error)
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
func (m *Memory) Put(ctx context.Context, key string, data []byte, opts PutOptions) (Version, error)
```
Put implements Store.


```go
func (m *Memory) Scope() Scope
```
Scope implements Store.


```go
func (m *Memory) Take(ctx context.Context, key string) ([]byte, error)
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
ValidateKey, and ctx.Err() for a context that is already done when they are
called, in preference to attempting the operation. The data passed to Put is
copied, and the data returned by Get and Take is owned by the caller.

### Functions

```go
func FromObjectFS(ofs ObjectFS, opts ...LockOption) Store
```
FromObjectFS returns a Store backed by ofs whose guarantees hold within
the current process: operations on the same key are serialized using the
package's process-wide lock (see InitProcessLock) and versions are derived
from object contents (see ContentVersion). Keys are used as paths within
ofs, which should therefore be rooted at an appropriate location (eg.
using localfs.NewRoot). Not-exist errors are recognized via errors.Is(err,
fs.ErrNotExist) or, if ofs implements it, an IsNotExist(error) bool method.
Every method reports ctx.Err() if ctx is done, including whilst waiting for
a key's lock, rather than blocking.

The in-process lock is the only thing that makes a read-modify-write
here atomic, so the shared lock is what allows the Store to report
[ScopeProcess]: any number of Stores over the same ofs exclude each other.
With WithPrivateLock the serialization covers only operations issued through
the returned Store, and it is then the caller's responsibility to ensure
that it is the only Store over ofs; two Stores over one ofs with private
locks will interleave a read-modify-write and lose writes.




### Type UpdateAction
```go
type UpdateAction int
```
UpdateAction is what an UpdateFunc asks Update to do with the object it was
given.

### Constants
### UpdateWrite, UpdateDelete, UpdateNone
```go
const (
	// UpdateWrite writes the data returned alongside it, conditional on the
	// object not having changed since it was read.
	UpdateWrite UpdateAction = iota
	// UpdateDelete removes the object, conditional on it not having changed
	// since it was read. Update returns an empty Version for it.
	UpdateDelete
	// UpdateNone leaves the object as it is and ends the update successfully,
	// returning the version that was read, or an empty Version if the object
	// does not exist. It is how an UpdateFunc declines to write without
	// reporting a failure, and costs nothing, unlike writing back what was
	// read.
	UpdateNone
)
```




### Type UpdateFunc
```go
type UpdateFunc func(old []byte, exists bool) (UpdateAction, []byte, error)
```
UpdateFunc decides what to do with the current contents of an object.
exists is false if the object does not exist, in which case old is nil.
The data returned is used only for UpdateWrite.

Returning an error abandons the update, which is how a condition that cannot
be expressed by PutOptions is enforced: an UpdateFunc that inspects old
and returns an error has refused the write having seen the value that any
write would have been conditional on, so the refusal is as atomic as the
write would have been. The error is returned to Update's caller unwrapped,
so a sentinel of the caller's own reaches it intact.

It is called once per attempt, immediately before the operation it asks for,
and may be called any number of times: anything derived from the current
time must be computed in it rather than passed into it, and anything it
reports to its caller through a captured variable must be assigned on every
call rather than only once. It must not retain or modify old.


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
func WithUpdateBackoff(backoff func() ratecontrol.Backoff) UpdateOption
```
WithUpdateBackoff sets the backoff taken between attempts, see
DefaultBackoff for the default and for what is required of a replacement.
A nil argument, or one that returns nil, selects the default.


```go
func WithUpdateOp(op string) UpdateOption
```
WithUpdateOp sets the name Update uses for the operation when it reports
that the attempt limit was exhausted, so that an operation built on Update
is not described as an update. It is "update" by default.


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
Update reads key, asks fn what to do with it and carries that out
conditional on the object not having changed in between, retrying,
with randomized backoff, when it has. It is the read-modify-write loop that
Store's conditional operations require: the retry rebases, so fn always sees
the current contents and the write it asks for is never applied to a value
another writer has since replaced.

It is also the loop on which the package's own compound operations are
built, and is general enough for others: see UpdateFunc and UpdateAction
for how to express a precondition that PutOptions cannot, a removal,
or a decision not to write.

It returns the new version of the object, or an empty Version for
UpdateDelete and for UpdateNone on an object that does not exist. The errors
it returns are fn's, unwrapped; the store's, for a failure that is not a
conflict; the context's; and, if the attempt limit or the backoff's own
retry limit is reached, an error wrapping ErrConflict.

Update rebases on a concurrent write and so must not be used where one
has to fail instead: an operation that may only proceed if a version it
already holds is still current, such as Lease.Extend, states that version in
PutOptions.IfMatch directly.







