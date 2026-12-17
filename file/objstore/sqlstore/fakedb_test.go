// Copyright 2026 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

package sqlstore_test

// fakedb is an in-memory database/sql driver that interprets the statements
// sqlstore issues, so that the store's logic can be exercised without a
// database: argument order, the mapping of row counts onto ErrConflict and
// ErrNotExist, LIKE escaping and the retry in Take are all its own and are
// what these tests cover.
//
// It is not a substitute for running against MySQL or Postgres. It implements
// the semantics the store relies on each statement having, so a mistake about
// what an engine actually does would be faithfully reproduced here rather
// than caught. See TestDDL for the statements themselves.

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"fmt"
	"io"
	"strings"
	"sync"
)

// engine is the stored data, shared by every connection opened with the same
// name so that two Stores over one name see one table, as two Stores over one
// database do.
type engine struct {
	mu   sync.Mutex
	rows map[string]engineRow
	// beforeDelete, if set, runs before a DELETE is applied, with mu held.
	// Setting it to rewrite the row stands in for another client writing
	// between a Take's read and its delete.
	beforeDelete func(e *engine, key string)
	// execErr, if set, is consulted before each statement is executed and
	// any error it returns is returned in place of executing it.
	execErr func(query string) error
	// foldCase and truncateKeys make the engine behave as a table that does
	// not meet the store's requirements would: a case insensitive key
	// column, or one that silently truncates keys to truncateKeys bytes.
	foldCase     bool
	truncateKeys int
	// execs records every statement executed, in order.
	execs []string
}

// k returns key as the engine compares it.
func (e *engine) k(key string) string {
	if e.foldCase {
		key = strings.ToLower(key)
	}
	return key
}

// stored returns key as the engine stores it, which a truncating column
// does on write but not when comparing a parameter, as MySQL does outside
// strict mode.
func (e *engine) stored(key string) string {
	key = e.k(key)
	if e.truncateKeys > 0 && len(key) > e.truncateKeys {
		key = key[:e.truncateKeys]
	}
	return key
}

type engineRow struct {
	value   []byte
	version string
}

var engines sync.Map // name -> *engine

func newEngine(name string) *engine {
	e := &engine{rows: map[string]engineRow{}}
	engines.Store(name, e)
	return e
}

func init() {
	sql.Register("fakedb", fakeDriver{})
}

type fakeDriver struct{}

func (fakeDriver) Open(name string) (driver.Conn, error) {
	e, ok := engines.Load(name)
	if !ok {
		return nil, fmt.Errorf("fakedb: no engine named %q", name)
	}
	return &fakeConn{e: e.(*engine)}, nil
}

type fakeConn struct {
	e *engine
}

func (c *fakeConn) Prepare(string) (driver.Stmt, error) {
	return nil, driver.ErrSkip // ExecerContext and QueryerContext are used instead.
}

func (c *fakeConn) Close() error { return nil }

func (c *fakeConn) Begin() (driver.Tx, error) {
	return nil, fmt.Errorf("fakedb: transactions are not implemented")
}

// values flattens named arguments, none of which sqlstore names.
func values(args []driver.NamedValue) []driver.Value {
	out := make([]driver.Value, len(args))
	for i, a := range args {
		out[i] = a.Value
	}
	return out
}

func asString(v driver.Value) string {
	switch t := v.(type) {
	case string:
		return t
	case []byte:
		return string(t)
	}
	return fmt.Sprint(v)
}

func asBytes(v driver.Value) []byte {
	switch t := v.(type) {
	case []byte:
		return t
	case string:
		return []byte(t)
	}
	return nil
}

type fakeResult int64

func (r fakeResult) LastInsertId() (int64, error) { return 0, nil }
func (r fakeResult) RowsAffected() (int64, error) { return int64(r), nil }

func (c *fakeConn) ExecContext(ctx context.Context, query string, args []driver.NamedValue) (driver.Result, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	c.e.mu.Lock()
	defer c.e.mu.Unlock()
	if c.e.execErr != nil {
		if err := c.e.execErr(query); err != nil {
			return nil, err
		}
	}
	c.e.execs = append(c.e.execs, query)
	return c.exec(query, values(args))
}

