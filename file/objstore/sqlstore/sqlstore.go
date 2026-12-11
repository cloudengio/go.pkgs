// Copyright 2026 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

// Package sqlstore provides an objstore.Store backed by a single SQL table.
//
// The table is the store's own, and its name, columns and key length are
// configurable, so that it can be created within whatever schema encloses it
// rather than requiring a schema of its own. Nothing else in that schema is
// read or written: the store neither joins to other tables nor assumes
// anything of them.
//
// The store depends only on database/sql and so takes no driver dependency of
// its own: the caller opens the database, and in doing so chooses the driver,
// the connection pool and how the connection is authenticated. See Dialect
// for the engines supported.
//
// A read-modify-write is made atomic by a conditional UPDATE or INSERT whose
// effect the database reports as a row count, so the store's guarantees are
// the database's and its Scope is [objstore.ScopeGlobal]: every client of the
// table excludes every other, with no Locker and no lock table.
package sqlstore

import (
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

// DefaultTable is the table used when WithTable is not supplied.
const DefaultTable = "objstore"

// Default column names, see WithKeyColumn, WithValueColumn,
// WithVersionColumn and WithUpdatedColumn.
const (
	DefaultKeyColumn     = "obj_key"
	DefaultValueColumn   = "obj_value"
	DefaultVersionColumn = "obj_version"
	DefaultUpdatedColumn = "obj_updated"
)

// DefaultKeyLength is the maximum key length, in bytes, used when
// WithKeyLength is not supplied. It is the declared length of the key column
// for dialects that need one, and keys longer than it are rejected with an
// error wrapping [objstore.ErrInvalidKey] whatever the dialect, so that a key
// is either valid for every store or for none.
const DefaultKeyLength = 512

// DefaultTakeAttempts bounds the attempts Take makes when the object is
// concurrently replaced, see WithTakeBackoff for the wait between them.
const DefaultTakeAttempts = 64

// likeEscape is the escape character used with LIKE when listing. It is not
// '\', which MySQL also treats as an escape within string literals.
const likeEscape = '!'

// table holds the identifiers a Store uses, each already quoted for its
// dialect.
type table struct {
	name, key, value, version, updated string
}

// Option represents an option to New.
type Option func(*options)

type options struct {
	table, key, value, version, updated string
	keyLen                              int
	attempts                            int
	backoff                             func() ratecontrol.Backoff
}

// WithTable sets the name of the table, which may be qualified by a schema or
// database, as in "accounts.objstore". The default is DefaultTable.
func WithTable(name string) Option {
	return func(o *options) { o.table = name }
}

// WithKeyColumn sets the name of the key column, which is the table's primary
// key. The default is DefaultKeyColumn.
func WithKeyColumn(name string) Option {
	return func(o *options) { o.key = name }
}

// WithValueColumn sets the name of the column holding an object's contents.
// The default is DefaultValueColumn.
func WithValueColumn(name string) Option {
	return func(o *options) { o.value = name }
}

// WithVersionColumn sets the name of the column holding an object's version.
// The default is DefaultVersionColumn.
func WithVersionColumn(name string) Option {
	return func(o *options) { o.version = name }
}

// WithUpdatedColumn sets the name of the column that records when a row was
// last written, which CreateTableDDL declares with a default and the store
// never reads or writes. An empty name omits it from the DDL. The default is
// DefaultUpdatedColumn.
func WithUpdatedColumn(name string) Option {
	return func(o *options) { o.updated = name }
}

// WithKeyLength sets the maximum key length in bytes, see DefaultKeyLength.
// Increasing it beyond what the engine permits for a primary key is reported
// when the table is created, not here: InnoDB allows 3072 bytes.
func WithKeyLength(n int) Option {
	return func(o *options) { o.keyLen = n }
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
// is safe for concurrent use, as the *sql.DB it is given is.
//
// Versions are 16 random bytes in hexadecimal, generated for each write, and
// so are unique to the write that produced them rather than derived from an
// object's contents: an object written, changed and changed back has a
// version that differs from the original, which is what Take requires.
//
// objstore.PutOptions.Perm is ignored, there being no filesystem permission
// to apply it to.
type Store struct {
	db       *sql.DB
	dialect  Dialect
	t        table
	keyLen   int
	updated  string // unquoted, empty if omitted
	attempts int
	backoff  func() ratecontrol.Backoff

	get, insertIfAbsent, updateIfMatch, upsert string
	del, delIfMatch, exists, list, listAll     string
}

// New returns a Store over db using the SQL of d, which must not be nil.
// Nothing is read from db here and the table need not exist yet, see
// CreateTable.
//
// It returns an error if any configured identifier is not a plain SQL
// identifier, ie. a non-empty string of letters, digits, '_' and '$' not
// starting with a digit, with '.' permitted in a table name to separate it
// from its schema. Identifiers cannot be passed as parameters and so are
// interpolated into the statements; this is what makes doing so safe.
func New(db *sql.DB, d Dialect, opts ...Option) (*Store, error) {
	if db == nil {
		return nil, errors.New("sqlstore: nil *sql.DB")
	}
	if d == nil {
		return nil, errors.New("sqlstore: nil Dialect")
	}
	o := options{
		table:    DefaultTable,
		key:      DefaultKeyColumn,
		value:    DefaultValueColumn,
		version:  DefaultVersionColumn,
		updated:  DefaultUpdatedColumn,
		keyLen:   DefaultKeyLength,
		attempts: DefaultTakeAttempts,
	}
	for _, fn := range opts {
		fn(&o)
	}
	if o.keyLen <= 0 {
		o.keyLen = DefaultKeyLength
	}
	t, err := quoteTable(d, o)
	if err != nil {
		return nil, err
	}
	s := &Store{db: db, dialect: d, t: t, keyLen: o.keyLen, updated: o.updated,
		attempts: o.attempts, backoff: o.backoff}
	s.prepare()
	return s, nil
}

// quoteTable validates and quotes the configured identifiers.
func quoteTable(d Dialect, o options) (table, error) {
	t := table{}
	var err error
	if t.name, err = quoteQualified(d, o.table, "table"); err != nil {
		return t, err
	}
	for _, c := range []struct {
		what string
		name string
		into *string
	}{
		{"key column", o.key, &t.key},
		{"value column", o.value, &t.value},
		{"version column", o.version, &t.version},
	} {
		if *c.into, err = quoteIdent(d, c.name, c.what); err != nil {
			return t, err
		}
	}
	if o.updated != "" {
		if t.updated, err = quoteIdent(d, o.updated, "updated column"); err != nil {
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
	s.updateIfMatch = fmt.Sprintf("UPDATE %s SET %s = %s, %s = %s WHERE %s = %s AND %s = %s",
		s.t.name, s.t.value, ph(1), s.t.version, ph(2), s.t.key, ph(3), s.t.version, ph(4))
	s.del = fmt.Sprintf("DELETE FROM %s WHERE %s = %s", s.t.name, s.t.key, ph(1))
	s.delIfMatch = fmt.Sprintf("DELETE FROM %s WHERE %s = %s AND %s = %s",
		s.t.name, s.t.key, ph(1), s.t.version, ph(2))
	s.exists = fmt.Sprintf("SELECT 1 FROM %s WHERE %s = %s", s.t.name, s.t.key, ph(1))
	s.list = fmt.Sprintf("SELECT %s FROM %s WHERE %s LIKE %s ESCAPE '%c'",
		s.t.key, s.t.name, s.t.key, ph(1), likeEscape)
	s.listAll = fmt.Sprintf("SELECT %s FROM %s", s.t.key, s.t.name)
}

// CreateTableDDL returns the statement that creates the store's table if it
// does not exist. It is exported so that it can be applied by whatever
// manages the enclosing schema's migrations, rather than by the store.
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

// CreateTable creates the store's table if it does not exist. It is provided
// for tests and for a caller that owns the table outright; a caller whose
// schema is managed elsewhere should apply CreateTableDDL with the rest of
// its migrations instead.
func (s *Store) CreateTable(ctx context.Context) error {
	if _, err := s.db.ExecContext(ctx, s.CreateTableDDL()); err != nil {
		return fmt.Errorf("sqlstore: create %s: %w", s.t.name, err)
	}
	return nil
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
	err := s.db.QueryRowContext(ctx, s.get, key).Scan(&data, &version)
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
	res, err := s.db.ExecContext(ctx, stmt, args...)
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
		return "", objstore.ConflictError(key, "precondition not met")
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
	res, err := s.db.ExecContext(ctx, stmt, args...)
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
	err := s.db.QueryRowContext(ctx, s.exists, key).Scan(&one)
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
		rows, err := s.db.QueryContext(ctx, stmt, args...)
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
func (s *Store) err(op, key string, err error) error {
	return fmt.Errorf("sqlstore.Store.%s %q (%s): %w", op, key, s.dialect.Name(), err)
}
