// Copyright 2026 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

package sqlstore_test

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"testing"

	"cloudeng.io/file/objstore"
	"cloudeng.io/file/objstore/sqlstore"
)

// gormConnPool has the method set of gorm.io/gorm.ConnPool, which is what
// gormDB.Statement.ConnPool is, so that a gorm connection or transaction is
// known to be usable as a Conn without this module depending on gorm.
type gormConnPool interface {
	PrepareContext(ctx context.Context, query string) (*sql.Stmt, error)
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

var (
	_ sqlstore.Conn = (*sql.DB)(nil)
	_ sqlstore.Conn = (*sql.Tx)(nil)
	_ sqlstore.Conn = (*sql.Conn)(nil)
	_ sqlstore.Conn = gormConnPool(nil)
)

func newStore(t *testing.T, d sqlstore.Dialect, schema sqlstore.Schema) (*sqlstore.Store, *engine) {
	t.Helper()
	db, name := newDB(t)
	s, err := sqlstore.New(db, d, schema)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.CreateTable(t.Context()); err != nil {
		t.Fatal(err)
	}
	e, _ := engines.Load(name)
	return s, e.(*engine)
}

// The writes must set the updated column, since the store, not a column
// default or trigger, is what keeps it current, and must not name it when
// the schema has none. The statements are asserted in full, as the DDL is.
func TestWriteStatements(t *testing.T) {
	noUpdated := sqlstore.DefaultSchema()
	noUpdated.Updated = ""
	for _, tc := range []struct {
		name    string
		dialect sqlstore.Dialect
		schema  sqlstore.Schema
		want    []string
	}{
		{"Postgres", sqlstore.Postgres(), sqlstore.DefaultSchema(), []string{
			`INSERT INTO "objstore" ("obj_key", "obj_value", "obj_version", "obj_updated") VALUES ($1, $2, $3, CURRENT_TIMESTAMP) ON CONFLICT ("obj_key") DO NOTHING`,
			`INSERT INTO "objstore" ("obj_key", "obj_value", "obj_version", "obj_updated") VALUES ($1, $2, $3, CURRENT_TIMESTAMP) ON CONFLICT ("obj_key") DO UPDATE SET "obj_value" = EXCLUDED."obj_value", "obj_version" = EXCLUDED."obj_version", "obj_updated" = EXCLUDED."obj_updated"`,
			`UPDATE "objstore" SET "obj_value" = $1, "obj_version" = $2, "obj_updated" = CURRENT_TIMESTAMP WHERE "obj_key" = $3 AND "obj_version" = $4`,
		}},
		{"MySQL", sqlstore.MySQL(), sqlstore.DefaultSchema(), []string{
			"INSERT IGNORE INTO `objstore` (`obj_key`, `obj_value`, `obj_version`, `obj_updated`) VALUES (?, ?, ?, CURRENT_TIMESTAMP(6))",
			"INSERT INTO `objstore` (`obj_key`, `obj_value`, `obj_version`, `obj_updated`) VALUES (?, ?, ?, CURRENT_TIMESTAMP(6)) ON DUPLICATE KEY UPDATE `obj_value` = VALUES(`obj_value`), `obj_version` = VALUES(`obj_version`), `obj_updated` = VALUES(`obj_updated`)",
			"UPDATE `objstore` SET `obj_value` = ?, `obj_version` = ?, `obj_updated` = CURRENT_TIMESTAMP(6) WHERE `obj_key` = ? AND `obj_version` = ?",
		}},
		{"PostgresNoUpdated", sqlstore.Postgres(), noUpdated, []string{
			`INSERT INTO "objstore" ("obj_key", "obj_value", "obj_version") VALUES ($1, $2, $3) ON CONFLICT ("obj_key") DO NOTHING`,
			`INSERT INTO "objstore" ("obj_key", "obj_value", "obj_version") VALUES ($1, $2, $3) ON CONFLICT ("obj_key") DO UPDATE SET "obj_value" = EXCLUDED."obj_value", "obj_version" = EXCLUDED."obj_version"`,
			`UPDATE "objstore" SET "obj_value" = $1, "obj_version" = $2 WHERE "obj_key" = $3 AND "obj_version" = $4`,
		}},
		{"MySQLNoUpdated", sqlstore.MySQL(), noUpdated, []string{
			"INSERT IGNORE INTO `objstore` (`obj_key`, `obj_value`, `obj_version`) VALUES (?, ?, ?)",
			"INSERT INTO `objstore` (`obj_key`, `obj_value`, `obj_version`) VALUES (?, ?, ?) ON DUPLICATE KEY UPDATE `obj_value` = VALUES(`obj_value`), `obj_version` = VALUES(`obj_version`)",
			"UPDATE `objstore` SET `obj_value` = ?, `obj_version` = ? WHERE `obj_key` = ? AND `obj_version` = ?",
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := t.Context()
			s, e := newStore(t, tc.dialect, tc.schema)
			e.execs = nil
			v, err := s.Put(ctx, "k", []byte("1"), objstore.PutOptions{IfAbsent: true})
			if err != nil {
				t.Fatal(err)
			}
			if _, err := s.Put(ctx, "k", []byte("2"), objstore.PutOptions{}); err != nil {
				t.Fatal(err)
			}
			if _, err := s.Put(ctx, "k", []byte("3"), objstore.PutOptions{IfMatch: v}); !errors.Is(err, objstore.ErrConflict) {
				t.Fatalf("IfMatch with a stale version: got %v, want ErrConflict", err)
			}
			if len(e.execs) != len(tc.want) {
				t.Fatalf("executed %d statements, want %d: %q", len(e.execs), len(tc.want), e.execs)
			}
			for i := range tc.want {
				if e.execs[i] != tc.want[i] {
					t.Errorf("statement %d:\ngot:  %s\nwant: %s", i, e.execs[i], tc.want[i])
				}
			}
		})
	}
}

// sqlStateError stands in for pgx's *pgconn.PgError and lib/pq's *pq.Error,
// which report their SQLSTATE through this method.
type sqlStateError string

func (e sqlStateError) Error() string    { return "sqlstate " + string(e) }
func (e sqlStateError) SQLState() string { return string(e) }

func TestIsConflict(t *testing.T) {
	pg, my := sqlstore.Postgres(), sqlstore.MySQL()
	for _, tc := range []struct {
		dialect sqlstore.Dialect
		err     error
		want    bool
	}{
		{pg, sqlStateError("40001"), true},
		{pg, sqlStateError("40P01"), true},
		{pg, fmt.Errorf("commit: %w", sqlStateError("40001")), true},
		{pg, sqlStateError("23505"), false},
		{pg, errors.New("ERROR: change conflicts with another transaction (OC000)"), false},
		{pg, nil, false},
		{my, errors.New("Error 1213 (40001): Deadlock found when trying to get lock"), true},
		{my, errors.New("Error 1205 (HY000): Lock wait timeout exceeded"), true},
		{my, errors.New("Error 1062 (23000): Duplicate entry"), false},
		{my, sqlStateError("40001"), true},
		{my, sqlStateError("HY000"), false},
		{my, fmt.Errorf("%w: Error 1205 (HY000): Lock wait timeout", sqlStateError("HY000")), true},
		{my, nil, false},
	} {
		if got := tc.dialect.IsConflict(tc.err); got != tc.want {
			t.Errorf("%s.IsConflict(%v) = %v, want %v", tc.dialect.Name(), tc.err, got, tc.want)
		}
	}
}

// A conflict the database reports must reach the caller as ErrConflict,
// keeping the driver's error, and Take must retry it.
func TestDatabaseConflictIsErrConflict(t *testing.T) {
	ctx := t.Context()
	s, e := newStore(t, sqlstore.Postgres(), sqlstore.DefaultSchema())
	if _, err := s.Put(ctx, "k", []byte("v"), objstore.PutOptions{}); err != nil {
		t.Fatal(err)
	}
	failures := 2
	e.execErr = func(query string) error {
		if strings.HasPrefix(query, "DELETE") && failures > 0 {
			failures--
			return sqlStateError("40001")
		}
		return nil
	}
	if _, err := s.Put(ctx, "other", []byte("v"), objstore.PutOptions{}); err != nil {
		t.Fatal(err)
	}
	err := s.Delete(ctx, "k", "")
	if !errors.Is(err, objstore.ErrConflict) {
		t.Errorf("Delete: got %v, want ErrConflict", err)
	}
	var se sqlStateError
	if !errors.As(err, &se) {
		t.Errorf("Delete: %v does not wrap the driver's error", err)
	}
	data, err := s.Take(ctx, "k")
	if err != nil || string(data) != "v" {
		t.Errorf("Take: got %q, %v, want it to retry past the conflict", data, err)
	}
	// Anything else is not a conflict.
	e.execErr = func(string) error { return sqlStateError("23505") }
	if _, err := s.Put(ctx, "k", nil, objstore.PutOptions{}); err == nil || errors.Is(err, objstore.ErrConflict) {
		t.Errorf("Put: got %v, want a non-conflict error", err)
	}
}

// recordingConn records the statements issued on it, delegating to the
// embedded Conn.
type recordingConn struct {
	sqlstore.Conn
	n int
}

func (c *recordingConn) ExecContext(ctx context.Context, q string, args ...any) (sql.Result, error) {
	c.n++
	return c.Conn.ExecContext(ctx, q, args...)
}

func (c *recordingConn) QueryContext(ctx context.Context, q string, args ...any) (*sql.Rows, error) {
	c.n++
	return c.Conn.QueryContext(ctx, q, args...)
}

func (c *recordingConn) QueryRowContext(ctx context.Context, q string, args ...any) *sql.Row {
	c.n++
	return c.Conn.QueryRowContext(ctx, q, args...)
}

// With must issue every statement on the Conn it is given, as a store used
// within a transaction must, and leave the original store's Conn alone.
func TestWith(t *testing.T) {
	ctx := t.Context()
	db, _ := newDB(t)
	base := &recordingConn{Conn: db}
	s, err := sqlstore.New(base, sqlstore.Postgres(), sqlstore.DefaultSchema())
	if err != nil {
		t.Fatal(err)
	}
	if err := s.CreateTable(ctx); err != nil {
		t.Fatal(err)
	}
	other := &recordingConn{Conn: db}
	w := s.With(other)
	before := base.n
	if _, err := w.Put(ctx, "k", []byte("v"), objstore.PutOptions{}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := w.Get(ctx, "k"); err != nil {
		t.Fatal(err)
	}
	for _, err := range w.List(ctx, "") {
		if err != nil {
			t.Fatal(err)
		}
	}
	if _, err := w.Take(ctx, "k"); err != nil {
		t.Fatal(err)
	}
	if base.n != before {
		t.Errorf("the original Conn was used %d times by the store from With", base.n-before)
	}
	if other.n != 5 {
		t.Errorf("the Conn given to With was used %d times, want 5", other.n)
	}
	if _, _, err := s.Get(ctx, "k"); !errors.Is(err, objstore.ErrNotExist) {
		t.Errorf("Get on the original store: got %v, want ErrNotExist", err)
	}
	if base.n != before+1 {
		t.Errorf("the original store did not use its own Conn")
	}
}

func TestCheck(t *testing.T) {
	ctx := t.Context()
	for name, d := range dialects() {
		t.Run(name, func(t *testing.T) {
			s, e := newStore(t, d, sqlstore.DefaultSchema())
			if _, err := s.Put(ctx, "unrelated", []byte("v"), objstore.PutOptions{}); err != nil {
				t.Fatal(err)
			}
			if err := s.Check(ctx); err != nil {
				t.Fatalf("Check of a conforming table: %v", err)
			}
			// The probes are removed, and nothing else is touched.
			if len(e.rows) != 1 {
				t.Errorf("Check left %d rows, want 1: %v", len(e.rows), e.rows)
			}
		})
	}
}

// Check must refuse each kind of table that would misbehave, and still
// remove its probes.
func TestCheckRefusesNonconformingTables(t *testing.T) {
	ctx := t.Context()
	for _, tc := range []struct {
		name  string
		setup func(*engine)
		want  string
	}{
		{"caseInsensitive", func(e *engine) { e.foldCase = true }, "collides with an existing key"},
		{"truncatesKeys", func(e *engine) { e.truncateKeys = 64 }, "without truncation"},
		{"missingTable", func(e *engine) {
			e.execErr = func(q string) error {
				if strings.HasPrefix(q, "INSERT") {
					return errors.New(`relation "objstore" does not exist`)
				}
				return nil
			}
		}, `relation "objstore" does not exist`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, e := newStore(t, sqlstore.Postgres(), sqlstore.DefaultSchema())
			tc.setup(e)
			err := s.Check(ctx)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("Check: got %v, want an error containing %q", err, tc.want)
			}
			if len(e.rows) != 0 {
				t.Errorf("Check left %d rows: %v", len(e.rows), e.rows)
			}
		})
	}
	// A key length too short for the probes is reported rather than
	// misdiagnosed.
	s, _ := newStore(t, sqlstore.Postgres(), withKeyLength(20))
	if err := s.Check(ctx); err == nil || !strings.Contains(err.Error(), "too short") {
		t.Errorf("Check with a 20 byte key length: got %v", err)
	}
}

