# Package [cloudeng.io/sync/ctxsync](https://pkg.go.dev/cloudeng.io/sync/ctxsync?tab=doc)

```go
import cloudeng.io/sync/ctxsync
```

Package ctxsync provides context aware synchronisation primitives.

## Constants
### DefaultStripes
```go
const DefaultStripes = 64
```
DefaultStripes is the number of lock stripes used by a KeyedMutex when not
otherwise specified.



## Types
### Type KeyedMutex
```go
type KeyedMutex struct {
	// contains filtered or unexported fields
}
```
KeyedMutex provides context-aware mutual exclusion on string keys using
a fixed number of lock stripes. A key always maps to the same stripe,
so holders of the same key exclude each other, but distinct keys may share
a stripe and so occasionally wait for each other. This bounds memory use
without tracking, or cleaning up, a lock per key. Waiting for a stripe is
abandoned when the context is done. The locks are held in-process only.

### Functions

```go
func NewKeyedMutex(stripes int) *KeyedMutex
```
NewKeyedMutex returns a KeyedMutex with the specified number of stripes,
or DefaultStripes if stripes is not positive.



### Methods

```go
func (k *KeyedMutex) Lock(ctx context.Context, key string) (unlock func(), err error)
```
Lock acquires the lock for key and returns the function that releases it,
which must be called exactly once. It returns ctx.Err() if ctx is done
before the lock is acquired. Locks are not reentrant.




### Type SingleFlight
```go
type SingleFlight struct {
	// contains filtered or unexported fields
}
```
SingleFlight mirrors golang.org/x/sync/singleflight.Group but with different
handling of context cancellation. In particular, if a shared invocation
returns with a canceled or timed out context, but the caller's context is
not canceled, SingleFlight will reissue the invocation. This handles the
case where one invocation has its context canceled, but others have not and
hence could potentially succeed if reissued.

### Functions

```go
func New() *SingleFlight
```
New creates a new SingleFlight instance.



### Methods

```go
func (g *SingleFlight) Do(ctx context.Context, key string, fn func() (any, error)) (v any, err error, shared bool)
```
Do is like singleflight.Group.Do but with different handling of context
cancellation. In particular, if a shared invocation returns with a canceled
or timed out context, but the caller's context is not canceled, SingleFlight
will reissue the invocation.


```go
func (g *SingleFlight) DoChan(ctx context.Context, key string, fn func() (any, error)) <-chan singleflight.Result
```
DoChan is like singleflight.Group.DoChan but with different handling of
context cancellation. In particular, if a shared invocation returns with a
canceled or timed out context, but the caller's context is not canceled,
SingleFlight will reissue the invocation.


```go
func (g *SingleFlight) Forget(key string)
```




### Type WaitGroup
```go
type WaitGroup struct {
	// contains filtered or unexported fields
}
```
WaitGroup is a context-aware sync.WaitGroup. The zero value is ready to use.
Unlike sync.WaitGroup, it is safe to call Add immediately after a Wait that
returned due to context cancellation.

### Methods

```go
func (wg *WaitGroup) Add(delta int)
```
Add adds delta to the WaitGroup counter. If the counter transitions from
zero to positive a new completion channel is allocated. If the counter
transitions from positive to zero all blocked Wait calls are unblocked.
It panics if the counter goes negative.


```go
func (wg *WaitGroup) Done()
```
Done decrements the WaitGroup counter by one.


```go
func (wg *WaitGroup) Go(f func())
```
Go calls f in a new goroutine and adds that task to the WaitGroup. When f
returns, the task is removed from the WaitGroup. If f panics, the task is
not removed to ensure the panic remains fatal.


```go
func (wg *WaitGroup) Wait(ctx context.Context)
```
Wait blocks until the WaitGroup counter reaches zero or the context is
canceled, whichever comes first.






## Examples
### [ExampleWaitGroup](https://pkg.go.dev/cloudeng.io/sync/ctxsync?tab=doc#example-WaitGroup)




