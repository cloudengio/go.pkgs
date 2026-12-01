# Package [cloudeng.io/algo/container/stream](https://pkg.go.dev/cloudeng.io/algo/container/stream?tab=doc)

```go
import cloudeng.io/algo/container/stream
```

Package stream provides generic building blocks for scanning and iterating
over streams of items, such as the results of a paginated API, the rows of
a query or the entries of a directory. A stream is implemented by providing
a Pop or PopN function, and the Scanner and Iter built on it then fetch
items in batches, optionally ahead of their consumption, so that the
implementation need only say how to obtain the next items. NewReader applies
the same prefetching to an io.Reader, such as a decompressor.

## Constants
### DefaultBatchSize, DefaultPrefetch, DefaultConcurrency
```go
const (
	// DefaultBatchSize is the number of items requested from a PopN at a time.
	DefaultBatchSize = 64
	// DefaultPrefetch is the number of batches fetched ahead of their use.
	DefaultPrefetch = 2
	// DefaultConcurrency is the number of concurrent calls made by Map and
	// NewIndexedScanner.
	DefaultConcurrency = 4
)
```

### DefaultChunkSize
```go
const DefaultChunkSize = 256 * 1024
```
DefaultChunkSize is the number of bytes that NewReader reads at a time
unless WithBatchSize is used.



## Functions
### Func Iter
```go
func Iter[T any](ctx context.Context, popn PopN[T], opts ...Option) iter.Seq2[T, error]
```
Iter returns an iterator over the items of the stream implemented by popn,
as used with range. If the stream ends with an error it is yielded,
along with the zero value, as the last element. The items are prefetched
as per NewScanner, and the prefetching is stopped when the iteration ends,
whether or not it was run to the end.

### Func NewReader
```go
func NewReader(r io.Reader, opts ...Option) io.ReadCloser
```
NewReader returns an io.ReadCloser that reads r ahead of its caller,
in chunks of WithBatchSize bytes (DefaultChunkSize if not set), using a
goroutine, so that reading r overlaps with the caller's use of the data. At
most WithPrefetch+1 chunks (DefaultPrefetch if not set) are held, regardless
of the size of the stream. The data read before an error is returned before
that error. Data is returned in chunks by WriteTo, as used by io.Copy,
without being copied.

There are two ways to use NewReader with a decompressor:

    // 1. Wrap the decompressor to overlap decompression with the
    // processing of its output.
    zr, _ := gzip.NewReader(src)
    rd := stream.NewReader(zr)

    // 2. Wrap the source to overlap reading it, from disk or the network,
    // with decompression.
    zr, _ := gzip.NewReader(stream.NewReader(src))

Both can be used together. Each adds a goroutine that runs one stage of the
pipeline, so the elapsed time approaches that of the slowest stage rather
than the sum of them all, provided that there are cores for them to run on.
A decompressor is not itself parallelised, so, for example, if decompression
is the slowest stage the elapsed time is still that of decompression,
plus the processing of the final chunk.

Close stops the prefetching and waits for the goroutine doing it, which may
be blocked in a call to r.Read, to exit. If r can block indefinitely, close
it first, or concurrently, to unblock it. Close does not close r, which can
be used again once Close returns. A Reader is not safe for concurrent use.



## Types
### Type Option
```go
type Option func(*options)
```
Option represents an option for NewScanner, NewIndexedScanner, Iter and Map.

### Functions

```go
func WithBatchSize(n int) Option
```
WithBatchSize sets the number of items requested from a PopN at a time,
DefaultBatchSize if n is less than one.


```go
func WithConcurrency(n int) Option
```
WithConcurrency sets the number of concurrent calls made by Map and
NewIndexedScanner, DefaultConcurrency if n is less than one. It has no
effect on other Scanners.


```go
func WithPrefetch(n int) Option
```
WithPrefetch sets the number of batches that are fetched, by a goroutine,
ahead of the batch being consumed, including one that is being fetched,
so that fetching overlaps with consuming. Zero disables prefetching, so that
the PopN is only called, from the caller's goroutine, when more items are
needed. The default is DefaultPrefetch.




### Type Pop
```go
type Pop[T any] func(ctx context.Context) (item T, empty bool, err error)
```
Pop returns the next item of a stream. The item is only valid if empty is
false and err is nil; empty is true when the stream has no more items.


### Type PopAt
```go
type PopAt[T any] func(ctx context.Context, seq int, items []T) (n int, empty bool, err error)
```
PopAt fills items, from the start, with batch seq of a stream, where seq
counts from zero, and is otherwise as per PopN. Unlike a PopN it may be
called concurrently, for different values of seq, and must therefore be able
to fetch any batch without the result of the previous one, as is the case
for pages numbered by the API, offsets or the blocks of a file. For a seq
that is at or beyond the end of the stream it should return no items with
empty set, without doing any real work, since calls are made speculatively,
ahead of knowing where the stream ends.


