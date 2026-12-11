# Package [cloudeng.io/file/objstore/sqlstore](https://pkg.go.dev/cloudeng.io/file/objstore/sqlstore?tab=doc)

```go
import cloudeng.io/file/objstore/sqlstore
```

Package sqlstore provides an objstore.Store backed by a single SQL table.

The table is the store's own, and its name, columns and key length are
configurable, so that it can be created within whatever schema encloses
it rather than requiring a schema of its own. Nothing else in that schema
is read or written: the store neither joins to other tables nor assumes
anything of them.

The store depends only on database/sql and so takes no driver dependency of
its own: the caller opens the database, and in doing so chooses the driver,
the connection pool and how the connection is authenticated. See Dialect for
the engines supported.

A read-modify-write is made atomic by a conditional UPDATE or INSERT whose
effect the database reports as a row count, so the store's guarantees are
the database's and its Scope is [objstore.ScopeGlobal]: every client of the
table excludes every other, with no Locker and no lock table.

## Constants
### DefaultKeyColumn, DefaultValueColumn, DefaultVersionColumn, DefaultUpdatedColumn
```go
const (
	DefaultKeyColumn     = "obj_key"
	DefaultValueColumn   = "obj_value"
	DefaultVersionColumn = "obj_version"
	DefaultUpdatedColumn = "obj_updated"
)
```
Default column names, see WithKeyColumn, WithValueColumn, WithVersionColumn
and WithUpdatedColumn.

### DefaultKeyLength
```go
const DefaultKeyLength = 512
```
DefaultKeyLength is the maximum key length, in bytes, used when
WithKeyLength is not supplied. It is the declared length of the key column
for dialects that need one, and keys longer than it are rejected with an
error wrapping [objstore.ErrInvalidKey] whatever the dialect, so that a key
is either valid for every store or for none.

### DefaultTable
```go
const DefaultTable = "objstore"
```
DefaultTable is the table used when WithTable is not supplied.

### DefaultTakeAttempts
```go
const DefaultTakeAttempts = 64
```
DefaultTakeAttempts bounds the attempts Take makes when the object is
concurrently replaced, see WithTakeBackoff for the wait between them.



## Types
### Type Dialect
```go
type Dialect interface {
	// Name identifies the dialect in errors.
	Name() string
	// Placeholder returns the placeholder for the nth parameter, counting
	// from one, eg. "?" or "$1".
	Placeholder(n int) string
	// QuoteIdent quotes a single identifier, which the caller has already
	// checked with ValidateIdent.
	QuoteIdent(ident string) string
	// KeyType returns the column type for the key, which is the table's
	// primary key. It must compare and order its values by byte, since
	// object keys are case sensitive and MySQL's default collation is not.
	// n is the maximum key length in bytes.
	KeyType(n int) string
	// ValueType returns the column type for the object's contents.
	ValueType() string
	// VersionType returns the column type for the version, a 32 character
	// hexadecimal string.
	VersionType() string
	// TimestampType returns the column type, including any default, for the
	// column that records when a row was last written.
	TimestampType() string
	// InsertIfAbsent returns a statement that inserts a row unless one with
	// the same key exists, reporting that case as zero rows affected rather
	// than as a duplicate key error. Doing so is what keeps the Store from
	// having to recognize each driver's unique constraint violation.
	InsertIfAbsent(t table, ph func(int) string) string
	// Upsert returns a statement that inserts a row or overwrites the
	// existing one.
	Upsert(t table, ph func(int) string) string
}
```
Dialect supplies the SQL that differs between database engines. The two
implementations provided are MySQL, which also serves Aurora MySQL and
MariaDB, and Postgres, which also serves Aurora PostgreSQL and Aurora DSQL.

A Dialect is consulted only when a Store is created: every statement is
built once and prepared thereafter, so an implementation need not be fast.

### Functions

```go
func MySQL() Dialect
```
MySQL returns the Dialect for MySQL 8 and later, which includes Aurora MySQL
and MariaDB.


```go
func Postgres() Dialect
```
Postgres returns the Dialect for PostgreSQL 9.5 and later, which includes
Aurora PostgreSQL and Aurora DSQL.




### Type Option
```go
type Option func(*options)
```
Option represents an option to New.

### Functions

```go
func WithKeyColumn(name string) Option
```
WithKeyColumn sets the name of the key column, which is the table's primary
key. The default is DefaultKeyColumn.


