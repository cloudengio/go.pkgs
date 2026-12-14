// Copyright 2026 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

package permissions

import (
	"fmt"
	"maps"
	"slices"
	"strings"
)

// isVariableName reports whether s can name a variable: a letter or
// underscore followed by letters, digits and underscores.
func isVariableName(s string) bool {
	for i, r := range s {
		switch {
		case r == '_', r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z':
		case r >= '0' && r <= '9' && i > 0:
		default:
			return false
		}
	}
	return s != ""
}

// expandVariables replaces $name and ${name} in s for each name in vars. A
// reference to any other name, including the $ that ends a regular expression,
// is left as it is.
func expandVariables(s string, vars map[string]string) string {
	return expandWith(s, func(name string) (string, bool) {
		val, ok := vars[name]
		return val, ok
	})
}

func expandWith(s string, lookup func(string) (string, bool)) string {
	if !strings.Contains(s, "$") {
		return s
	}
	var out strings.Builder
	for i := 0; i < len(s); {
		if s[i] != '$' {
			out.WriteByte(s[i])
			i++
			continue
		}
		name, end := variableAt(s, i+1)
		if val, ok := lookup(name); ok && name != "" {
			out.WriteString(val)
			i = end
			continue
		}
		out.WriteByte('$')
		i++
	}
	return out.String()
}

// variableAt returns the name that follows a $, which is at s[start-1], and
// the index after it, including the closing brace for ${name}.
func variableAt(s string, start int) (name string, end int) {
	if start < len(s) && s[start] == '{' {
		if n := strings.IndexByte(s[start:], '}'); n > 0 {
			return s[start+1 : start+n], start + n + 1
		}
		return "", start
	}
	end = start
	for end < len(s) && isVariableName(s[start:end+1]) {
		end++
	}
	return s[start:end], end
}

// resolveVariables returns vars with the references in each value to other
// variables expanded, regardless of the order in which they are declared.
func resolveVariables(vars map[string]string) (map[string]string, error) {
	names := slices.Sorted(maps.Keys(vars))
	for _, name := range names {
		if !isVariableName(name) {
			return nil, fmt.Errorf("variables: invalid name %q", name)
		}
	}
	resolved := make(map[string]string, len(vars))
	visiting := map[string]bool{}
	var cycle string
	var resolve func(name string) (string, bool)
	resolve = func(name string) (string, bool) {
		if val, ok := resolved[name]; ok {
			return val, true
		}
		raw, ok := vars[name]
		if !ok {
			return "", false
		}
		if visiting[name] {
			cycle = name
			return "", false
		}
		visiting[name] = true
		val := expandWith(raw, resolve)
		delete(visiting, name)
		resolved[name] = val
		return val, true
	}
	for _, name := range names {
		resolve(name)
		if cycle != "" {
			return nil, fmt.Errorf("variables: %q refers to itself, directly or via other variables", cycle)
		}
	}
	return resolved, nil
}

// withVariables returns c with the variables in c.Variables expanded in the
// matches, permissions and network ACLs. c itself is not changed, and is
// returned if it has no variables.
func (c *Config) withVariables() (*Config, error) {
	if len(c.Variables) == 0 {
		return c, nil
	}
	vars, err := resolveVariables(c.Variables)
	if err != nil {
		return nil, err
	}
	exp := func(s string) string { return expandVariables(s, vars) }
	expAll := func(l []string) []string {
		out := make([]string, len(l))
		for i, s := range l {
			out[i] = exp(s)
		}
		return out
	}
	out := *c
	out.Variables = nil
	out.Permissions = make(map[string][]string, len(c.Permissions))
	for name, exprs := range c.Permissions {
		out.Permissions[name] = expAll(exprs)
	}
	out.Network = make(map[string]NetworkACLConfig, len(c.Network))
	for name, acl := range c.Network {
		out.Network[name] = expandNetwork(acl.Clone(), expAll)
	}
	out.Deny = slices.Clone(c.Deny)
	for i := range out.Deny {
		out.Deny[i].Match = expandMatch(out.Deny[i].Match, exp, expAll)
	}
	out.Allow = slices.Clone(c.Allow)
	for i := range out.Allow {
		out.Allow[i].Match = expandMatch(out.Allow[i].Match, exp, expAll)
		out.Allow[i].Permissions = expAll(out.Allow[i].Permissions)
	}
	return &out, nil
}

func expandMatch(m ActionMatch, exp func(string) string, expAll func([]string) []string) ActionMatch {
	m.Command, m.Program = exp(m.Command), exp(m.Program)
	if m.Args != nil {
		m.Args = expAll(m.Args)
	}
	return m
}

// expandNetwork expands the string entries of acl, which must be a clone.
func expandNetwork(acl NetworkACLConfig, expAll func([]string) []string) NetworkACLConfig {
	acl.Domains.Allow, acl.Domains.Deny = expAll(acl.Domains.Allow), expAll(acl.Domains.Deny)
	acl.IPs.Allow, acl.IPs.Deny = expAll(acl.IPs.Allow), expAll(acl.IPs.Deny)
	acl.URLs.AllowPrefixes, acl.URLs.DenyPrefixes = expAll(acl.URLs.AllowPrefixes), expAll(acl.URLs.DenyPrefixes)
	acl.URLs.AllowRegexps, acl.URLs.DenyRegexps = expAll(acl.URLs.AllowRegexps), expAll(acl.URLs.DenyRegexps)
	return acl
}
