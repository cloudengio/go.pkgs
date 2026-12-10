# Package [cloudeng.io/file/objstore/objstoretest](https://pkg.go.dev/cloudeng.io/file/objstore/objstoretest?tab=doc)

```go
import cloudeng.io/file/objstore/objstoretest
```

Package objstoretest provides a conformance test suite for objstore.Store
implementations.

## Functions
### Func Increment
```go
func Increment(ctx context.Context, s objstore.Store, key string) error
```
Increment atomically increments the decimal counter stored in key.

### Func Run
```go
func Run(t *testing.T, newStore func(t *testing.T) objstore.Store)
```
Run runs the conformance tests against stores created by newStore, which is
called once per sub-test and must return an empty store.




