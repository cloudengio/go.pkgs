// Copyright 2026 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

// Package sqlstore provides an objstore.Store backed by a single SQL table.
//
// The table is described by a Schema, which names it and its columns, and may
// be created by the store's CreateTableDDL or by whatever manages the
// enclosing schema, such as an ORM's migrations, provided that it meets the
// requirements Schema documents; Store.Check verifies them. Nothing else in
// the enclosing schema is read or written: the store neither joins to other
// tables nor assumes anything of them.
//
// The store depends only on database/sql and so takes no driver dependency of
// its own: the caller opens the database, and in doing so chooses the driver,
// the connection pool and how the connection is authenticated. Its statements
// are issued on a Conn, which may be a *sql.DB, a transaction, or an ORM's
// connection, see Conn and Store.With. See Dialect for the engines
// supported.
//
// A read-modify-write is made atomic by a conditional UPDATE or INSERT whose
// effect the database reports as a row count, so the store's guarantees are
// the database's and its Scope is [objstore.ScopeGlobal]: every client of the
// table excludes every other, with no Locker and no lock table.
package sqlstore

import (
	"bytes"
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"iter"
	"strings"

	"cloudeng.io/algo/ratecontrol"
	"cloudeng.io/file/objstore"
)

// DefaultTable and the Default*Column constants are the names DefaultSchema
// uses.
const (
	DefaultTable         = "objstore"
	DefaultKeyColumn     = "obj_key"
	DefaultValueColumn   = "obj_value"
	DefaultVersionColumn = "obj_version"
	DefaultUpdatedColumn = "obj_updated"
)

// DefaultKeyLength is the maximum key length, in bytes, used when
// Schema.KeyLength is not set. Keys longer than the schema's KeyLength are
// rejected with an error wrapping [objstore.ErrInvalidKey] whatever the
// dialect, so that a key is either valid for every store or for none.
const DefaultKeyLength = 512

// DefaultTakeAttempts bounds the attempts Take makes when the object is
// concurrently replaced, see WithTakeBackoff for the wait between them.
const DefaultTakeAttempts = 64

// likeEscape is the escape character used with LIKE when listing. It is not
// '\', which MySQL also treats as an escape within string literals.
const likeEscape = '!'

// Conn is what a Store issues its statements on. It is satisfied by
// *sql.DB, *sql.Tx and *sql.Conn, and by any interface with these methods,
// which includes gorm's ConnPool: a gorm connection or transaction can be
// used as gormDB.Statement.ConnPool without this package depending on gorm.
type Conn interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// Schema describes the table a Store uses. The table may be created by
// CreateTableDDL, or by whatever manages the enclosing schema, such as an
// ORM's migrations, provided that it meets these requirements:
//
//   - Key is the primary key, or at least unique and NOT NULL, and compares
//     its values by byte, so that keys differing only in case or accents are
//     distinct. It holds at least KeyLength bytes. On MySQL this means a
//     binary type such as VARBINARY, since the default collation is case
//     insensitive; on Postgres TEXT is suitable.
//   - Value holds arbitrary bytes, of any length that will be stored, and is
//     NOT NULL: BYTEA on Postgres, LONGBLOB or a smaller BLOB on MySQL.
//   - Version holds a 32 character string and is NOT NULL.
//   - Updated, if named, accepts the dialect's current timestamp. The store
//     sets it on every write and never reads it; it is there for anyone
//     looking for stale rows.
//
// Other columns are permitted only if they have defaults, since the store
// writes these columns alone. Store.Check verifies the requirements that
// can be observed by using the table.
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

// DefaultSchema returns the schema with the default names, including an
// Updated column, and the default key length.
func DefaultSchema() Schema {
	return Schema{
		Table:     DefaultTable,
		Key:       DefaultKeyColumn,
		Value:     DefaultValueColumn,
		Version:   DefaultVersionColumn,
		Updated:   DefaultUpdatedColumn,
		KeyLength: DefaultKeyLength,
	}
}

// table holds the identifiers a Store uses, each already quoted for its
// dialect, updated being empty if the schema has no such column.
type table struct {
	name, key, value, version, updated string
}

// Option represents an option to New.
type Option func(*options)

type options struct {
	attempts int
	backoff  func() ratecontrol.Backoff
}

// WithTakeAttempts sets the maximum number of attempts made by Take, see
// DefaultTakeAttempts.
func WithTakeAttempts(n int) Option {
	return func(o *options) { o.attempts = max(n, 1) }
}

