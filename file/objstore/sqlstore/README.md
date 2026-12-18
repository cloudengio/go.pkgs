# Package [cloudeng.io/file/objstore/sqlstore](https://pkg.go.dev/cloudeng.io/file/objstore/sqlstore?tab=doc)

```go
import cloudeng.io/file/objstore/sqlstore
```

Package sqlstore provides an objstore.Store backed by a single SQL table.

The table is described by a Schema, which names it and its columns,
and may be created by the store's CreateTableDDL or by whatever manages the
enclosing schema, such as an ORM's migrations, provided that it meets the
requirements Schema documents; Store.Check verifies them. Nothing else in
the enclosing schema is read or written: the store neither joins to other
tables nor assumes anything of them.

The store depends only on database/sql and so takes no driver dependency of
its own: the caller opens the database, and in doing so chooses the driver,
the connection pool and how the connection is authenticated. Its statements
are issued on a Conn, which may be a *sql.DB, a transaction, or an ORM's
connection, see Conn and Store.With. See Dialect for the engines supported.

A read-modify-write is made atomic by a conditional UPDATE or INSERT whose
effect the database reports as a row count, so the store's guarantees are
the database's and its Scope is [objstore.ScopeGlobal]: every client of the
table excludes every other, with no Locker and no lock table.

## Constants
### DefaultTable, DefaultKeyColumn, DefaultValueColumn, DefaultVersionColumn, DefaultUpdatedColumn
```go
const (
	DefaultTable         = "objstore"
	DefaultKeyColumn     = "obj_key"
	DefaultValueColumn   = "obj_value"
	DefaultVersionColumn = "obj_version"
	DefaultUpdatedColumn = "obj_updated"
)
```
DefaultTable and the Default*Column constants are the names DefaultSchema
uses.

### CheckPrefix
```go
const CheckPrefix = "sqlstore-check/"
```
CheckPrefix is the key prefix under which Check writes its probe objects.

### DefaultKeyLength
```go
const DefaultKeyLength = 512
```
DefaultKeyLength is the maximum key length, in bytes, used when
Schema.KeyLength is not set. Keys longer than the schema's KeyLength are
rejected with an error wrapping [objstore.ErrInvalidKey] whatever the
dialect, so that a key is either valid for every store or for none.

### DefaultTakeAttempts
```go
const DefaultTakeAttempts = 64
```
DefaultTakeAttempts bounds the attempts Take makes when the object is
concurrently replaced, see WithTakeBackoff for the wait between them.



## Types
### Type Conn
```go
type Conn interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}
```
Conn is what a Store issues its statements on. It is satisfied by *sql.DB,
*sql.Tx and *sql.Conn, and by any interface with these methods, which
includes gorm's ConnPool: a gorm connection or transaction can be used as
gormDB.Statement.ConnPool without this package depending on gorm.


