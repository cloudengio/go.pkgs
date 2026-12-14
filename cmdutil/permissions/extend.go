// Copyright 2026 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

package permissions

import (
	"fmt"
	"path"
	"path/filepath"
	"regexp"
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
// per Expr. The "~name(...)" form, and the allow(...) and deny(...) aliases
// for action(...) and !action(...), are accepted by Config.Compile as well.
func DenyExpr(name string, args ...string) string {
	return formatExpr(true, name, args...)
}

var quoteReplacer = strings.NewReplacer(`\`, `\\`, `'`, `\'`)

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
		b.WriteString(quoteReplacer.Replace(a))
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
	out.Permissions = cloneStringSliceMap(c.Permissions)
	out.ApplyPermissions = cloneStringSliceMap(c.ApplyPermissions)
	out.Network = cloneNetworkMap(c.Network)
	out.Deny = slices.Clone(c.Deny)
	for i := range out.Deny {
		out.Deny[i].Match.Args = slices.Clone(out.Deny[i].Match.Args)
	}
	out.Allow = cloneActionSpecs(c.Allow)
	return out
}

func cloneStringSliceMap(m map[string][]string) map[string][]string {
	if m == nil {
		return nil
	}
	out := make(map[string][]string, len(m))
	for k, v := range m {
		out[k] = slices.Clone(v)
	}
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

// AddNetwork sets the named network ACL in c.Network, creating the map if it
// does not yet exist.
func (c *Config) AddNetwork(name string, acl NetworkACLConfig) {
	if c.Network == nil {
		c.Network = make(map[string]NetworkACLConfig)
	}
	c.Network[name] = acl.Clone()
}

func cloneNetworkMap(m map[string]NetworkACLConfig) map[string]NetworkACLConfig {
	if m == nil {
		return nil
	}
	out := make(map[string]NetworkACLConfig, len(m))
	for k, v := range m {
		out[k] = v.Clone()
	}
	return out
}

// NetworkACLs returns the NetworkACLConfigs configured for the named allow
// action (including those inherited via apply_permissions and use(...)); an
// unnamed action cannot be looked up here. If the action has no netacl(...)
// rules, it returns nil, nil (networking is disabled). The ACLs are
// alternatives: use MergeNetworkACLs to combine them into one.
func (c *Config) NetworkACLs(action string) ([]NetworkACLConfig, error) {
	i, err := c.allowIndex(action)
	if err != nil {
		return nil, err
	}
	exprs := append(c.applied(c.Allow[i].Name), c.Allow[i].Permissions...)
	return c.collectNetACLs(exprs, make(map[string]bool))
}

func (c *Config) collectNetACLs(exprs []string, visiting map[string]bool) ([]NetworkACLConfig, error) {
	var out []NetworkACLConfig
	for _, raw := range exprs {
		expr, err := parseExpr(raw)
		if err != nil {
			return nil, err
		}
		switch expr.name {
		case "use":
			if expr.deny {
				return nil, fmt.Errorf("cannot negate use(...) in %q", raw)
			}
			for _, ref := range expr.args {
				if visiting[ref] {
					return nil, fmt.Errorf("cyclic permission reference involving %q", ref)
				}
				sub, ok := c.Permissions[ref]
				if !ok {
					return nil, fmt.Errorf("unknown named permission %q", ref)
				}
				visiting[ref] = true
				nested, err := c.collectNetACLs(sub, visiting)
				delete(visiting, ref)
				if err != nil {
					return nil, err
				}
				out = append(out, nested...)
			}
		case FuncNetACL:
			acls, err := c.resolveNetACLCall(expr, raw)
			if err != nil {
				return nil, err
			}
			out = append(out, acls...)
		}
	}
	return out, nil
}

func (c *Config) resolveNetACLCall(expr parsedExpr, raw string) ([]NetworkACLConfig, error) {
	if expr.deny {
		return nil, fmt.Errorf("cannot negate %s(...) in %q", FuncNetACL, raw)
	}
	if len(expr.args) == 0 {
		return nil, fmt.Errorf("%s() requires at least one network ACL name", FuncNetACL)
	}
	out := make([]NetworkACLConfig, len(expr.args))
	for i, ref := range expr.args {
		acl, ok := c.Network[ref]
		if !ok {
			return nil, fmt.Errorf("unknown network ACL %q in %q", ref, raw)
		}
		out[i] = acl.Clone()
	}
	return out, nil
}

// AddAllow appends copies of one or more allow ActionSpecs to c.Allow.
func (c *Config) AddAllow(actions ...ActionSpec) {
	c.Allow = append(c.Allow, cloneActionSpecs(actions)...)
}

// AddDeny appends copies of one or more DenySpecs to c.Deny.
func (c *Config) AddDeny(actions ...DenySpec) {
	for _, a := range actions {
		a.Match.Args = slices.Clone(a.Match.Args)
		c.Deny = append(c.Deny, a)
	}
}

// AddApplyPermission adds the named allow actions to ApplyPermissions[name],
// applying that permission set to them. Use AllActions to apply it to every
// allow action. It does nothing if actions is empty.
func (c *Config) AddApplyPermission(name string, actions ...string) {
	if len(actions) == 0 {
		return
	}
	if c.ApplyPermissions == nil {
		c.ApplyPermissions = make(map[string][]string)
	}
	c.ApplyPermissions[name] = append(c.ApplyPermissions[name], actions...)
}

// RemoveApplyPermission removes the named allow actions, or AllActions, from
// ApplyPermissions[name], deleting the entry once it is empty. It does nothing
// if actions is empty.
func (c *Config) RemoveApplyPermission(name string, actions ...string) {
	if len(actions) == 0 {
		return
	}
	left := slices.DeleteFunc(c.ApplyPermissions[name], func(a string) bool {
		return slices.Contains(actions, a)
	})
	if len(left) == 0 {
		delete(c.ApplyPermissions, name)
		return
	}
	c.ApplyPermissions[name] = left
}

// AddActionPermissions appends exprs to the Permissions of the allow action
// called action. It returns an error if there is no such action.
func (c *Config) AddActionPermissions(action string, exprs ...string) error {
	i, err := c.allowIndex(action)
	if err != nil {
		return err
	}
	c.Allow[i].Permissions = append(c.Allow[i].Permissions, exprs...)
	return nil
}

// RemoveActionPermissions removes every occurrence of each of exprs from the
// Permissions of the allow action called action. Expressions must match
// exactly, as written in the configuration, and those not present are ignored.
// It returns an error if there is no such action.
func (c *Config) RemoveActionPermissions(action string, exprs ...string) error {
	i, err := c.allowIndex(action)
	if err != nil {
		return err
	}
	c.Allow[i].Permissions = slices.DeleteFunc(c.Allow[i].Permissions, func(e string) bool {
		return slices.Contains(exprs, e)
	})
	return nil
}

func (c *Config) allowIndex(action string) (int, error) {
	if action != "" {
		for i := range c.Allow {
			if c.Allow[i].Name == action {
				return i, nil
			}
		}
	}
	return 0, fmt.Errorf("unknown allow action %q", action)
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
	for k, v := range src {
		c.Permissions[k] = append(c.Permissions[k], v...)
	}
}

// fileFuncs names the glob and regex permission functions for each file op.
var fileFuncs = map[string]struct{ glob, regex string }{
	KindFileRead:  {FuncReadGlob, FuncReadRegex},
	KindFileWrite: {FuncWriteGlob, FuncWriteRegex},
	KindFileExec:  {FuncExecGlob, FuncExecRegex},
}

func fileGlobFunc(op string) string { return fileFunc(op).glob }

func fileRegexFunc(op string) string { return fileFunc(op).regex }

func fileFunc(op string) struct{ glob, regex string } {
	f, ok := fileFuncs[op]
	if !ok {
		panic(fmt.Sprintf("permissions: unknown file op %q", op))
	}
	return f
}

// resolveGlobWithCWD roots a relative glob at cwd. The result is cleaned, so
// a glob containing ".." may refer outside of cwd.
func resolveGlobWithCWD(cwd, g string) string {
	if cwd == "" || filepath.IsAbs(g) || strings.HasPrefix(g, "/") {
		return g
	}
	return path.Join(filepath.ToSlash(cwd), g)
}

// resolveRegexWithCWD roots a relative regular expression at cwd. The
// expression is grouped so that alternation stays within cwd.
func resolveRegexWithCWD(cwd, p string) string {
	if cwd == "" || strings.HasPrefix(p, "/") || strings.HasPrefix(p, "^/") {
		return p
	}
	cleanCWD := path.Clean(filepath.ToSlash(cwd))
	prefix := "/"
	if cleanCWD != "/" {
		prefix = regexp.QuoteMeta(cleanCWD) + "/"
	}
	if rest, ok := strings.CutPrefix(p, "^"); ok {
		return "^" + prefix + "(?:" + rest + ")"
	}
	return prefix + "(?:" + p + ")"
}

func (c *Config) addFileExprs(deny bool, fnForOp func(string) string, resolve func(string, string) string, cwd string, ops []string, args ...string) {
	if len(args) == 0 || len(ops) == 0 {
		return
	}
	resolved := make([]string, len(args))
	for i, a := range args {
		resolved[i] = resolve(cwd, a)
	}
	exprs := make([]string, len(ops))
	for i, op := range ops {
		exprs[i] = formatExpr(deny, fnForOp(op), resolved...)
	}
	c.AddAllowPermission(exprs...)
}

// AllowFileGlob appends allow glob expressions for each op in ops
// (KindFileRead, KindFileWrite, KindFileExec) to every action in c.Allow.
// When cwd is non-empty, relative globs are resolved against cwd, and may
// refer outside of it if they contain "..".
func (c *Config) AllowFileGlob(cwd string, ops []string, globs ...string) {
	c.addFileExprs(false, fileGlobFunc, resolveGlobWithCWD, cwd, ops, globs...)
}

// DenyFileGlob appends negated glob expressions for each op in ops
// (KindFileRead, KindFileWrite, KindFileExec) to every action in c.Allow.
// When cwd is non-empty, relative globs are resolved against cwd, and may
// refer outside of it if they contain "..".
func (c *Config) DenyFileGlob(cwd string, ops []string, globs ...string) {
	c.addFileExprs(true, fileGlobFunc, resolveGlobWithCWD, cwd, ops, globs...)
}

// AllowFileRegex appends allow regex expressions for each op in ops
// (KindFileRead, KindFileWrite, KindFileExec) to every action in c.Allow.
// When cwd is non-empty, patterns that are not already anchored at or starting
// with "/" have the escaped cwd prefixed, and are grouped so that alternation
// stays within it. An absolute pattern must therefore start with "/" or "^/",
// a pattern such as "^(/a|/b)$" is taken to be relative.
func (c *Config) AllowFileRegex(cwd string, ops []string, patterns ...string) {
	c.addFileExprs(false, fileRegexFunc, resolveRegexWithCWD, cwd, ops, patterns...)
}

// DenyFileRegex appends negated regex expressions for each op in ops
// (KindFileRead, KindFileWrite, KindFileExec) to every action in c.Allow.
// When cwd is non-empty, patterns that are not already anchored at or starting
// with "/" have the escaped cwd prefixed, and are grouped so that alternation
// stays within it. An absolute pattern must therefore start with "/" or "^/",
// a pattern such as "^(/a|/b)$" is taken to be relative.
func (c *Config) DenyFileRegex(cwd string, ops []string, patterns ...string) {
	c.addFileExprs(true, fileRegexFunc, resolveRegexWithCWD, cwd, ops, patterns...)
}

// AllowReadGlob appends read_glob(globs...) to every action in c.Allow.
// When cwd is non-empty, relative globs are resolved against cwd.
func (c *Config) AllowReadGlob(cwd string, globs ...string) {
	c.AllowFileGlob(cwd, []string{KindFileRead}, globs...)
}

// DenyReadGlob appends !read_glob(globs...) to every action in c.Allow.
// When cwd is non-empty, relative globs are resolved against cwd.
func (c *Config) DenyReadGlob(cwd string, globs ...string) {
	c.DenyFileGlob(cwd, []string{KindFileRead}, globs...)
}

// AllowWriteGlob appends write_glob(globs...) to every action in c.Allow.
// When cwd is non-empty, relative globs are resolved against cwd.
func (c *Config) AllowWriteGlob(cwd string, globs ...string) {
	c.AllowFileGlob(cwd, []string{KindFileWrite}, globs...)
}

// DenyWriteGlob appends !write_glob(globs...) to every action in c.Allow.
// When cwd is non-empty, relative globs are resolved against cwd.
func (c *Config) DenyWriteGlob(cwd string, globs ...string) {
	c.DenyFileGlob(cwd, []string{KindFileWrite}, globs...)
}

// AllowExecGlob appends exec_glob(globs...) to every action in c.Allow.
// When cwd is non-empty, relative globs are resolved against cwd.
func (c *Config) AllowExecGlob(cwd string, globs ...string) {
	c.AllowFileGlob(cwd, []string{KindFileExec}, globs...)
}

// DenyExecGlob appends !exec_glob(globs...) to every action in c.Allow.
// When cwd is non-empty, relative globs are resolved against cwd.
func (c *Config) DenyExecGlob(cwd string, globs ...string) {
	c.DenyFileGlob(cwd, []string{KindFileExec}, globs...)
}

// AllowReadWriteGlob appends read_glob(globs...) and write_glob(globs...) to
// every action in c.Allow. When cwd is non-empty, relative globs are resolved
// against cwd.
func (c *Config) AllowReadWriteGlob(cwd string, globs ...string) {
	c.AllowFileGlob(cwd, []string{KindFileRead, KindFileWrite}, globs...)
}

// DenyReadWriteGlob appends !read_glob(globs...) and !write_glob(globs...) to
// every action in c.Allow. When cwd is non-empty, relative globs are resolved
// against cwd.
func (c *Config) DenyReadWriteGlob(cwd string, globs ...string) {
	c.DenyFileGlob(cwd, []string{KindFileRead, KindFileWrite}, globs...)
}

// AllowReadWriteRegex appends read_regex(patterns...) and
// write_regex(patterns...) to every action in c.Allow. When cwd is non-empty,
// relative patterns are prefixed with the escaped cwd.
func (c *Config) AllowReadWriteRegex(cwd string, patterns ...string) {
	c.AllowFileRegex(cwd, []string{KindFileRead, KindFileWrite}, patterns...)
}

// DenyReadWriteRegex appends !read_regex(patterns...) and
// !write_regex(patterns...) to every action in c.Allow. When cwd is non-empty,
// relative patterns are prefixed with the escaped cwd.
func (c *Config) DenyReadWriteRegex(cwd string, patterns ...string) {
	c.DenyFileRegex(cwd, []string{KindFileRead, KindFileWrite}, patterns...)
}

// AllowReadRegex appends read_regex(patterns...) to every action in c.Allow.
// When cwd is non-empty, relative patterns are prefixed with the escaped cwd.
func (c *Config) AllowReadRegex(cwd string, patterns ...string) {
	c.AllowFileRegex(cwd, []string{KindFileRead}, patterns...)
}

// DenyReadRegex appends !read_regex(patterns...) to every action in c.Allow.
// When cwd is non-empty, relative patterns are prefixed with the escaped cwd.
func (c *Config) DenyReadRegex(cwd string, patterns ...string) {
	c.DenyFileRegex(cwd, []string{KindFileRead}, patterns...)
}

// AllowWriteRegex appends write_regex(patterns...) to every action in c.Allow.
// When cwd is non-empty, relative patterns are prefixed with the escaped cwd.
func (c *Config) AllowWriteRegex(cwd string, patterns ...string) {
	c.AllowFileRegex(cwd, []string{KindFileWrite}, patterns...)
}

// DenyWriteRegex appends !write_regex(patterns...) to every action in c.Allow.
// When cwd is non-empty, relative patterns are prefixed with the escaped cwd.
func (c *Config) DenyWriteRegex(cwd string, patterns ...string) {
	c.DenyFileRegex(cwd, []string{KindFileWrite}, patterns...)
}

// AllowExecRegex appends exec_regex(patterns...) to every action in c.Allow.
// When cwd is non-empty, relative patterns are prefixed with the escaped cwd.
func (c *Config) AllowExecRegex(cwd string, patterns ...string) {
	c.AllowFileRegex(cwd, []string{KindFileExec}, patterns...)
}

// DenyExecRegex appends !exec_regex(patterns...) to every action in c.Allow.
// When cwd is non-empty, relative patterns are prefixed with the escaped cwd.
func (c *Config) DenyExecRegex(cwd string, patterns ...string) {
	c.DenyFileRegex(cwd, []string{KindFileExec}, patterns...)
}