// WithTakeBackoff sets the backoff taken between Take's attempts. A nil
// argument, or one that returns nil, selects objstore.DefaultBackoff, whose
// documentation describes what is required of a replacement. It is a function
// rather than a value because each Take takes its own instance: a
// ratecontrol.Backoff is stateful and one Store serves any number of
// concurrent operations.
//
// A replacement that limits its own retries bounds Take independently of
// WithTakeAttempts, ending it with the same error that exhausting the
// attempts does.
func WithTakeBackoff(backoff func() ratecontrol.Backoff) Option {
	return func(o *options) { o.backoff = backoff }
}

// Store is an objstore.Store and objstore.Lister backed by one SQL table. It
// is safe for concurrent use if its Conn is, as a *sql.DB is and a *sql.Tx
// is not.
//
// Versions are 16 random bytes in hexadecimal, generated for each write, and
// so are unique to the write that produced them rather than derived from an
// object's contents: an object written, changed and changed back has a
// version that differs from the original, which is what Take requires.
//
// A failure that the dialect reports as a conflict between concurrent
// transactions, such as a serialization failure, is returned wrapping
// [objstore.ErrConflict] as well as the driver's error, so that Take,
// objstore.Update and the other callers that retry on ErrConflict retry it.
//
// objstore.PutOptions.Perm is ignored, there being no filesystem permission
// to apply it to.
type Store struct {
	conn     Conn
	dialect  Dialect
	t        table
	keyLen   int
	attempts int
	backoff  func() ratecontrol.Backoff

	get, insertIfAbsent, updateIfMatch, upsert string
	del, delIfMatch, exists, list, listAll     string
}

// New returns a Store that issues its statements on c using the SQL of d,
// over the table that schema describes. Nothing is read from c here and the
// table need not exist yet, see CreateTableDDL and Check.
//
// It returns an error if any of the schema's names is not a plain SQL
// identifier, ie. a non-empty string of letters, digits, '_' and '$' not
// starting with a digit, with '.' permitted in a table name to separate it
// from its schema. Identifiers cannot be passed as parameters and so are
// interpolated into the statements; this is what makes doing so safe.
func New(c Conn, d Dialect, schema Schema, opts ...Option) (*Store, error) {
	if c == nil {
		return nil, errors.New("sqlstore: nil Conn")
	}
	if d == nil {
		return nil, errors.New("sqlstore: nil Dialect")
	}
	o := options{attempts: DefaultTakeAttempts}
	for _, fn := range opts {
		fn(&o)
	}
	if schema.KeyLength <= 0 {
		schema.KeyLength = DefaultKeyLength
	}
	t, err := quoteTable(d, schema)
	if err != nil {
		return nil, err
	}
	s := &Store{conn: c, dialect: d, t: t, keyLen: schema.KeyLength,
		attempts: o.attempts, backoff: o.backoff}
	s.prepare()
	return s, nil
}

// With returns a Store over the same table that issues its statements on c
// instead, typically a transaction, so that the store's writes commit or roll
// back with the caller's own. The Store it is called on is unchanged.
//
// Within a transaction, a conflict that the database reports aborts the
// transaction on some engines, Postgres for one, so retrying it is then the
// caller's business, by retrying the transaction: Take's own retries can
// only fail.
func (s *Store) With(c Conn) *Store {
	cp := *s
	cp.conn = c
	return &cp
}

// quoteTable validates and quotes the schema's identifiers.
func quoteTable(d Dialect, schema Schema) (table, error) {
	t := table{}
	var err error
	if t.name, err = quoteQualified(d, schema.Table, "table"); err != nil {
		return t, err
	}
	for _, c := range []struct {
		what string
		name string
		into *string
	}{
		{"key column", schema.Key, &t.key},
		{"value column", schema.Value, &t.value},
		{"version column", schema.Version, &t.version},
	} {
		if *c.into, err = quoteIdent(d, c.name, c.what); err != nil {
			return t, err
		}
	}
	if schema.Updated != "" {
		if t.updated, err = quoteIdent(d, schema.Updated, "updated column"); err != nil {
			return t, err
		}
	}
	return t, nil
}

// quoteQualified validates and quotes a name that may be qualified, ie. one
// whose parts are separated by '.'.
func quoteQualified(d Dialect, name, what string) (string, error) {
	if name == "" {
		return "", fmt.Errorf("sqlstore: empty %s name", what)
	}
	parts := strings.Split(name, ".")
	quoted := make([]string, 0, len(parts))
	for _, p := range parts {
		q, err := quoteIdent(d, p, what)
		if err != nil {
			return "", err
		}
		quoted = append(quoted, q)
	}
	return strings.Join(quoted, "."), nil
}

