// Copyright 2026 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

package sqlstore_test

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"cloudeng.io/algo/ratecontrol"
	"cloudeng.io/file/objstore"
	"cloudeng.io/file/objstore/objstoretest"
	"cloudeng.io/file/objstore/sqlstore"
)

var dbNames atomic.Int64

// newDB returns a *sql.DB over a fresh in-memory engine, and the name that
// identifies it so that a second *sql.DB can be opened over the same data.
func newDB(t *testing.T) (*sql.DB, string) {
	t.Helper()
	name := t.Name() + "-" + string(rune('a'+dbNames.Add(1)%26)) + "-" + t.TempDir()
	newEngine(name)
	db, err := sql.Open("fakedb", name)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return db, name
}

func dialects() map[string]sqlstore.Dialect {
	return map[string]sqlstore.Dialect{
		"MySQL":    sqlstore.MySQL(),
		"Postgres": sqlstore.Postgres(),
	}
}

// Both dialects must satisfy the conformance suite. The fake driver supplies
// the statement semantics, so what is under test is the store's use of them,
// not the engines'.
func TestConformance(t *testing.T) {
	for name, d := range dialects() {
		t.Run(name, func(t *testing.T) {
			objstoretest.Run(t, func(t *testing.T) objstore.Store {
				db, _ := newDB(t)
				s, err := sqlstore.New(db, d, sqlstore.DefaultSchema())
				if err != nil {
					t.Fatal(err)
				}
				if err := s.CreateTable(t.Context()); err != nil {
					t.Fatal(err)
				}
				return s
			})
		})
	}
}

// Two Stores over one table must exclude each other, which is what
// ScopeGlobal claims and what the conditional statements, rather than any
// lock held in the Store, provide.
func TestScope(t *testing.T) {
	for name, d := range dialects() {
		t.Run(name, func(t *testing.T) {
			objstoretest.RunScope(t, func(t *testing.T) (objstore.Store, objstore.Store) {
				db, dbName := newDB(t)
				second, err := sql.Open("fakedb", dbName)
				if err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() { second.Close() })
				s1, err := sqlstore.New(db, d, sqlstore.DefaultSchema())
				if err != nil {
					t.Fatal(err)
				}
				if err := s1.CreateTable(t.Context()); err != nil {
					t.Fatal(err)
				}
				s2, err := sqlstore.New(second, d, sqlstore.DefaultSchema())
				if err != nil {
					t.Fatal(err)
				}
				return s1, s2
			})
		})
	}
}

// tokenSchema is the configuration that fitting into an existing schema
// needs: a schema qualified table, renamed columns, no timestamp and a longer
// key.
var tokenSchema = sqlstore.Schema{
	Table:     "accounts.tokens",
	Key:       "token_id",
	Value:     "payload",
	Version:   "etag",
	KeyLength: 700,
}

// The DDL and the statements are what a reviewer with the engine's manual to
// hand must check, so they are asserted in full rather than by substring.
func TestDDL(t *testing.T) {
	for _, tc := range []struct {
		dialect sqlstore.Dialect
		schema  sqlstore.Schema
		want    string
	}{
		{sqlstore.MySQL(), sqlstore.DefaultSchema(), "CREATE TABLE IF NOT EXISTS `objstore` (\n" +
			"\t`obj_key` VARBINARY(512) NOT NULL,\n" +
			"\t`obj_value` LONGBLOB NOT NULL,\n" +
			"\t`obj_version` BINARY(32) NOT NULL,\n" +
			"\t`obj_updated` TIMESTAMP(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),\n" +
			"\tPRIMARY KEY (`obj_key`)\n)"},
		{sqlstore.Postgres(), sqlstore.DefaultSchema(), "CREATE TABLE IF NOT EXISTS \"objstore\" (\n" +
			"\t\"obj_key\" TEXT NOT NULL,\n" +
			"\t\"obj_value\" BYTEA NOT NULL,\n" +
			"\t\"obj_version\" CHAR(32) NOT NULL,\n" +
			"\t\"obj_updated\" TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,\n" +
			"\tPRIMARY KEY (\"obj_key\")\n)"},
		{sqlstore.MySQL(), tokenSchema, "CREATE TABLE IF NOT EXISTS `accounts`.`tokens` (\n" +
			"\t`token_id` VARBINARY(700) NOT NULL,\n" +
			"\t`payload` LONGBLOB NOT NULL,\n" +
			"\t`etag` BINARY(32) NOT NULL,\n" +
			"\tPRIMARY KEY (`token_id`)\n)"},
	} {
		db, _ := newDB(t)
		s, err := sqlstore.New(db, tc.dialect, tc.schema)
		if err != nil {
			t.Fatal(err)
		}
		if got := s.CreateTableDDL(); got != tc.want {
			t.Errorf("%s DDL:\ngot:\n%s\nwant:\n%s", tc.dialect.Name(), got, tc.want)
		}
	}
}

