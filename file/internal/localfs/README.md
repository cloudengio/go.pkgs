# Package [cloudeng.io/file/internal/localfs](https://pkg.go.dev/cloudeng.io/file/internal/localfs?tab=doc)

```go
import cloudeng.io/file/internal/localfs
```

Package localfs provides the local filesystem operations, including those
that use advisory file locks, that are shared by cloudeng.io/file/localfs
and cloudeng.io/file/objstore/localstore.

## Functions
### Func Lock
```go
func Lock(ctx context.Context, name string) (func() error, error)
```
Lock acquires an exclusive lock on the lock file name, creating it if
necessary, and returns a function that releases the lock.

### Func LockFile
```go
func LockFile(ctx context.Context, name string, flag int, perm fs.FileMode) (*lockedfile.File, error)
```
LockFile opens and locks name, with a shared lock if flag is O_RDONLY and
an exclusive lock otherwise. If ctx can be canceled it polls for the lock so
that waiting can be abandoned, otherwise it blocks.

### Func ReadFile
```go
func ReadFile(ctx context.Context, name string, locking bool) ([]byte, error)
```
ReadFile reads name, holding a shared lock on it while doing so if locking
is set.

### Func Remove
```go
func Remove(ctx context.Context, name string, locking bool) error
```
Remove removes name, first waiting for an exclusive lock on it if locking is
set and it is a regular file that can be locked.

### Func RemoveAll
```go
func RemoveAll(ctx context.Context, path string, locking bool) error
```
RemoveAll removes path and everything below it, locking each regular
file as per Remove if locking is set. When locking, every regular file is
removed via Remove, including those created while RemoveAll is running:
directories are removed individually, deepest first, and any that are not
empty because files were created in them concurrently are walked again,
up to maxRemoveAllPasses times, after which an error is returned.

### Func ReplaceFile
```go
func ReplaceFile(name string, data []byte, perm, dirPerm fs.FileMode) error
```
ReplaceFile atomically replaces name with data by writing it to a temporary
file in the same directory, creating that directory with dirPerm if
necessary, and renaming the temporary file to name. Readers therefore never
observe a partially written file. perm is applied to the file even if it
already exists. The data is not synced to stable storage.

### Func WriteFile
```go
func WriteFile(ctx context.Context, name string, data []byte, perm fs.FileMode, locking bool) error
```
WriteFile writes name, holding an exclusive lock on it while doing so if
locking is set. The file is truncated only once the lock is held.