// quoteIdent validates and quotes a single identifier. Quoting alone is not
// enough: an identifier containing the dialect's own quote character could
// otherwise be escaped into something that still parses.
func quoteIdent(d Dialect, name, what string) (string, error) {
	if name == "" {
		return "", fmt.Errorf("sqlstore: empty %s name", what)
	}
	for i, r := range name {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r == '_', r == '$':
		case r >= '0' && r <= '9' && i > 0:
		default:
			return "", fmt.Errorf("sqlstore: invalid %s name %q: not a plain SQL identifier", what, name)
		}
	}
	return d.QuoteIdent(name), nil
}

// prepare builds the statements, which are fixed for the life of the Store.
func (s *Store) prepare() {
	ph := s.dialect.Placeholder
	s.get = fmt.Sprintf("SELECT %s, %s FROM %s WHERE %s = %s",
		s.t.value, s.t.version, s.t.name, s.t.key, ph(1))
	s.insertIfAbsent = s.dialect.InsertIfAbsent(s.t, ph)
	s.upsert = s.dialect.Upsert(s.t, ph)
	touch := ""
	if s.t.updated != "" {
		touch = fmt.Sprintf(", %s = %s", s.t.updated, s.dialect.CurrentTimestamp())
	}
	s.updateIfMatch = fmt.Sprintf("UPDATE %s SET %s = %s, %s = %s%s WHERE %s = %s AND %s = %s",
		s.t.name, s.t.value, ph(1), s.t.version, ph(2), touch, s.t.key, ph(3), s.t.version, ph(4))
	s.del = fmt.Sprintf("DELETE FROM %s WHERE %s = %s", s.t.name, s.t.key, ph(1))
	s.delIfMatch = fmt.Sprintf("DELETE FROM %s WHERE %s = %s AND %s = %s",
		s.t.name, s.t.key, ph(1), s.t.version, ph(2))
	s.exists = fmt.Sprintf("SELECT 1 FROM %s WHERE %s = %s", s.t.name, s.t.key, ph(1))
	s.list = fmt.Sprintf("SELECT %s FROM %s WHERE %s LIKE %s ESCAPE '%c'",
		s.t.key, s.t.name, s.t.key, ph(1), likeEscape)
	s.listAll = fmt.Sprintf("SELECT %s FROM %s", s.t.key, s.t.name)
}

// CreateTableDDL returns a statement that creates a table meeting the
// schema's requirements if it does not exist. It is for a caller that does
// not manage the table some other way, and may be applied with the enclosing
// schema's migrations or by CreateTable.
func (s *Store) CreateTableDDL() string {
	var b strings.Builder
	fmt.Fprintf(&b, "CREATE TABLE IF NOT EXISTS %s (\n", s.t.name)
	fmt.Fprintf(&b, "\t%s %s NOT NULL,\n", s.t.key, s.dialect.KeyType(s.keyLen))
	fmt.Fprintf(&b, "\t%s %s NOT NULL,\n", s.t.value, s.dialect.ValueType())
	fmt.Fprintf(&b, "\t%s %s NOT NULL,\n", s.t.version, s.dialect.VersionType())
	if s.t.updated != "" {
		fmt.Fprintf(&b, "\t%s %s,\n", s.t.updated, s.dialect.TimestampType())
	}
	fmt.Fprintf(&b, "\tPRIMARY KEY (%s)\n)", s.t.key)
	return b.String()
}

// CreateTable applies CreateTableDDL.
func (s *Store) CreateTable(ctx context.Context) error {
	if _, err := s.conn.ExecContext(ctx, s.CreateTableDDL()); err != nil {
		return fmt.Errorf("sqlstore: create %s: %w", s.t.name, err)
	}
	return nil
}

// errPrecondition identifies a conditional write refused because its
// precondition was not met, as opposed to one the database failed with a
// conflict, both of which satisfy errors.Is(err, objstore.ErrConflict).
var errPrecondition = errors.New("precondition not met")

type preconditionError struct{ error }

func (e preconditionError) Unwrap() error      { return e.error }
func (preconditionError) Is(target error) bool { return target == errPrecondition }

// CheckPrefix is the key prefix under which Check writes its probe objects.
const CheckPrefix = "sqlstore-check/"

