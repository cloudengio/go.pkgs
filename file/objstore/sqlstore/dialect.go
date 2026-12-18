// Copyright 2026 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

package sqlstore

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// Dialect supplies the SQL that differs between database engines. The two
// implementations provided are MySQL, which also serves Aurora MySQL and
// MariaDB, and Postgres, which also serves Aurora PostgreSQL and Aurora DSQL.
//
// A Dialect is consulted only when a Store is created: every statement is
// built once and prepared thereafter, so an implementation need not be fast.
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

// MySQL returns the Dialect for MySQL 8 and later, which includes Aurora
// MySQL and MariaDB.
func MySQL() Dialect { return mysql{} }

// Postgres returns the Dialect for PostgreSQL 9.5 and later, which includes
// Aurora PostgreSQL and Aurora DSQL. DSQL's optimistic concurrency control
// reports a conflict at commit, as SQLSTATE 40001 with an OC000 or OC001
// message, which IsConflict recognizes.
func Postgres() Dialect { return postgres{} }

type mysql struct{}

func (mysql) Name() string { return "mysql" }

func (mysql) Placeholder(int) string { return "?" }

// QuoteIdent quotes with backticks, which are available whether or not
// ANSI_QUOTES is set in sql_mode, and doubles any backtick within.
func (mysql) QuoteIdent(ident string) string {
	return "`" + strings.ReplaceAll(ident, "`", "``") + "`"
}

// KeyType returns VARBINARY rather than VARCHAR so that keys compare by byte:
// the default utf8mb4_0900_ai_ci collation is case and accent insensitive, so
// a VARCHAR key column would treat "a" and "A" as one object.
func (mysql) KeyType(n int) string { return "VARBINARY(" + strconv.Itoa(n) + ")" }

func (mysql) ValueType() string { return "LONGBLOB" }

func (mysql) VersionType() string { return "BINARY(32)" }

func (mysql) TimestampType() string {
	return "TIMESTAMP(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6)"
}

func (mysql) CurrentTimestamp() string { return "CURRENT_TIMESTAMP(6)" }

// IsConflict recognizes a deadlock (1213) or lock wait timeout (1205). The
// driver's error type cannot be named without depending on the driver, so
// its message, "Error 1213 (40001): ...", is matched instead; a SQLState
// method reporting 40001 is also honoured, for drivers that provide one.
func (mysql) IsConflict(err error) bool {
	if err == nil {
		return false
	}
	if code, ok := sqlState(err); ok && code == "40001" {
		return true
	}
	msg := err.Error()
	return strings.Contains(msg, "Error 1213 ") || strings.Contains(msg, "Error 1205 ")
}

// InsertIfAbsent uses INSERT IGNORE, which reports a duplicate key as zero
// rows affected. It ignores other errors that are also demotable to warnings,
// but every column here is NOT NULL and typed to hold what is written, so a
// row that is silently not inserted can only be one whose key exists.
func (d mysql) InsertIfAbsent(t table, ph func(int) string) string {
	return "INSERT IGNORE" + insert(t, ph, d.CurrentTimestamp())
}

func (d mysql) Upsert(t table, ph func(int) string) string {
	set := fmt.Sprintf("%s = VALUES(%s), %s = VALUES(%s)", t.value, t.value, t.version, t.version)
	if t.updated != "" {
		set += fmt.Sprintf(", %s = VALUES(%s)", t.updated, t.updated)
	}
	return "INSERT" + insert(t, ph, d.CurrentTimestamp()) + " ON DUPLICATE KEY UPDATE " + set
}

// insert returns the part of an INSERT that follows the verb: the table, the
// columns and their values, with the updated column if the schema has one.
func insert(t table, ph func(int) string, now string) string {
	if t.updated == "" {
		return fmt.Sprintf(" INTO %s (%s, %s, %s) VALUES (%s, %s, %s)",
			t.name, t.key, t.value, t.version, ph(1), ph(2), ph(3))
	}
	return fmt.Sprintf(" INTO %s (%s, %s, %s, %s) VALUES (%s, %s, %s, %s)",
		t.name, t.key, t.value, t.version, t.updated, ph(1), ph(2), ph(3), now)
}

type postgres struct{}

func (postgres) Name() string { return "postgres" }

func (postgres) Placeholder(n int) string { return "$" + strconv.Itoa(n) }

func (postgres) QuoteIdent(ident string) string {
	return `"` + strings.ReplaceAll(ident, `"`, `""`) + `"`
}

// KeyType returns TEXT, since LIKE is not defined for BYTEA. Equality on TEXT
// is by byte whatever the collation, which is what keys require; ordering
// follows the collation, but nothing depends on it. n is unused: Postgres
// has no index key length limit that a declared length would serve.
func (postgres) KeyType(int) string { return "TEXT" }

func (postgres) ValueType() string { return "BYTEA" }

func (postgres) VersionType() string { return "CHAR(32)" }

func (postgres) TimestampType() string {
	return "TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP"
}

func (postgres) CurrentTimestamp() string { return "CURRENT_TIMESTAMP" }

// IsConflict recognizes serialization_failure (40001), which is also how
// DSQL reports an optimistic concurrency conflict, and deadlock_detected
// (40P01), using the SQLState method that both pgx's *pgconn.PgError and
// lib/pq's *pq.Error provide.
func (postgres) IsConflict(err error) bool {
	code, ok := sqlState(err)
	return ok && (code == "40001" || code == "40P01")
}

// sqlState returns the SQLSTATE of err, if anything in its chain reports one.
func sqlState(err error) (string, bool) {
	var se interface{ SQLState() string }
	if errors.As(err, &se) {
		return se.SQLState(), true
	}
	return "", false
}

func (d postgres) InsertIfAbsent(t table, ph func(int) string) string {
	return "INSERT" + insert(t, ph, d.CurrentTimestamp()) +
		fmt.Sprintf(" ON CONFLICT (%s) DO NOTHING", t.key)
}

func (d postgres) Upsert(t table, ph func(int) string) string {
	set := fmt.Sprintf("%s = EXCLUDED.%s, %s = EXCLUDED.%s", t.value, t.value, t.version, t.version)
	if t.updated != "" {
		set += fmt.Sprintf(", %s = EXCLUDED.%s", t.updated, t.updated)
	}
	return "INSERT" + insert(t, ph, d.CurrentTimestamp()) +
		fmt.Sprintf(" ON CONFLICT (%s) DO UPDATE SET %s", t.key, set)
}
