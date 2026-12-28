# Package [cloudeng.io/logging/pagedlog](https://pkg.go.dev/cloudeng.io/logging/pagedlog?tab=doc)

```go
import cloudeng.io/logging/pagedlog
```

Package pagedlog provides paged access to newline separated logs, such as
JSON Lines, logfmt or plain text, that may be too large to load into memory.
It reads logs written by other programs, including logs that are being
appended to and rotated as they are read. Each line is one entry, which is
decoded by a Decoder, so any encoding with one entry per line is supported.

A log is an ordered set of files, newest first, such as a file and its
rotated backups (app.log, app.log.1, ...). A Reader returns pages of
entries, decoded from the log's lines, either backwards from the newest
entry (Latest, Before) or forwards from the oldest or from a given position
(After). Files are read in fixed size chunks, so the cost of reading a page
depends on the size of the page, not on the size of the log, and lines that
are longer than a configurable limit are skipped rather than accumulated.

A position in a log is a Cursor: a byte offset in a file, which is
identified by its identity in the file system rather than by its name,
so that a cursor remains valid when a log is rotated and its file renamed.
Once rotation deletes the file, reading backwards from the cursor returns
nothing, and reading forwards starts from the oldest entry that remains,
with Page.Reset set. If the file is instead rewritten in place, e.g.
truncated by copytruncate rotation, reading forwards starts from the
start of the file, again with Page.Reset set. See Cursor for how files are
identified and the limits of doing so.

The last line of a log's newest file is ignored until it is terminated by a
newline, since it may still be being written. Lines in older files need not
be terminated.

## Constants
### DefaultChunkSize, DefaultMaxLineSize
```go
const (
	// DefaultChunkSize is the default size of the chunks that files are read in.
	DefaultChunkSize = 32 * 1024
	// DefaultMaxLineSize is the default size of the longest line that is
	// decoded; longer lines are skipped.
	DefaultMaxLineSize = 1024 * 1024
)
```



## Variables
### ErrInvalidCursor
```go
ErrInvalidCursor = errors.New("pagedlog: invalid cursor")

```
ErrInvalidCursor is returned by Cursor.UnmarshalText for text that was not
produced by Cursor.MarshalText.

### ErrSkip
```go
ErrSkip = errors.New("pagedlog: skip line")

```
ErrSkip may be returned by a Decoder to skip a line without counting it in
Page.Skipped, e.g. to select only lines of interest.



## Functions
### Func SlogTextDecoder
```go
func SlogTextDecoder(line []byte) (slog.Record, error)
```
SlogTextDecoder is a Decoder for lines written by slog.TextHandler, such as

    time=2026-01-02T03:04:05.000Z level=INFO msg="hello world" id=7 g.k=v

The time, level and msg keys set the corresponding fields of the returned
record, which are left as their zero values if absent. All other keys,
including those of groups, whose names are joined with dots, are returned as
string attributes in the order they appear, since the text format does not
record their types. A line that is not in this format is an error.

### Func StringDecoder
```go
func StringDecoder(line []byte) (string, error)
```
StringDecoder is a Decoder that returns each line as a string.



## Types
### Type Cursor
```go
type Cursor struct {
	// File is the inode, or file index on Windows, of the file.
	File uint64
	// Offset is the byte offset in the file.
	Offset int64
	// contains filtered or unexported fields
}
```
Cursor is a position in a log: a byte offset in one of its files, which is
at the start of a line or at the end of the file. The zero Cursor refers to
no position.

A file is identified by its device, its inode (file index on Windows) and,
where the system and file system record one, its birth (creation) time,
as returned by cloudeng.io/sys/fileid. File systems reuse the inodes of
deleted files, and the birth time distinguishes the new file from the old in
all but rare cases, such as a file created within the same tick of a coarse
file system clock as the deleted one. A fingerprint of the file's first line
detects a file that has been rewritten in place, and also a reused inode
where the birth time is not available, unless the new file starts with the
same line.

Cursors may be held by the process that obtained them, or encoded with
MarshalText, e.g. as page tokens for the clients of an API, and decoded
with UnmarshalText, by any process with a Reader for the same files on the
same host. File identities are local to a host, and may change when a file
system is remounted, as device numbers can; a cursor whose file is not
found is treated as referring to a file that is no longer part of the log.
A cursor is meaningful only to a Reader for the log it came from: given to a
Reader for another log, it too refers to no file of that log.

Since a cursor may come from outside the process, a Reader does not trust
it. A cursor whose offset is not at the start of a line, as can happen for
a cursor that is stale or has been forged, is treated as referring to the
start of the next line, so that no partial line is ever returned. Reading
from a cursor only ever reads the files of the Reader's log.