// Check verifies, by writing, reading, listing and deleting probe objects
// under CheckPrefix, that the table meets the requirements that Schema
// documents and that can be observed: that it exists with the named columns,
// that keys differing only in case or trailing space are distinct, that a key of KeyLength
// bytes is stored without truncation, that values of arbitrary bytes are
// returned unchanged and that a duplicate key is refused. It is intended for
// a table created by something other than CreateTableDDL, and is best run
// once at startup rather than per request.
//
// The probe objects are deleted before it returns, unless the database
// fails while it runs.
func (s *Store) Check(ctx context.Context) (err error) {
	var nonce [8]byte
	if _, err := rand.Read(nonce[:]); err != nil {
		return fmt.Errorf("sqlstore: check: %w", err)
	}
	prefix := CheckPrefix + hex.EncodeToString(nonce[:]) + "/"
	if len(prefix)+1 > s.keyLen {
		return fmt.Errorf("sqlstore: check: key length %d is too short to check", s.keyLen)
	}
	// Bytes that a text column, a charset conversion or a NUL terminated
	// string would alter.
	value := make([]byte, 0, 258)
	for i := range 256 {
		value = append(value, byte(i))
	}
	value = append(value, 0xff, 0x00)
	long := prefix + strings.Repeat("k", s.keyLen-len(prefix))
	probes := []struct {
		key   string
		value []byte
	}{
		{prefix + "a", []byte("lower")},
		{prefix + "A", []byte("upper")},
		{prefix + "a ", []byte("padded")},
		{prefix + "bytes", value},
		{long, []byte("long")},
	}
	defer func() {
		err = errors.Join(err, s.removeProbes(ctx, prefix))
	}()
	for _, p := range probes {
		if _, err := s.Put(ctx, p.key, p.value, objstore.PutOptions{IfAbsent: true}); err != nil {
			if errors.Is(err, errPrecondition) {
				return fmt.Errorf("sqlstore: check: %s: %q collides with an existing key: "+
					"keys must compare by byte at full length", s.t.name, p.key)
			}
			return fmt.Errorf("sqlstore: check: %s: %w", s.t.name, err)
		}
	}
	for _, p := range probes {
		got, _, err := s.Get(ctx, p.key)
		if errors.Is(err, objstore.ErrNotExist) {
			return fmt.Errorf("sqlstore: check: %s: %q was not found after being written: "+
				"the key column must hold %d bytes without truncation", s.t.name, p.key, s.keyLen)
		}
		if err != nil {
			return fmt.Errorf("sqlstore: check: %s: %w", s.t.name, err)
		}
		if !bytes.Equal(got, p.value) {
			return fmt.Errorf("sqlstore: check: %s: the value stored for %q was returned altered: "+
				"keys must compare by byte and values must hold arbitrary bytes", s.t.name, p.key)
		}
	}
	return s.checkDuplicateAndList(ctx, prefix, probes[0].key, len(probes))
}

// checkDuplicateAndList is the final part of Check: that writing an existing
// key is refused, and that all of the n probe objects are listed.
func (s *Store) checkDuplicateAndList(ctx context.Context, prefix, dup string, n int) error {
	_, err := s.Put(ctx, dup, nil, objstore.PutOptions{IfAbsent: true})
	switch {
	case errors.Is(err, errPrecondition):
	case errors.Is(err, objstore.ErrConflict):
		// The database failed with a conflict, which says nothing about
		// the table.
		return fmt.Errorf("sqlstore: check: %s: %w", s.t.name, err)
	default:
		return fmt.Errorf("sqlstore: check: %s: a duplicate key was not refused (%v): "+
			"the key column must be the primary key or unique", s.t.name, err)
	}
	listed := 0
	for _, err := range s.List(ctx, prefix) {
		if err != nil {
			return fmt.Errorf("sqlstore: check: %s: %w", s.t.name, err)
		}
		listed++
	}
	if listed != n {
		return fmt.Errorf("sqlstore: check: %s: listing found %d of the %d probe objects", s.t.name, listed, n)
	}
	return nil
}

