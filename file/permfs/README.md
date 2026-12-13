# Package [cloudeng.io/file/permfs](https://pkg.go.dev/cloudeng.io/file/permfs?tab=doc)

```go
import cloudeng.io/file/permfs
```

Package permfs wraps the file package's filesystem interfaces to enforce the
file rules of a cloudeng.io/cmdutil/permissions configuration on every path
that is accessed through them.

Reading a path, including opening it, listing it, and its metadata,
needs permissions.KindFileRead; writing needs permissions.KindFileWrite. A
path that is not allowed gets an error wrapping permissions.ErrAccessDenied
and fs.ErrPermission, and the wrapped filesystem's IsPermissionError reports
it as a permission error.

Rules are evaluated by permissions.Access, which resolves symbolic links
for the "file" scheme. For other schemes, such as object stores, paths are
matched as written, rooted and cleaned but not resolved; see WithLocal.

## Types
### Type FS
```go
type FS struct {
	file.FS
	// contains filtered or unexported fields
}
```
FS wraps a file.FS, checking read access to every path.

### Functions

```go
func NewFS(fs file.FS, access *permissions.Access, opts ...Option) *FS
```
NewFS returns a file.FS that allows the accesses that access allows to fs.



### Methods

```go
func (f *FS) IsPermissionError(err error) bool
```
IsPermissionError implements file.FS, additionally reporting the errors
returned for a path that the rules do not allow.


```go
func (f *FS) Lstat(ctx context.Context, name string) (file.Info, error)
```
Lstat implements file.FS.


```go
func (f *FS) Open(name string) (fs.File, error)
```
Open implements fs.FS.


```go
func (f *FS) OpenCtx(ctx context.Context, name string) (fs.File, error)
```
OpenCtx implements file.FS.


```go
func (f *FS) Readlink(ctx context.Context, name string) (string, error)
```
Readlink implements file.FS.


```go
func (f *FS) Stat(ctx context.Context, name string) (file.Info, error)
```
Stat implements file.FS.


```go
func (f *FS) XAttr(ctx context.Context, name string, fi file.Info) (file.XAttr, error)
```
XAttr implements file.FS.




### Type Option
```go
type Option func(*checker)
```
Option configures a wrapper.

### Functions

```go
func WithLocal(local bool) Option
```
WithLocal states whether paths are local file system paths, which are
resolved and made absolute before they are matched, or names in another
namespace, such as object store keys, which are matched as written.
NewFS determines it from the wrapped filesystem's scheme, and the other
constructors default to true.




### Type ReadFileFS
```go
type ReadFileFS struct {
	// contains filtered or unexported fields
}
```
ReadFileFS wraps a file.ReadFileFS, checking read access to every path.

### Functions

```go
func NewReadFileFS(fs file.ReadFileFS, access *permissions.Access, opts ...Option) *ReadFileFS
```
NewReadFileFS returns a file.ReadFileFS that allows the reads that access
allows. Its paths are local file system paths.



### Methods

```go
func (r *ReadFileFS) ReadFile(name string) ([]byte, error)
```
ReadFile implements file.ReadFileFS.


```go
func (r *ReadFileFS) ReadFileCtx(ctx context.Context, name string) ([]byte, error)
```
ReadFileCtx implements file.ReadFileFS.




### Type ReadWriteFileFS
```go
type ReadWriteFileFS struct {
	*ReadFileFS
	*WriteFileFS
}
```
ReadWriteFileFS wraps a file.ReadWriteFileFS, checking read access for reads
and write access for writes.

### Functions

```go
func NewReadWriteFileFS(fs file.ReadWriteFileFS, access *permissions.Access, opts ...Option) *ReadWriteFileFS
```
NewReadWriteFileFS returns a file.ReadWriteFileFS that allows the accesses
that access allows. Its paths are local file system paths.




### Type WriteFileFS
```go
type WriteFileFS struct {
	// contains filtered or unexported fields
}
```
WriteFileFS wraps a file.WriteFileFS, checking write access to every path.

### Functions

```go
func NewWriteFileFS(fs file.WriteFileFS, access *permissions.Access, opts ...Option) *WriteFileFS
```
NewWriteFileFS returns a file.WriteFileFS that allows the writes that access
allows. Its paths are local file system paths.



### Methods

```go
func (w *WriteFileFS) WriteFile(name string, data []byte, perm fs.FileMode) error
```
WriteFile implements file.WriteFileFS.


```go
func (w *WriteFileFS) WriteFileCtx(ctx context.Context, name string, data []byte, perm fs.FileMode) error
```
WriteFileCtx implements file.WriteFileFS.