// exec applies a statement, c.e.mu being held.
func (c *fakeConn) exec(query string, a []driver.Value) (driver.Result, error) {
	switch {
	case strings.HasPrefix(query, "CREATE TABLE"):
		return fakeResult(0), nil
	case strings.Contains(query, "INSERT IGNORE"), strings.Contains(query, "DO NOTHING"):
		// insert if absent: key, value, version.
		key := c.e.stored(asString(a[0]))
		if _, ok := c.e.rows[key]; ok {
			return fakeResult(0), nil
		}
		c.e.rows[key] = engineRow{value: asBytes(a[1]), version: asString(a[2])}
		return fakeResult(1), nil
	case strings.Contains(query, "ON DUPLICATE KEY UPDATE"), strings.Contains(query, "DO UPDATE SET"):
		// upsert: key, value, version.
		c.e.rows[c.e.stored(asString(a[0]))] = engineRow{value: asBytes(a[1]), version: asString(a[2])}
		return fakeResult(1), nil
	case strings.HasPrefix(query, "UPDATE "):
		// update if match: value, version, key, ifMatch.
		key, ifMatch := c.e.k(asString(a[2])), asString(a[3])
		cur, ok := c.e.rows[key]
		if !ok || cur.version != ifMatch {
			return fakeResult(0), nil
		}
		c.e.rows[key] = engineRow{value: asBytes(a[0]), version: asString(a[1])}
		return fakeResult(1), nil
	case strings.HasPrefix(query, "DELETE "):
		key := c.e.k(asString(a[0]))
		if c.e.beforeDelete != nil {
			c.e.beforeDelete(c.e, key)
		}
		cur, ok := c.e.rows[key]
		if !ok {
			return fakeResult(0), nil
		}
		if len(a) > 1 && cur.version != asString(a[1]) {
			return fakeResult(0), nil
		}
		delete(c.e.rows, key)
		return fakeResult(1), nil
	}
	return nil, fmt.Errorf("fakedb: unrecognized statement: %s", query)
}

func (c *fakeConn) QueryContext(ctx context.Context, query string, args []driver.NamedValue) (driver.Rows, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	a := values(args)
	c.e.mu.Lock()
	defer c.e.mu.Unlock()
	switch {
	case strings.HasPrefix(query, "SELECT 1 "):
		if _, ok := c.e.rows[c.e.k(asString(a[0]))]; !ok {
			return &fakeRows{cols: []string{"1"}}, nil
		}
		return &fakeRows{cols: []string{"1"}, vals: [][]driver.Value{{int64(1)}}}, nil
	case strings.Contains(query, " LIKE "):
		prefix, err := likePrefix(asString(a[0]))
		if err != nil {
			return nil, err
		}
		return c.keyRows(func(k string) bool { return strings.HasPrefix(k, prefix) }), nil
	case len(a) == 0:
		// list all.
		return c.keyRows(func(string) bool { return true }), nil
	}
	// get: key.
	row, ok := c.e.rows[c.e.k(asString(a[0]))]
	if !ok {
		return &fakeRows{cols: []string{"value", "version"}}, nil
	}
	return &fakeRows{
		cols: []string{"value", "version"},
		vals: [][]driver.Value{{row.value, []byte(row.version)}},
	}, nil
}

// keyRows returns the keys that match, c.e.mu being held.
func (c *fakeConn) keyRows(match func(string) bool) *fakeRows {
	r := &fakeRows{cols: []string{"key"}}
	for k := range c.e.rows {
		if match(k) {
			r.vals = append(r.vals, []driver.Value{[]byte(k)})
		}
	}
	return r
}

// likePrefix returns the literal prefix that pattern matches, rejecting any
// pattern that is not an escaped literal followed by '%': the store is only
// supposed to produce those, so anything else is a bug worth failing on
// rather than matching loosely.
func likePrefix(pattern string) (string, error) {
	var b strings.Builder
	for i := 0; i < len(pattern); i++ {
		switch c := pattern[i]; c {
		case '!':
			i++
			if i == len(pattern) {
				return "", fmt.Errorf("fakedb: LIKE pattern ends in an escape: %q", pattern)
			}
			b.WriteByte(pattern[i])
		case '%':
			if i != len(pattern)-1 {
				return "", fmt.Errorf("fakedb: unescaped %% other than at the end of %q", pattern)
			}
			return b.String(), nil
		case '_':
			return "", fmt.Errorf("fakedb: unescaped _ in %q", pattern)
		default:
			b.WriteByte(c)
		}
	}
	return "", fmt.Errorf("fakedb: LIKE pattern without a wildcard: %q", pattern)
}

type fakeRows struct {
	cols []string
	vals [][]driver.Value
	next int
}

func (r *fakeRows) Columns() []string { return r.cols }

func (r *fakeRows) Close() error { return nil }

func (r *fakeRows) Next(dest []driver.Value) error {
	if r.next >= len(r.vals) {
		return io.EOF
	}
	copy(dest, r.vals[r.next])
	r.next++
	return nil
}