// removeProbes deletes the objects under prefix. They are found by listing
// rather than by the keys written, since a table that alters keys stores
// them under keys other than those.
func (s *Store) removeProbes(ctx context.Context, prefix string) error {
	var keys []string
	for key, err := range s.List(ctx, prefix) {
		if err != nil {
			return err
		}
		keys = append(keys, key)
	}
	var errs []error
	for _, key := range keys {
		if err := s.Delete(ctx, key, ""); err != nil && !errors.Is(err, objstore.ErrNotExist) {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

// Scope implements objstore.Store. The conditional statements are evaluated
// by the database, so the guarantees hold for every client of the table.
func (s *Store) Scope() objstore.Scope {
	return objstore.ScopeGlobal
}

// checkKey reports whether key may be used, ie. whether it is a valid
// objstore key that fits the key column.
func (s *Store) checkKey(ctx context.Context, key string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := objstore.ValidateKey(key); err != nil {
		return err
	}
	if len(key) > s.keyLen {
		return fmt.Errorf("%w: %d bytes exceeds the %d the key column holds",
			objstore.ErrInvalidKey, len(key), s.keyLen)
	}
	return nil
}

// newVersion returns the version for a write.
func newVersion() (objstore.Version, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", fmt.Errorf("sqlstore: version: %w", err)
	}
	return objstore.Version(hex.EncodeToString(b[:])), nil
}

// Get implements objstore.Store.
func (s *Store) Get(ctx context.Context, key string) ([]byte, objstore.Version, error) {
	if err := s.checkKey(ctx, key); err != nil {
		return nil, "", err
	}
	var data []byte
	var version []byte
	err := s.conn.QueryRowContext(ctx, s.get, key).Scan(&data, &version)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return nil, "", objstore.NotExistError(key)
	case err != nil:
		return nil, "", s.err("Get", key, err)
	}
	if data == nil {
		// A zero length object is not a missing one, and Get must not
		// return a nil that a caller could mistake for one.
		data = []byte{}
	}
	return data, objstore.Version(version), nil
}

// Put implements objstore.Store.
func (s *Store) Put(ctx context.Context, key string, data []byte, opts objstore.PutOptions) (objstore.Version, error) {
	if err := s.checkKey(ctx, key); err != nil {
		return "", err
	}
	if opts.IfAbsent && opts.IfMatch != "" {
		return "", fmt.Errorf("%w: IfMatch and IfAbsent are mutually exclusive", objstore.ErrInvalidOptions)
	}
	version, err := newVersion()
	if err != nil {
		return "", err
	}
	// The copy is what Store requires: the caller may reuse or clear data as
	// soon as Put returns, whereas the driver holds the argument until the
	// statement has been sent. Cloning nil also yields the empty, non-nil
	// slice that writes a zero length object rather than a NULL the column
	// does not accept.
	data = append([]byte{}, data...)
	var stmt string
	var args []any
	switch {
	case opts.IfAbsent:
		stmt, args = s.insertIfAbsent, []any{key, data, string(version)}
	case opts.IfMatch != "":
		stmt, args = s.updateIfMatch, []any{data, string(version), key, string(opts.IfMatch)}
	default:
		stmt, args = s.upsert, []any{key, data, string(version)}
	}
	res, err := s.conn.ExecContext(ctx, stmt, args...)
	if err != nil {
		return "", s.err("Put", key, err)
	}
	rows, err := res.RowsAffected()
	if err != nil {
		return "", s.err("Put", key, err)
	}
	if rows == 0 {
		// The precondition was not met: the row existed for IfAbsent, or did
		// not exist or held another version for IfMatch. Both are ErrConflict,
		// as objstore.PutOptions.Check reports them.
		return "", preconditionError{objstore.ConflictError(key, "precondition not met")}
	}
	return version, nil
}

// Delete implements objstore.Store.
func (s *Store) Delete(ctx context.Context, key string, ifMatch objstore.Version) error {
	if err := s.checkKey(ctx, key); err != nil {
		return err
	}
	stmt, args := s.del, []any{key}
	if ifMatch != "" {
		stmt, args = s.delIfMatch, []any{key, string(ifMatch)}
	}
	res, err := s.conn.ExecContext(ctx, stmt, args...)
	if err != nil {
		return s.err("Delete", key, err)
	}
	rows, err := res.RowsAffected()
	if err != nil {
		return s.err("Delete", key, err)
	}
	if rows > 0 {
		return nil
	}
	if ifMatch == "" {
		return objstore.NotExistError(key)
	}
	// Either the object is gone or it holds another version, which call for
	// different errors, so ask. A concurrent writer between the two
	// statements is reported as whichever it leaves true, both being
	// outcomes the caller must already handle.
	return s.conflictOrNotExist(ctx, key)
}

// conflictOrNotExist reports why a conditional delete of key affected no
// rows.
func (s *Store) conflictOrNotExist(ctx context.Context, key string) error {
	var one int
	err := s.conn.QueryRowContext(ctx, s.exists, key).Scan(&one)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return objstore.NotExistError(key)
	case err != nil:
		return s.err("Delete", key, err)
	}
	return objstore.ConflictError(key, "version mismatch")
}

