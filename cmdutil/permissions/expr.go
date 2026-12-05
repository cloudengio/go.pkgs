// Copyright 2026 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

package permissions

import (
	"fmt"
	"strings"
	"unicode"
)

type parsedExpr struct {
	deny bool
	name string
	args []string
}

// parseExpr parses a permission expression of the form:
//
//	[!|~]func(arg1, arg2, ...)
//
// Arguments may be single-quoted ('...'), double-quoted ("..."), or unquoted
// tokens not containing commas, parentheses, or quotes. Within quotes, \\ and
// an escaped quote yield a single character, whereas other escapes, such as
// \s or \., are preserved for use in regular expressions: a literal backslash
// in a regular expression therefore requires four backslashes.
func parseExpr(raw string) (parsedExpr, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return parsedExpr{}, fmt.Errorf("empty permission expression")
	}
	var deny bool
	if strings.HasPrefix(s, "!") || strings.HasPrefix(s, "~") {
		deny = true
		s = strings.TrimSpace(s[1:])
	}
	openIdx := strings.IndexByte(s, '(')
	if openIdx <= 0 || !strings.HasSuffix(s, ")") {
		return parsedExpr{}, fmt.Errorf("invalid permission expression %q: expected name(args...)", raw)
	}
	name := strings.TrimSpace(s[:openIdx])
	if !isValidIdent(name) {
		return parsedExpr{}, fmt.Errorf("invalid permission function name %q in %q", name, raw)
	}
	inner := strings.TrimSpace(s[openIdx+1 : len(s)-1])
	if inner == "" {
		return parsedExpr{deny: deny, name: name}, nil
	}
	args, err := parseArgs(inner)
	if err != nil {
		return parsedExpr{}, fmt.Errorf("parsing arguments in %q: %w", raw, err)
	}
	return parsedExpr{deny: deny, name: name, args: args}, nil
}

func isValidIdent(s string) bool {
	if s == "" {
		return false
	}
	for i, r := range s {
		if i == 0 {
			if !unicode.IsLetter(r) && r != '_' {
				return false
			}
			continue
		}
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '_' && r != '.' {
			return false
		}
	}
	return true
}

func isSpace(c byte) bool {
	return c == ' ' || c == '\t' || c == '\n' || c == '\r'
}

func skipSpace(s string, i int) int {
	for i < len(s) && isSpace(s[i]) {
		i++
	}
	return i
}

func parseArgs(s string) ([]string, error) {
	var args []string
	for i := skipSpace(s, 0); i < len(s); {
		arg, next, err := parseOneArg(s, i)
		if err != nil {
			return nil, err
		}
		args = append(args, arg)
		i = skipSpace(s, next)
		if i == len(s) {
			break
		}
		if s[i] != ',' {
			return nil, fmt.Errorf("expected ',' at position %d, got %q", i, s[i])
		}
		i = skipSpace(s, i+1)
		if i == len(s) {
			return nil, fmt.Errorf("trailing comma")
		}
	}
	return args, nil
}

func parseOneArg(s string, i int) (string, int, error) {
	switch s[i] {
	case '\'', '"':
		return parseQuotedArg(s, i)
	case ',', ')':
		return "", 0, fmt.Errorf("unexpected %q", s[i])
	}
	start := i
	for i < len(s) && !strings.ContainsRune(",()'\"", rune(s[i])) {
		i++
	}
	if i < len(s) && s[i] != ',' {
		return "", 0, fmt.Errorf("unexpected %q in unquoted argument", s[i])
	}
	return strings.TrimSpace(s[start:i]), i, nil
}

func parseQuotedArg(s string, start int) (string, int, error) {
	quote := s[start]
	var b strings.Builder
	i := start + 1
	n := len(s)
	for i < n {
		ch := s[i]
		if ch == '\\' && i+1 < n {
			next := s[i+1]
			if next == quote || next == '\\' {
				b.WriteByte(next)
				i += 2
				continue
			}
			// Preserve regex escapes such as \s, \d, \. verbatim.
			b.WriteByte(ch)
			b.WriteByte(next)
			i += 2
			continue
		}
		if ch == quote {
			return b.String(), i + 1, nil
		}
		b.WriteByte(ch)
		i++
	}
	return "", 0, fmt.Errorf("unterminated %c quote", quote)
}
