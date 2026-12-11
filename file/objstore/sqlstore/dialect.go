// Copyright 2026 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

package sqlstore

import (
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

// MySQL returns the Dialect for MySQL 8 and later, which includes Aurora
// MySQL and MariaDB.
func MySQL() Dialect { return mysql{} }

// Postgres returns the Dialect for PostgreSQL 9.5 and later, which includes
// Aurora PostgreSQL and Aurora DSQL.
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
	return "TIMESTAMP(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6) ON UPDATE CURRENT_TIMESTAMP(6)"
}

// InsertIfAbsent uses INSERT IGNORE, which reports a duplicate key as zero
// rows affected. It ignores other errors that are also demotable to warnings,
// but every column here is NOT NULL and typed to hold what is written, so a
// row that is silently not inserted can only be one whose key exists.
func (mysql) InsertIfAbsent(t table, ph func(int) string) string {
	return fmt.Sprintf("INSERT IGNORE INTO %s (%s, %s, %s) VALUES (%s, %s, %s)",
		t.name, t.key, t.value, t.version, ph(1), ph(2), ph(3))
}

func (mysql) Upsert(t table, ph func(int) string) string {
	return fmt.Sprintf("INSERT INTO %s (%s, %s, %s) VALUES (%s, %s, %s) "+
		"ON DUPLICATE KEY UPDATE %s = VALUES(%s), %s = VALUES(%s)",
		t.name, t.key, t.value, t.version, ph(1), ph(2), ph(3),
		t.value, t.value, t.version, t.version)
}

type postgres struct{}

func (postgres) Name() string { return "postgres" }

func (postgres) Placeholder(n int) string { return "$" + strconv.Itoa(n) }

func (postgres) QuoteIdent(ident string) string {
	return `"` + strings.ReplaceAll(ident, `"`, `""`) + `"`
}

// KeyType returns TEXT, which compares by byte in any encoding Postgres
// supports, since LIKE is not defined for BYTEA. n is unused: Postgres has no
// index key length limit that a declared length would serve.
func (postgres) KeyType(int) string { return "TEXT" }

func (postgres) ValueType() string { return "BYTEA" }

func (postgres) VersionType() string { return "CHAR(32)" }

func (postgres) TimestampType() string {
	return "TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP"
}

func (postgres) InsertIfAbsent(t table, ph func(int) string) string {
	return fmt.Sprintf("INSERT INTO %s (%s, %s, %s) VALUES (%s, %s, %s) "+
		"ON CONFLICT (%s) DO NOTHING",
		t.name, t.key, t.value, t.version, ph(1), ph(2), ph(3), t.key)
}

func (postgres) Upsert(t table, ph func(int) string) string {
	return fmt.Sprintf("INSERT INTO %s (%s, %s, %s) VALUES (%s, %s, %s) "+
		"ON CONFLICT (%s) DO UPDATE SET %s = EXCLUDED.%s, %s = EXCLUDED.%s",
		t.name, t.key, t.value, t.version, ph(1), ph(2), ph(3),
		t.key, t.value, t.value, t.version, t.version)
}