### Type Dialect
```go
type Dialect interface {
	// Name identifies the dialect in errors.
	Name() string
	// Placeholder returns the placeholder for the nth parameter, counting
	// from one, eg. "?" or "$1".
	Placeholder(n int) string
	// QuoteIdent quotes a single identifier, which the caller has already
	// checked is a plain identifier.
	QuoteIdent(ident string) string
	// KeyType returns the column type for the key, which is the table's
	// primary key. It must compare its values by byte, since object keys
	// are case sensitive and MySQL's default collation is not.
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
	// CurrentTimestamp returns the expression the store writes to that
	// column.
	CurrentTimestamp() string
	// IsConflict reports whether err is the database refusing a statement or
	// a commit because of a concurrent transaction, such that retrying it
	// may succeed: a serialization failure or a deadlock.
	IsConflict(err error) bool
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
Aurora PostgreSQL and Aurora DSQL. DSQL's optimistic concurrency control
reports a conflict at commit, as SQLSTATE 40001 with an OC000 or OC001
message, which IsConflict recognizes.




### Type Option
```go
type Option func(*options)
```
Option represents an option to New.

### Functions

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




### Type Schema
```go
type Schema struct {
	// Table is the table's name, which may be qualified by a schema or
	// database, as in "accounts.objstore".
	Table string
	// Key, Value and Version name the required columns.
	Key, Value, Version string
	// Updated names the optional column recording when a row was last
	// written, and is empty if there is none.
	Updated string
	// KeyLength is the maximum key length in bytes, DefaultKeyLength if not
	// positive. It is the declared length of the key column in the DDL for
	// dialects that need one: InnoDB allows a primary key of 3072 bytes.
	KeyLength int
}
```
Schema describes the table a Store uses. The table may be created by
CreateTableDDL, or by whatever manages the enclosing schema, such as an
ORM's migrations, provided that it meets these requirements:

  - Key is the primary key, or at least unique and NOT NULL, and compares
    its values by byte, so that keys differing only in case or accents
    are distinct. It holds at least KeyLength bytes. On MySQL this means
    a binary type such as VARBINARY, since the default collation is case
    insensitive; on Postgres TEXT is suitable.
  - Value holds arbitrary bytes, of any length that will be stored, and is
    NOT NULL: BYTEA on Postgres, LONGBLOB or a smaller BLOB on MySQL.
  - Version holds a 32 character string and is NOT NULL.
  - Updated, if named, accepts the dialect's current timestamp. The store
    sets it on every write and never reads it; it is there for anyone
    looking for stale rows.

Other columns are permitted only if they have defaults, since the store
writes these columns alone. Store.Check verifies the requirements that can
be observed by using the table.

### Functions

```go
func DefaultSchema() Schema
```
DefaultSchema returns the schema with the default names, including an
Updated column, and the default key length.




### Type Store
```go
type Store struct {
	// contains filtered or unexported fields
}
```
Store is an objstore.Store and objstore.Lister backed by one SQL table.
It is safe for concurrent use if its Conn is, as a *sql.DB is and a *sql.Tx
is not.

Versions are 16 random bytes in hexadecimal, generated for each write,
and so are unique to the write that produced them rather than derived from
an object's contents: an object written, changed and changed back has a
version that differs from the original, which is what Take requires.

A failure that the dialect reports as a conflict between concurrent
transactions, such as a serialization failure, is returned wrapping
[objstore.ErrConflict] as well as the driver's error, so that Take,
objstore.Update and the other callers that retry on ErrConflict retry it.

objstore.PutOptions.Perm is ignored, there being no filesystem permission to
apply it to.

### Functions

```go
func New(c Conn, d Dialect, schema Schema, opts ...Option) (*Store, error)
```
New returns a Store that issues its statements on c using the SQL of d,
over the table that schema describes. Nothing is read from c here and the
table need not exist yet, see CreateTableDDL and Check.

It returns an error if any of the schema's names is not a plain SQL
identifier, ie. a non-empty string of letters, digits, '_' and '$' not
starting with a digit, with '.' permitted in a table name to separate it
from its schema. Identifiers cannot be passed as parameters and so are
interpolated into the statements; this is what makes doing so safe.



### Methods

```go
func (s *Store) Check(ctx context.Context) (err error)
```
Check verifies, by writing, reading, listing and deleting probe objects
under CheckPrefix, that the table meets the requirements that Schema
documents and that can be observed: that it exists with the named columns,
that keys differing only in case or trailing space are distinct,
that a key of KeyLength bytes is stored without truncation, that values of
arbitrary bytes are returned unchanged and that a duplicate key is refused.
It is intended for a table created by something other than CreateTableDDL,
and is best run once at startup rather than per request.

The probe objects are deleted before it returns, unless the database fails
while it runs.


```go
func (s *Store) CreateTable(ctx context.Context) error
```
CreateTable applies CreateTableDDL.


```go
func (s *Store) CreateTableDDL() string
```
CreateTableDDL returns a statement that creates a table meeting the schema's
requirements if it does not exist. It is for a caller that does not manage
the table some other way, and may be applied with the enclosing schema's
migrations or by CreateTable.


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


```go
func (s *Store) With(c Conn) *Store
```
With returns a Store over the same table that issues its statements on c
instead, typically a transaction, so that the store's writes commit or roll
back with the caller's own. The Store it is called on is unchanged.

Within a transaction, a conflict that the database reports aborts the
transaction on some engines, Postgres for one, so retrying it is then the
caller's business, by retrying the transaction: Take's own retries can only
fail.







