# Package [cloudeng.io/file/objstore/internal/stripes](https://pkg.go.dev/cloudeng.io/file/objstore/internal/stripes?tab=doc)

```go
import cloudeng.io/file/objstore/internal/stripes
```

Package stripes provides a fixed size set of mutexes selected by key.

## Constants
### N
```go
const N = 64
```
N is the number of stripes.



## Functions
### Func Index
```go
func Index(key string) int
```
Index returns the stripe used for key.



## Types
### Type Mutexes
```go
type Mutexes [N]sync.Mutex
```
Mutexes is a set of N mutexes.

### Methods

```go
func (m *Mutexes) For(key string) *sync.Mutex
```
For returns the mutex used for key.







