// Copyright 2026 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

package permissions

import (
	"maps"
	"slices"
	"strings"
)

// Expr formats a permission expression "name('arg1', 'arg2', ...)" with
// arguments quoted so paths containing spaces, commas, parentheses or quotes
// round-trip through Config.Compile.
func Expr(name string, args ...string) string {
	return formatExpr(false, name, args...)
}

// DenyExpr formats a negated permission expression "!name('arg1', ...)" as
// per Expr.
func DenyExpr(name string, args ...string) string {
	return formatExpr(true, name, args...)
}

func formatExpr(deny bool, name string, args ...string) string {
	var b strings.Builder
	if deny {
		b.WriteByte('!')
	}
	b.WriteString(name)
	b.WriteByte('(')
	for i, a := range args {
		if i > 0 {
			b.WriteString(", ")
		}
		b.WriteByte('\'')
		for j := 0; j < len(a); j++ {
			switch a[j] {
			case '\\', '\'':
				b.WriteByte('\\')
				b.WriteByte(a[j])
			default:
				b.WriteByte(a[j])
			}
		}
		b.WriteByte('\'')
	}
	b.WriteByte(')')
	return b.String()
}

// Clone returns a deep copy of c so a base Config can be extended per
// invocation without mutating the original.
func (c *Config) Clone() *Config {
	if c == nil {
		return nil
	}
	out := &Config{}
	if c.Permissions != nil {
		out.Permissions = make(map[string][]string, len(c.Permissions))
		for k, v := range c.Permissions {
			out.Permissions[k] = slices.Clone(v)
		}
	}
	out.Deny = cloneActionSpecs(c.Deny)
	out.Allow = cloneActionSpecs(c.Allow)
	return out
}

func cloneActionSpecs(specs []ActionSpec) []ActionSpec {
	if specs == nil {
		return nil
	}
	out := make([]ActionSpec, len(specs))
	for i, s := range specs {
		s.Match.Args = slices.Clone(s.Match.Args)
		s.Permissions = slices.Clone(s.Permissions)
		out[i] = s
	}
	return out
}

// AddPermission appends exprs to the named permission set name, creating it
// if it does not yet exist.
func (c *Config) AddPermission(name string, exprs ...string) {
	if c.Permissions == nil {
		c.Permissions = make(map[string][]string)
	}
	c.Permissions[name] = append(c.Permissions[name], exprs...)
}

// AddAllow appends one or more allow ActionSpecs to c.Allow.
func (c *Config) AddAllow(actions ...ActionSpec) {
	c.Allow = append(c.Allow, actions...)
}

// AddDeny appends one or more deny ActionSpecs to c.Deny.
func (c *Config) AddDeny(actions ...ActionSpec) {
	c.Deny = append(c.Deny, actions...)
}

// AddAllowPermission appends exprs to the Permissions of every action in
// c.Allow.
func (c *Config) AddAllowPermission(exprs ...string) {
	for i := range c.Allow {
		c.Allow[i].Permissions = append(c.Allow[i].Permissions, exprs...)
	}
}

// UseForAllAllow appends use(names...) to the Permissions of every action in
// c.Allow.
func (c *Config) UseForAllAllow(names ...string) {
	if len(names) == 0 {
		return
	}
	c.AddAllowPermission(Expr("use", names...))
}

// MergePermissions copies any named permission sets from src into c,
// appending expressions when a name already exists in c.
func (c *Config) MergePermissions(src map[string][]string) {
	if len(src) == 0 {
		return
	}
	if c.Permissions == nil {
		c.Permissions = make(map[string][]string, len(src))
	}
	for k := range maps.Keys(src) {
		c.Permissions[k] = append(c.Permissions[k], src[k]...)
	}
}
