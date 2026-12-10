# Package [cloudeng.io/file/localfs](https://pkg.go.dev/cloudeng.io/file/localfs?tab=doc)

```go
import cloudeng.io/file/localfs
```


## Constants
### DefaultLargeFileBlockSize
```go
const DefaultLargeFileBlockSize = 1024 * 1024 * 16 // Default block size is 16 MiB.
```

### DefaultPrefetch
```go
const DefaultPrefetch = 2000
```
DefaultPrefetch is the default number of entries that must be read from a
directory before the remainder is prefetched.



## Functions
### Func NewLevelScanner
```go
func NewLevelScanner(path string, openwait time.Duration) filewalk.LevelScanner
```



## Types
### Type AnonymousReadFile
```go
type AnonymousReadFile struct {
	io.Reader
}
```
AnonymousReadFile is a wrapper around an io.Reader that implements the
ReadFileFS interface by reading from the underlying reader and ignoring
the file name passed to ReadFile or ReadFileCtx. It's useful for wrapping
os.Stdin for example.

### Methods

```go
func (arf AnonymousReadFile) ReadFile(_ string) ([]byte, error)
```


```go
func (arf AnonymousReadFile) ReadFileCtx(_ context.Context, _ string) ([]byte, error)
```




### Type AnonymousWriteFile
```go
type AnonymousWriteFile struct {
	io.Writer
}
```
AnonymousWriteFile is a wrapper around an io.Writer that implements the
WriteFileFS interface by writing to the underlying writer and ignoring the
file name passed to WriteFile or WriteFileCtx. It's useful for wrapping
os.Stdout for example.

### Methods

```go
func (awf AnonymousWriteFile) WriteFile(_ string, data []byte, _ fs.FileMode) error
```


```go
func (awf AnonymousWriteFile) WriteFileCtx(_ context.Context, _ string, data []byte, _ fs.FileMode) error
```




### Type LargeFile
```go
type LargeFile struct {
	// contains filtered or unexported fields
}
```
LargeFile is a wrapper around a file that supports reading large files in
blocks. It implements the largefile.Reader interface.

### Functions

```go
func NewLargeFile(file *os.File, blockSize int, digest digests.Hash) (*LargeFile, error)
```
NewLargeFile creates a new LargeFile instance that wraps the provided file
and uses the specified block size for reading. The supplied digest is simply
returned by the Digest() method and is not used to validate the file's
contents directly.



### Methods

```go
func (lf *LargeFile) ContentLengthAndBlockSize() (int64, int)
```
ContentLengthAndBlockSize implements largefile.Reader.


```go
func (lf *LargeFile) Digest() digests.Hash
```
Digest implements largefile.Reader.


```go
func (lf *LargeFile) GetReader(_ context.Context, from, to int64) (io.ReadCloser, largefile.RetryResponse, error)
```
GetReader implements largefile.Reader.


```go
func (lf *LargeFile) Name() string
```
Name implements largefile.Reader.




### Type Option
```go
type Option func(o *options)
```

### Functions

```go
func WithDeleteLocking() Option
```
WithDeleteLocking makes Delete wait for exclusive access to a regular
file before removing it, and DeleteAll do so for every regular file below
the path. Directories, symbolic links and files that cannot be opened for
writing (and so cannot be locked) are removed without locking. A client that
was already waiting for the lock of a file when it is removed proceeds to
operate on the removed file. As with WithFileLocking, the lock is held only
on Unix systems while the file is removed, and is released just before on
Windows, which cannot remove an open file. The Ctx variants stop waiting
when the context is done.


```go
func WithFileLocking() Option
```
WithFileLocking makes ReadFile, ReadFileCtx, WriteFile, WriteFileCtx,
Get and Put (the objstore.ObjectFS reads and writes) hold an advisory lock
on the file for the duration of the call, so that a write excludes all other
locked readers and writers, and reads exclude writers but not each other.
The lock is taken with the same mechanism as cloudeng.io/os/lockedfile and
so also excludes other processes that use it. Writes truncate the file only
once the lock is held. The Ctx variants stop waiting for a lock, and return
the context's error, when the context is done. Open and OpenCtx are not
locked, and Delete and DeleteAll are locked only with WithDeleteLocking.
Locking is advisory, so clients that do not lock are not excluded.


```go
func WithPrefetch(minEntries int) Option
```
WithPrefetch configures scanners to read the remainder of a directory in the
background, overlapping IO with the processing of each batch of entries,
once at least minEntries entries have been read from it and more remain.
Small directories are thus read synchronously. The default is
DefaultPrefetch, a value of zero or less disables prefetching.