// An identifier cannot be a parameter and so is interpolated, which is safe
// only because anything that is not a plain identifier is refused.
func TestIdentifierValidation(t *testing.T) {
	db, _ := newDB(t)
	with := func(fn func(*sqlstore.Schema)) sqlstore.Schema {
		s := sqlstore.DefaultSchema()
		fn(&s)
		return s
	}
	for _, tc := range []struct {
		name   string
		schema sqlstore.Schema
	}{
		{"quote", with(func(s *sqlstore.Schema) { s.Table = "obj`store" })},
		{"doubleQuote", with(func(s *sqlstore.Schema) { s.Key = `k"1` })},
		{"space", with(func(s *sqlstore.Schema) { s.Table = "obj store" })},
		{"semicolon", with(func(s *sqlstore.Schema) { s.Table = "t; DROP TABLE users" })},
		{"comment", with(func(s *sqlstore.Schema) { s.Value = "v -- x" })},
		{"leadingDigit", with(func(s *sqlstore.Schema) { s.Key = "1k" })},
		{"empty", with(func(s *sqlstore.Schema) { s.Table = "" })},
		{"emptyColumn", with(func(s *sqlstore.Schema) { s.Key = "" })},
		{"emptyVersion", with(func(s *sqlstore.Schema) { s.Version = "" })},
		{"emptyQualifier", with(func(s *sqlstore.Schema) { s.Table = "accounts..tokens" })},
		{"parenthesis", with(func(s *sqlstore.Schema) { s.Version = "v)" })},
		{"dotInColumn", with(func(s *sqlstore.Schema) { s.Key = "a.b" })},
		{"badUpdated", with(func(s *sqlstore.Schema) { s.Updated = "u;" })},
		{"zeroSchema", sqlstore.Schema{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := sqlstore.New(db, sqlstore.MySQL(), tc.schema); err == nil {
				t.Error("accepted an identifier that is not a plain SQL identifier")
			}
		})
	}
	// What must be accepted, including the '$' MySQL allows, a qualified
	// table name and no updated column.
	for _, schema := range []sqlstore.Schema{
		with(func(s *sqlstore.Schema) { s.Table = "accounts.tokens" }),
		with(func(s *sqlstore.Schema) { s.Table = "obj$store" }),
		with(func(s *sqlstore.Schema) { s.Key = "_k2" }),
		with(func(s *sqlstore.Schema) { s.Updated = "" }),
	} {
		if _, err := sqlstore.New(db, sqlstore.MySQL(), schema); err != nil {
			t.Errorf("rejected a valid identifier: %v", err)
		}
	}
}

// A key containing a LIKE wildcard must be listed as the literal it is, not
// as a pattern: without escaping, listing "a%" would return every key.
func TestListEscapesWildcards(t *testing.T) {
	for name, d := range dialects() {
		t.Run(name, func(t *testing.T) {
			ctx := t.Context()
			db, _ := newDB(t)
			s, err := sqlstore.New(db, d, sqlstore.DefaultSchema())
			if err != nil {
				t.Fatal(err)
			}
			if err := s.CreateTable(ctx); err != nil {
				t.Fatal(err)
			}
			// '%', '_' and the escape character itself all appear in keys.
			for _, key := range []string{"a%/one", "a%/two", "ab/three", "a_/four", "a!/five"} {
				if _, err := s.Put(ctx, key, []byte("v"), objstore.PutOptions{}); err != nil {
					t.Fatal(err)
				}
			}
			for _, tc := range []struct {
				prefix string
				want   int
			}{
				{"a%/", 2},
				{"a_/", 1},
				{"a!/", 1},
				{"a", 5},
				{"", 5},
			} {
				got := 0
				for _, err := range s.List(ctx, tc.prefix) {
					if err != nil {
						t.Fatal(err)
					}
					got++
				}
				if got != tc.want {
					t.Errorf("List(%q) returned %d keys, want %d", tc.prefix, got, tc.want)
				}
			}
		})
	}
}

// A key too long for the key column must be refused by the store rather than
// by the database, so that it is refused identically whatever the dialect and
// whether or not the engine would have truncated it.
func TestKeyLength(t *testing.T) {
	ctx := t.Context()
	db, _ := newDB(t)
	s, err := sqlstore.New(db, sqlstore.MySQL(), withKeyLength(16))
	if err != nil {
		t.Fatal(err)
	}
	if err := s.CreateTable(ctx); err != nil {
		t.Fatal(err)
	}
	long := strings.Repeat("k", 17)
	if _, err := s.Put(ctx, long, []byte("v"), objstore.PutOptions{}); !errors.Is(err, objstore.ErrInvalidKey) {
		t.Errorf("Put of a 17 byte key: got %v, want ErrInvalidKey", err)
	}
	if _, _, err := s.Get(ctx, long); !errors.Is(err, objstore.ErrInvalidKey) {
		t.Errorf("Get of a 17 byte key: got %v, want ErrInvalidKey", err)
	}
	if _, err := s.Put(ctx, strings.Repeat("k", 16), []byte("v"), objstore.PutOptions{}); err != nil {
		t.Errorf("Put of a 16 byte key: %v", err)
	}
}