// Take implements objstore.Store. It is a read followed by a delete made
// conditional on the version read, retried if the object is replaced in
// between, so the object returned is the exact object removed and no two
// callers are given the same one.
//
// Each retry re-reads the object and so costs two round trips to the
// database; a backoff is taken between them so that clients contending for
// one key do not spend the attempt limit as fast as the network allows. See
// WithTakeBackoff and WithTakeAttempts.
func (s *Store) Take(ctx context.Context, key string) ([]byte, error) {
	var backoff ratecontrol.Backoff
	for attempt := 1; ; attempt++ {
		data, version, err := s.Get(ctx, key)
		if err != nil {
			return nil, err
		}
		err = s.Delete(ctx, key, version)
		switch {
		case err == nil:
			return data, nil
		case errors.Is(err, objstore.ErrNotExist):
			// Another caller took it: it is theirs, and this one is told
			// that the object does not exist.
			return nil, err
		case !errors.Is(err, objstore.ErrConflict):
			return nil, err
		}
		if attempt >= s.attempts {
			return nil, s.abandoned(key, attempt)
		}
		// Created on the first conflict rather than per call, since an
		// uncontended Take never waits and most Takes are uncontended.
		if backoff == nil {
			backoff = newBackoff(s.backoff)
		}
		done, err := backoff.Wait(ctx, nil)
		if err != nil {
			return nil, err
		}
		if done {
			return nil, s.abandoned(key, attempt)
		}
	}
}

// newBackoff returns an instance of the configured backoff, or of
// objstore.DefaultBackoff if none is configured or the configured function
// returns nil.
func newBackoff(fn func() ratecontrol.Backoff) ratecontrol.Backoff {
	if fn != nil {
		if b := fn(); b != nil {
			return b
		}
	}
	return objstore.DefaultBackoff()
}

// abandoned reports that Take gave up on key, which happens only when it was
// replaced by another writer on every attempt.
func (s *Store) abandoned(key string, attempts int) error {
	return fmt.Errorf("sqlstore.Store.Take %q: abandoned after %d attempts: %w",
		key, attempts, objstore.ErrConflict)
}

// List implements objstore.Lister. The keys are returned in whatever order
// the database yields them.
func (s *Store) List(ctx context.Context, prefix string) iter.Seq2[string, error] {
	return func(yield func(string, error) bool) {
		if err := ctx.Err(); err != nil {
			yield("", err)
			return
		}
		stmt, args := s.listAll, []any(nil)
		if prefix != "" {
			stmt, args = s.list, []any{escapeLike(prefix) + "%"}
		}
		rows, err := s.conn.QueryContext(ctx, stmt, args...)
		if err != nil {
			yield("", s.err("List", prefix, err))
			return
		}
		defer rows.Close()
		for rows.Next() {
			var key []byte
			if err := rows.Scan(&key); err != nil {
				yield("", s.err("List", prefix, err))
				return
			}
			if !yield(string(key), nil) {
				return
			}
		}
		if err := rows.Err(); err != nil {
			yield("", s.err("List", prefix, err))
		}
	}
}

// escapeLike escapes the wildcards in a literal prefix, so that a key
// containing '%' or '_' matches itself rather than any key.
func escapeLike(prefix string) string {
	var b strings.Builder
	b.Grow(len(prefix))
	for i := range len(prefix) {
		if c := prefix[i]; c == '%' || c == '_' || c == likeEscape {
			b.WriteByte(likeEscape)
		}
		b.WriteByte(prefix[i])
	}
	return b.String()
}

// err annotates a database failure with the operation and key, preserving it
// for errors.Is and errors.As.
//
// A failure the dialect reports as a conflict also wraps objstore.ErrConflict.
func (s *Store) err(op, key string, err error) error {
	if s.dialect.IsConflict(err) {
		return fmt.Errorf("sqlstore.Store.%s %q (%s): %w: %w", op, key, s.dialect.Name(), objstore.ErrConflict, err)
	}
	return fmt.Errorf("sqlstore.Store.%s %q (%s): %w", op, key, s.dialect.Name(), err)
}