Only cursors returned by a Reader, or decoded from them, carry the device,
birth time and fingerprint; a Cursor created from File and Offset alone
matches any file with that inode. Cursors are comparable, but a cursor
returned before a file's first line was complete has no fingerprint and so
differs from one for the same position returned later.

### Methods

```go
func (c Cursor) IsZero() bool
```
IsZero reports whether c is the zero Cursor.


```go
func (c Cursor) MarshalText() ([]byte, error)
```
MarshalText encodes c as a compact, URL-safe string, which is empty for
the zero Cursor. It includes all of c, including the file identity and
fingerprint that are not otherwise accessible, so that UnmarshalText
recreates c exactly. The encoding reveals the device, inode, birth time and
a hash of the first line of c's file, but nothing else about the file.


```go
func (c *Cursor) UnmarshalText(text []byte) error
```
UnmarshalText decodes text produced by MarshalText. It returns an error
wrapping ErrInvalidCursor, and leaves c unchanged, if text is malformed or
has a negative offset. A well formed cursor may still be stale or forged:
see Cursor for how a Reader treats a cursor that no longer refers to a line
of its log.




### Type Decoder
```go
type Decoder[T any] func(line []byte) (T, error)
```
Decoder decodes a line of a log, which does not include its terminating
newline, or a carriage return before it, and is never empty. White space
is otherwise left as is. The line must not be retained since its storage is
reused. A Decoder returns ErrSkip to skip a line; any other error skips it
and counts it in Page.Skipped.

### Functions

```go
func JSONDecoder[T any]() Decoder[T]
```
JSONDecoder returns a Decoder that uses json.Unmarshal. Lines that consist
only of white space are skipped.




### Type Entry
```go
type Entry[T any] struct {
	Value      T
	Start, End Cursor
}
```
Entry is a value decoded from a line of a log, together with where the line
is: between Start and End, which includes the line's newline.


### Type Option
```go
type Option func(*options)
```
Option configures a Reader.

### Functions

```go
func WithChunkSize(n int) Option
```
WithChunkSize sets the size of the chunks that files are read in, which is
at least 64 bytes.


```go
func WithMaxLineSize(n int) Option
```
WithMaxLineSize sets the size of the longest line that is decoded;
longer lines are skipped, and counted in Page.Skipped, without being held in
memory.




### Type Page
```go
type Page[T any] struct {
	// Entries are the entries read, in the order read.
	Entries []Entry[T]
	// Next is where to continue reading from. When reading backwards it is
	// set only if HasMore is. When reading forwards it is set whenever the
	// log has a file, so that entries appended later can be read from it.
	Next Cursor
	// HasMore reports whether there may be more entries in the direction read.
	HasMore bool
	// Skipped is the number of lines that were skipped because they could
	// not be decoded or were longer than the maximum line size.
	Skipped int
	// Reset is set when reading forwards from a cursor whose file no longer
	// exists, or has been truncated to before the cursor, so that reading
	// restarted from the oldest entry, or the start of the truncated file.
	Reset bool
}
```
Page is a page of entries read from a log: newest first when read backwards
and oldest first when read forwards.


### Type Reader
```go
type Reader[T any] struct {
	// contains filtered or unexported fields
}
```
Reader reads pages of entries from a log. It holds no open files or other
state between calls and is safe for concurrent use; each call reads the
log's files as they are when it starts.

### Functions

```go
func NewReader[T any](decode Decoder[T], files []string, opts ...Option) *Reader[T]
```
NewReader returns a Reader for the log made up of files, newest first,
which decodes lines with decode, which must not be nil. Files that do not
exist are treated as empty.



### Methods

```go
func (r *Reader[T]) After(ctx context.Context, c Cursor, limit int) (Page[T], error)
```
After returns up to limit of the entries after c, oldest first, or of the
log's oldest entries if c is the zero Cursor. If c's file is no longer
part of the log, reading starts from the oldest entry, and if it has been
rewritten in place, e.g. truncated by copytruncate rotation, from the start
of that file; in either case Page.Reset is set. See Cursor.


```go
func (r *Reader[T]) Before(ctx context.Context, c Cursor, limit int) (Page[T], error)
```
Before returns up to limit of the entries before c, newest first. The page
is empty if c's file is no longer part of the log or has been rewritten in
place, see Cursor.


```go
func (r *Reader[T]) Files() []string
```
Files returns the log's files, newest first.


```go
func (r *Reader[T]) Head(ctx context.Context) (Cursor, error)
```
Head returns the position after the log's newest complete line, from which
After returns only entries appended later, or the zero Cursor if the log has
no files.


```go
func (r *Reader[T]) Latest(ctx context.Context, limit int) (Page[T], error)
```
Latest returns up to limit of the log's newest entries, newest first.






## Examples
### [ExampleReader](https://pkg.go.dev/cloudeng.io/logging/pagedlog?tab=doc#example-Reader)