```go
func WithScannerOpenWait(d time.Duration) Option
```
WithScannerOpenWait configures the amount of time to wait for the scanner to
open a file before timing out. If zero then no timeout is applied and open
is called directly.




### Type R
```go
type R struct {
	*T
	// contains filtered or unexported fields
}
```
R represents a local filesystem tree that is rooted at a specified
directory.

### Functions

```go
func NewRoot(root string, opts ...Option) *R
```
NewRoot returns an instance of file.FS that provides access to the local
filesystem tree rooted at the specified directory.



### Methods

```go
func (f *R) Base(path string) string
```


```go
func (f *R) Delete(ctx context.Context, path string) error
```


```go
func (f *R) DeleteAll(ctx context.Context, path string) error
```


```go
func (f *R) EnsurePrefix(ctx context.Context, path string, perm fs.FileMode) error
```


```go
func (f *R) Get(ctx context.Context, path string) ([]byte, error)
```


```go
func (f *R) IsNotExist(err error) bool
```


```go
func (f *R) IsPermissionError(err error) bool
```


```go
func (f *R) Join(components ...string) string
```


```go
func (f *R) LevelScanner(prefix string) filewalk.LevelScanner
```


```go
func (f *R) Lstat(ctx context.Context, path string) (file.Info, error)
```


```go
func (f *R) Open(name string) (fs.File, error)
```


```go
func (f *R) OpenCtx(ctx context.Context, name string) (fs.File, error)
```


```go
func (f *R) Put(ctx context.Context, path string, perm fs.FileMode, data []byte) error
```


```go
func (f *R) ReadFile(name string) ([]byte, error)
```


```go
func (f *R) ReadFileCtx(ctx context.Context, name string) ([]byte, error)
```


```go
func (f *R) Readlink(ctx context.Context, path string) (string, error)
```


```go
func (f *R) Scheme() string
```


```go
func (f *R) Stat(ctx context.Context, path string) (file.Info, error)
```


```go
func (f *R) SysXAttr(existing any, merge file.XAttr) any
```


```go
func (f *R) WriteFile(name string, data []byte, perm fs.FileMode) error
```


```go
func (f *R) WriteFileCtx(ctx context.Context, name string, data []byte, perm fs.FileMode) error
```


```go
func (f *R) XAttr(ctx context.Context, name string, info file.Info) (file.XAttr, error)
```




### Type T
```go
type T struct {
	// contains filtered or unexported fields
}
```
T represents the local filesystem. It implements file.FS, objstore.ObjectFS
and filewalk.FS.

### Functions

```go
func New(opts ...Option) *T
```
New returns an instance of file.FS that provides access to the local
filesystem.



### Methods

```go
func (f *T) Base(path string) string
```


```go
func (f *T) Delete(ctx context.Context, path string) error
```


```go
func (f *T) DeleteAll(ctx context.Context, path string) error
```


```go
func (f *T) EnsurePrefix(_ context.Context, path string, perm fs.FileMode) error
```


```go
func (f *T) Get(ctx context.Context, path string) ([]byte, error)
```


```go
func (f *T) IsNotExist(err error) bool
```


```go
func (f *T) IsPermissionError(err error) bool
```


```go
func (f *T) Join(components ...string) string
```


```go
func (f *T) LevelScanner(prefix string) filewalk.LevelScanner
```


```go
func (f *T) Lstat(_ context.Context, path string) (file.Info, error)
```


```go
func (f *T) Open(name string) (fs.File, error)
```


```go
func (f *T) OpenCtx(_ context.Context, name string) (fs.File, error)
```


```go
func (f *T) Put(ctx context.Context, path string, perm fs.FileMode, data []byte) error
```


```go
func (f *T) ReadFile(name string) ([]byte, error)
```


```go
func (f *T) ReadFileCtx(ctx context.Context, name string) ([]byte, error)
```


```go
func (f *T) Readlink(_ context.Context, path string) (string, error)
```


```go
func (f *T) Scheme() string
```


```go
func (f *T) Stat(_ context.Context, path string) (file.Info, error)
```


```go
func (f *T) SysXAttr(existing any, merge file.XAttr) any
```


```go
func (f *T) WriteFile(name string, data []byte, perm fs.FileMode) error
```


```go
func (f *T) WriteFileCtx(ctx context.Context, name string, data []byte, perm fs.FileMode) error
```


```go
func (f *T) XAttr(_ context.Context, name string, info file.Info) (file.XAttr, error)
```