// A conflict the database reports while Check runs is a failure to check, not
// evidence about the table: it must not be read as a key collision or as the
// refusal of a duplicate key, whichever probe it hits.
func TestCheckTransientConflict(t *testing.T) {
	ctx := t.Context()
	// The five probes are written by the first five inserts and the
	// duplicate is the sixth.
	for _, n := range []int{1, 3, 6} {
		t.Run(fmt.Sprintf("insert%d", n), func(t *testing.T) {
			s, e := newStore(t, sqlstore.Postgres(), sqlstore.DefaultSchema())
			inserts := 0
			e.execErr = func(q string) error {
				if strings.HasPrefix(q, "INSERT") {
					if inserts++; inserts == n {
						return sqlStateError("40001")
					}
				}
				return nil
			}
			err := s.Check(ctx)
			if err == nil {
				t.Fatal("Check succeeded despite a conflict")
			}
			var se sqlStateError
			if !errors.As(err, &se) {
				t.Errorf("Check: %v does not wrap the driver's error", err)
			}
			for _, msg := range []string{"collides", "duplicate key was not refused"} {
				if strings.Contains(err.Error(), msg) {
					t.Errorf("Check: %v misreads a conflict as %q", err, msg)
				}
			}
			if len(e.rows) != 0 {
				t.Errorf("Check left %d rows: %v", len(e.rows), e.rows)
			}
		})
	}
}
