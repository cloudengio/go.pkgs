# Package [cloudeng.io/net/http/httpfs](https://pkg.go.dev/cloudeng.io/net/http/httpfs?tab=doc)

```go
import cloudeng.io/net/http/httpfs
```


## Constants
### DefaultLargeFileBlockSize
```go
const DefaultLargeFileBlockSize = 1024 * 16 // Default block size is 16 KiB.
```



## Variables
### ErrNoRangeSupport
```go
ErrNoRangeSupport = &errNoRangeSupport{}

```



## Functions
### Func NewLargeFile
```go
func NewLargeFile(ctx context.Context, name string, opts ...LargeFileOption) (largefile.Reader, error)
```
OpenLargeFile opens a large file for concurrent reading using
file.largefile.Reader.



## Types
### Type Downloader
```go
type Downloader struct {
	// contains filtered or unexported fields
}
```
Downloader facilitates downloading files using largefile with configurable
options.

### Functions

```go
func NewDownloader() *Downloader
```
NewDownloader creates a new Downloader instance.



### Methods

```go
func (d *Downloader) DownloadFile(ctx context.Context, u, dest string) (int64, error)
```
DownloadFile downloads the file from the specified URL to the destination
path using a temporary file for the download process that is renamed to the
destination path on successful completion. The partial download file has a
suffix of ".partialdownload". See WithResume for checkpointed downloads.


```go
func (d *Downloader) WithDownloaderOptions(opts ...largefile.DownloadOption) *Downloader
```
WithDownloaderOptions appends the specified largefile.DownloadOptions to the
Downloader.


```go
func (d *Downloader) WithReaderOptions(opts ...LargeFileOption) *Downloader
```
WithReaderOptions appends the specified LargeFileOptions to the Downloader.


```go
func (d *Downloader) WithResume() *Downloader
```
WithResume enables checkpointed downloads: DownloadFile then uses
largefile.Download, so that an interrupted download leaves its partial
state (dest+".partial" and dest+".index", or in the directory set by
largefile.WithDownloadDir) and a subsequent call for the same file fetches
only the missing blocks. Without it, any partial download is discarded.




### Type FS
```go
type FS struct {
	// contains filtered or unexported fields
}
```

### Functions

```go
func New(client *http.Client, options ...Option) *FS
```
New creates a new instance of file.FS backed by http/https.



### Methods

```go
func (fs *FS) Base(p string) string
```


```go
func (fs *FS) IsNotExist(err error) bool
```


```go
func (fs *FS) IsPermissionError(err error) bool
```


```go
func (fs *FS) Join(components ...string) string
```


```go
func (fs *FS) Lstat(_ context.Context, _ string) (file.Info, error)
```
Lstat issues a head request but will not follow redirects.


```go
func (fs *FS) Open(name string) (fs.File, error)
```
Open implements fs.FS.


```go
func (fs *FS) OpenCtx(ctx context.Context, name string) (fs.File, error)
```
OpenCtx implements file.FS.


```go
func (fs *FS) ReadFile(name string) ([]byte, error)
```
ReadFile implements file.ReadFileFS.


```go
func (fs *FS) ReadFileCtx(ctx context.Context, name string) ([]byte, error)
```
ReadFileCtx implements file.ReadFileFS.


```go
func (fs *FS) Readlink(_ context.Context, _ string) (string, error)
```
Readlink returns the contents of a redirect without following it.


```go
func (fs *FS) Scheme() string
```
Scheme implements fs.FS.


```go
func (fs *FS) Stat(_ context.Context, _ string) (file.Info, error)
```
Stat issues a head request and will follow redirects.


```go
func (fs *FS) SysXAttr(existing any, merge file.XAttr) any
```


```go
func (fs *FS) XAttr(_ context.Context, _ string, info file.Info) (file.XAttr, error)
```




### Type LargeFile
```go
type LargeFile struct {
	// contains filtered or unexported fields
}
```
LargeFile implements largefile.Reader for large files accessed via HTTP.
Such files must support range requests, and the "Accept-Ranges" header must
be set to "bytes". If the server does not support range requests, it returns
ErrNoRangeSupport. A HEAD request is made to the file to determine its
content length and digest (if available). The file must be capable of being
read concurrently in blocks of a specified range. Partial reads are treated
as errors.

### Methods

```go
func (f *LargeFile) ContentLengthAndBlockSize() (int64, int)
```


```go
func (f *LargeFile) Digest() digests.Hash
```


```go
func (f *LargeFile) GetReader(ctx context.Context, from, to int64) (io.ReadCloser, largefile.RetryResponse, error)
```


```go
func (f *LargeFile) Name() string
```
Name implements largefile.Reader.




### Type LargeFileOption
```go
type LargeFileOption func(o *largeFileOptions)
```

### Functions

```go
func WithDefaultRetryDelay(delay time.Duration) LargeFileOption
```
WithDefaultRetryDelay sets the default retry delay for HTTP requests.
This is used when the server responds with a 503 Service Unavailable status
but does not provide a Retry-After header or that header cannot be parsed.
The default value is 1 minute.


```go
func WithLargeFileBlockSize(blockSize int) LargeFileOption
```
WithLargeFileBlockSize sets the block size for reading large files.


```go
func WithLargeFileDigest(dig digests.Hash) LargeFileOption
```
WithLargeFileDigest sets the digest for the large file.


```go
func WithLargeFileLogger(slog *slog.Logger) LargeFileOption
```
WithLargeFileLogger sets the logger. If not set, a discard logger is used.


```go
func WithLargeFileRoundTripper(rt http.RoundTripper) LargeFileOption
```
WithLargeFileRoundTripper sets the http.RoundTripper used for making
requests, allowing requests to be wrapped, for example to add authentication
or instrumentation. It overrides WithLargeFileTransport if used after it.


```go
func WithLargeFileTransport(transport *http.Transport) LargeFileOption
```
WithLargeFileTransport sets the HTTP transport for making requests, if not
set a simple default is used. It overrides WithLargeFileRoundTripper if used
after it.


```go
func WithLargeFileUserAgent(userAgent string) LargeFileOption
```
WithLargeFileUserAgent sets the User-Agent header sent with every request.
Some servers, such as Wikimedia's, reject Go's default User-Agent.




### Type Option
```go
type Option func(o *options)
```

### Functions

```go
func WithHTTPScheme() Option
```




### Type Response
```go
type Response struct {
	// When the response was received.
	When time.Time

	// Fields copied from the http.Response.
	Headers                http.Header
	Trailers               http.Header
	ContentLength          int64
	StatusCode             int
	ProtoMajor, ProtoMinir int
	TransferEncoding       []string
}
```
Response is a redacted version of http.Response that can be marshaled using
gob.