```go
func WithKeyLength(n int) Option
```
WithKeyLength sets the maximum key length in bytes, see DefaultKeyLength.
Increasing it beyond what the engine permits for a primary key is reported
when the table is created, not here: InnoDB allows 3072 bytes.


```go
func WithTable(name string) Option
```
WithTable sets the name of the table, which may be qualified by a schema or
database, as in "accounts.objstore". The default is DefaultTable.


```go
func WithTakeAttempts(n int) Option
```
WithTakeAttempts sets the maximum number of attempts made by Take,
see DefaultTakeAttempts.


```go
func WithTakeBackoff(backoff func() ratecontrol.Backoff) Option
```
WithTakeBackoff sets the backoff taken between Take's attempts.
A nil argument, or one that returns nil, selects objstore.DefaultBackoff,
whose documentation describes what is required of a replacement. It is a
function rather than a value because each Take takes its own instance:
a ratecontrol.Backoff is stateful and one Store serves any number of
concurrent operations.

A replacement that limits its own retries bounds Take independently of
WithTakeAttempts, ending it with the same error that exhausting the attempts
does.


```go
func WithUpdatedColumn(name string) Option
```
WithUpdatedColumn sets the name of the column that records when a row was
last written, which CreateTableDDL declares with a default and the store
never reads or writes. An empty name omits it from the DDL. The default is
DefaultUpdatedColumn.


```go
func WithValueColumn(name string) Option
```
WithValueColumn sets the name of the column holding an object's contents.
The default is DefaultValueColumn.


```go
func WithVersionColumn(name string) Option
```
WithVersionColumn sets the name of the column holding an object's version.
The default is DefaultVersionColumn.




### Type Store
```go
type Store struct {
	// contains filtered or unexported fields
}
```
Store is an objstore.Store and objstore.Lister backed by one SQL table.
It is safe for concurrent use, as the *sql.DB it is given is.

Versions are 16 random bytes in hexadecimal, generated for each write,
and so are unique to the write that produced them rather than derived from
an object's contents: an object written, changed and changed back has a
version that differs from the original, which is what Take requires.

objstore.PutOptions.Perm is ignored, there being no filesystem permission to
apply it to.

### Functions

```go
func New(db *sql.DB, d Dialect, opts ...Option) (*Store, error)
```
New returns a Store over db using the SQL of d, which must not be nil.
Nothing is read from db here and the table need not exist yet, see
CreateTable.

It returns an error if any configured identifier is not a plain SQL
identifier, ie. a non-empty string of letters, digits, '_' and '$' not
starting with a digit, with '.' permitted in a table name to separate it
from its schema. Identifiers cannot be passed as parameters and so are
interpolated into the statements; this is what makes doing so safe.



### Methods

```go
func (s *Store) CreateTable(ctx context.Context) error
```
CreateTable creates the store's table if it does not exist. It is provided
for tests and for a caller that owns the table outright; a caller whose
schema is managed elsewhere should apply CreateTableDDL with the rest of its
migrations instead.


```go
func (s *Store) CreateTableDDL() string
```
CreateTableDDL returns the statement that creates the store's table if it
does not exist. It is exported so that it can be applied by whatever manages
the enclosing schema's migrations, rather than by the store.


```go
func (s *Store) Delete(ctx context.Context, key string, ifMatch objstore.Version) error
```
Delete implements objstore.Store.


```go
func (s *Store) Get(ctx context.Context, key string) ([]byte, objstore.Version, error)
```
Get implements objstore.Store.


```go
func (s *Store) List(ctx context.Context, prefix string) iter.Seq2[string, error]
```
List implements objstore.Lister. The keys are returned in whatever order the
database yields them.


```go
func (s *Store) Put(ctx context.Context, key string, data []byte, opts objstore.PutOptions) (objstore.Version, error)
```
Put implements objstore.Store.


```go
func (s *Store) Scope() objstore.Scope
```
Scope implements objstore.Store. The conditional statements are evaluated by
the database, so the guarantees hold for every client of the table.


```go
func (s *Store) Take(ctx context.Context, key string) ([]byte, error)
```
Take implements objstore.Store. It is a read followed by a delete made
conditional on the version read, retried if the object is replaced in
between, so the object returned is the exact object removed and no two
callers are given the same one.

Each retry re-reads the object and so costs two round trips to the database;
a backoff is taken between them so that clients contending for one
key do not spend the attempt limit as fast as the network allows. See
WithTakeBackoff and WithTakeAttempts.