// Take's retry must wait on the backoff rather than spending its attempts as
// fast as the database answers, and a backoff that limits its own retries
// must end it.
func TestTakeBackoff(t *testing.T) {
	ctx := t.Context()
	db, name := newDB(t)
	e, _ := engines.Load(name)
	// Every delete loses to a writer that replaced the object, so Take
	// retries until it runs out of attempts or the backoff is done.
	e.(*engine).beforeDelete = func(e *engine, key string) {
		row := e.rows[key]
		row.version += "x"
		e.rows[key] = row
	}
	var waits atomic.Int64
	counted := func() ratecontrol.Backoff {
		return countingBackoff{Backoff: ratecontrol.NoBackoff{}, waits: &waits}
	}
	s, err := sqlstore.New(db, sqlstore.MySQL(), sqlstore.DefaultSchema(),
		sqlstore.WithTakeAttempts(4), sqlstore.WithTakeBackoff(counted))
	if err != nil {
		t.Fatal(err)
	}
	if err := s.CreateTable(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Put(ctx, "k", []byte("v"), objstore.PutOptions{}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Take(ctx, "k"); !errors.Is(err, objstore.ErrConflict) {
		t.Errorf("Take: got %v, want an error wrapping ErrConflict", err)
	}
	// One wait between each of the four attempts.
	if got := waits.Load(); got != 3 {
		t.Errorf("waited %d times, want 3", got)
	}

	// A backoff that reports it is done ends Take before its attempts are
	// exhausted, with the same error.
	limited := func() ratecontrol.Backoff {
		return ratecontrol.NewExponentialBackoff(time.Nanosecond, 1)
	}
	s, err = sqlstore.New(db, sqlstore.MySQL(), sqlstore.DefaultSchema(),
		sqlstore.WithTakeAttempts(100), sqlstore.WithTakeBackoff(limited))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Take(ctx, "k"); !errors.Is(err, objstore.ErrConflict) {
		t.Errorf("Take with a limited backoff: got %v, want an error wrapping ErrConflict", err)
	}
}

// countingBackoff counts the delays taken, delegating to the embedded
// Backoff.
type countingBackoff struct {
	ratecontrol.Backoff
	waits *atomic.Int64
}

func (b countingBackoff) Wait(ctx context.Context, payload any) (bool, error) {
	done, err := b.Backoff.Wait(ctx, payload)
	if !done && err == nil {
		b.waits.Add(1)
	}
	return done, err
}

// A nil option, or one whose function returns nil, must select the default
// rather than panicking or disabling the backoff.
func TestNilTakeBackoffUsesTheDefault(t *testing.T) {
	ctx := t.Context()
	for _, tc := range []struct {
		name string
		opt  sqlstore.Option
	}{
		{"NoOption", nil},
		{"NilFunc", sqlstore.WithTakeBackoff(nil)},
		{"NilBackoff", sqlstore.WithTakeBackoff(func() ratecontrol.Backoff { return nil })},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db, name := newDB(t)
			e, _ := engines.Load(name)
			e.(*engine).beforeDelete = func(e *engine, key string) {
				row := e.rows[key]
				row.version += "x"
				e.rows[key] = row
			}
			opts := []sqlstore.Option{sqlstore.WithTakeAttempts(2)}
			if tc.opt != nil {
				opts = append(opts, tc.opt)
			}
			s, err := sqlstore.New(db, sqlstore.MySQL(), sqlstore.DefaultSchema(), opts...)
			if err != nil {
				t.Fatal(err)
			}
			if err := s.CreateTable(ctx); err != nil {
				t.Fatal(err)
			}
			if _, err := s.Put(ctx, "k", []byte("v"), objstore.PutOptions{}); err != nil {
				t.Fatal(err)
			}
			// The default is unlimited, so the attempt limit is what ends
			// this; the single delay it takes is a millisecond or so.
			if _, err := s.Take(ctx, "k"); !errors.Is(err, objstore.ErrConflict) {
				t.Errorf("Take: got %v, want an error wrapping ErrConflict", err)
			}
		})
	}
}

func withKeyLength(n int) sqlstore.Schema {
	s := sqlstore.DefaultSchema()
	s.KeyLength = n
	return s
}

func TestNewErrors(t *testing.T) {
	db, _ := newDB(t)
	if _, err := sqlstore.New(nil, sqlstore.MySQL(), sqlstore.DefaultSchema()); err == nil {
		t.Error("accepted a nil Conn")
	}
	if _, err := sqlstore.New(db, nil, sqlstore.DefaultSchema()); err == nil {
		t.Error("accepted a nil Dialect")
	}
}