### Type PopN
```go
type PopN[T any] func(ctx context.Context, items []T) (n int, empty bool, err error)
```
PopN fills items, from the start, with as many as len(items) of the next
items of a stream, and returns the number that it stored in n. Empty is true
if the stream has no more items beyond those n, which may be zero, so that
an implementation that finds the end of the stream whilst filling items
need not be called again. A PopN must make progress: it must not return
zero items, with empty false and no error, since that is a stream that never
ends. If err is not nil the n items are still valid, but the stream is over.
ctx is only valid for the duration of the call: it must not be retained,
or used to start work that outlives the call.

### Functions

```go
func PopNFrom[T any](pop Pop[T]) PopN[T]
```
PopNFrom returns a PopN that is implemented using pop, for streams that can
only supply one item at a time.




### Type Scanner
```go
type Scanner[T any] struct {
	// contains filtered or unexported fields
}
```
Scanner iterates over the items of a stream, in the manner of bufio.Scanner:

    sc := stream.NewScanner(popn)
    defer sc.Close()
    for sc.Scan(ctx) {
        item := sc.Data()
    }
    if err := sc.Err(); err != nil {
        ...
    }

A Scanner is not safe for concurrent use.

### Functions

```go
func FromSlice[T any](s []T, opts ...Option) *Scanner[T]
```
FromSlice returns a Scanner for the items of s, for use as the input to Map.
The slice is read, never modified, and must not be changed whilst the
Scanner is in use. There is no prefetching, since there is nothing to wait
for, and so no need to Close the Scanner unless it is used with Map.


```go
func Map[K, V any](in *Scanner[K], fn func(context.Context, K) (V, error), opts ...Option) *Scanner[V]
```
Map returns a Scanner for the stream obtained by calling fn on each of
the items of in, which is typically a listing of the things to be fetched
or processed by fn. fn is called concurrently, WithConcurrency at a time,
but the results are returned in the order of the items of in. in is consumed
by the Scanner returned, which closes it when closed or once the stream has
ended; it must not otherwise be used.

If fn returns an error the stream ends with that error, after the results
for the items that preceded it; fn is not called for any item after it.
The context passed to fn is that of the Scan that requested the batch.
WithBatchSize and WithPrefetch apply to the Scanner returned and the batch
size should be several times the concurrency, since the calls to fn for one
batch complete before the next batch is started.


```go
func NewIndexedScanner[T any](popat PopAt[T], opts ...Option) *Scanner[T]
```
NewIndexedScanner returns a Scanner for the stream implemented by popat
that calls it WithConcurrency at a time, and returns the batches in the
order of seq. WithPrefetch bounds how far ahead of the batch being consumed
calls are made, and so the number of batches held in memory; it is raised
to the concurrency if it is lower. With a prefetch of zero popat is called
sequentially, by Scan.

If a batch ends the stream, with empty or an error, then the results for
later batches are discarded and the calls for them cancelled. If several
calls fail, the error of the lowest seq, rather than the first to fail,
is returned.

As per NewScanner, Close must be called if the Scanner is not used to the
end, and the context passed to Scan is used for the calls it initiates.


```go
func NewScanner[T any](popn PopN[T], opts ...Option) *Scanner[T]
```
NewScanner returns a Scanner for the stream implemented by popn.
The goroutine that the Scanner uses for prefetching is started by the first
call to Scan, and runs until the stream is exhausted or Close is called.
Close must be called if the Scanner is not used to the end.



### Methods

```go
func (s *Scanner[T]) Close() error
```
Close stops prefetching, waiting for the goroutine that does so to exit, and
releases the resources of the Scanner. It is safe to call more than once.
Scan returns false after Close.


```go
func (s *Scanner[T]) Data() T
```
Data returns the item found by the most recent call to Scan.


```go
func (s *Scanner[T]) Err() error
```
Err returns the error, if any, that ended the scan: that returned by the
PopN, or the error of the context if it was done. It is nil if the stream
was exhausted, or the Scanner closed.


```go
func (s *Scanner[T]) Scan(ctx context.Context) bool
```
Scan advances to the next item, which is then available via Data. It returns
false when there are no more items, either because the stream has been
exhausted or because of an error, which Err returns.

ctx is passed to each call to the PopN that this call to Scan initiates,
which, when prefetching, is a call for a batch that will be consumed by a
later Scan. It must therefore remain valid for as long as the Scanner is
used; if it is done the scan ends with its error.






## Examples
### [ExampleIter](https://pkg.go.dev/cloudeng.io/algo/container/stream?tab=doc#example-Iter)

### [ExampleNewReader_decompressor](https://pkg.go.dev/cloudeng.io/algo/container/stream?tab=doc#example-NewReader_decompressor)
Wrapping a decompressor overlaps decompression with the processing of its
output.

### [ExampleNewReader_source](https://pkg.go.dev/cloudeng.io/algo/container/stream?tab=doc#example-NewReader_source)
Wrapping the source of a decompressor overlaps reading the source, from disk
or the network, with decompression.

### [ExampleScanner](https://pkg.go.dev/cloudeng.io/algo/container/stream?tab=doc#example-Scanner)




