// Copyright 2026 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

package permissions

import (
	"errors"
	"fmt"
	"path/filepath"
	"regexp"
	"strings"
)

var (
	// ErrInvalidFileGlob is returned by ParseFileGlob for a pattern it cannot parse.
	ErrInvalidFileGlob = errors.New("invalid file glob")
	// ErrInvalidFileRegex is returned by ParseFileRegex for a pattern it cannot compile.
	ErrInvalidFileRegex = errors.New("invalid file regex")
)

// FileGlob represents a parsed glob pattern for read_glob or write_glob.
// A trailing /** matches an entire directory tree; otherwise the base element
// is a single-directory filepath.Match pattern (or an exact filename).
type FileGlob struct {
	raw     string
	dir     string
	pattern string
	subtree bool
}

// ParseFileGlob parses an absolute file glob pattern.
//
// Supported forms:
//   - /dir/** — the directory /dir and everything below it (Subtree() == true).
//   - /dir/*.log — files in /dir matching a single-directory filepath.Match pattern.
//   - /dir/file — an exact file path.
//
// Relative paths, wildcards in directory components, and "**" anywhere other
// than a trailing "/**" are rejected with ErrInvalidFileGlob.
func ParseFileGlob(pattern string) (FileGlob, error) {
	if pattern == "" {
		return FileGlob{}, fmt.Errorf("%w: empty pattern", ErrInvalidFileGlob)
	}
	if !filepath.IsAbs(pattern) {
		return FileGlob{}, fmt.Errorf("%w %q: path must be absolute", ErrInvalidFileGlob, pattern)
	}
	if pattern == "/**" || strings.HasSuffix(pattern, "/**") {
		dir := strings.TrimSuffix(pattern, "/**")
		if dir == "" {
			dir = "/"
		}
		dir = filepath.Clean(dir)
		if strings.ContainsAny(dir, "*?[") {
			return FileGlob{}, fmt.Errorf("%w %q: wildcards are not allowed in directory components", ErrInvalidFileGlob, pattern)
		}
		return FileGlob{raw: pattern, dir: dir, subtree: true}, nil
	}
	if strings.Contains(pattern, "**") {
		return FileGlob{}, fmt.Errorf("%w %q: ** is only supported as a trailing /**", ErrInvalidFileGlob, pattern)
	}
	dir := filepath.Clean(filepath.Dir(pattern))
	if strings.ContainsAny(dir, "*?[") {
		return FileGlob{}, fmt.Errorf("%w %q: wildcards are not allowed in directory components", ErrInvalidFileGlob, pattern)
	}
	base := filepath.Base(pattern)
	if _, err := filepath.Match(base, ""); err != nil {
		return FileGlob{}, fmt.Errorf("%w %q: %v", ErrInvalidFileGlob, pattern, err)
	}
	return FileGlob{raw: pattern, dir: dir, pattern: base}, nil
}

// String returns the original pattern string.
func (g FileGlob) String() string { return g.raw }

// Dir returns the cleaned directory path of the glob.
func (g FileGlob) Dir() string { return g.dir }

// Pattern returns the single-directory filename pattern, or "" for a subtree.
func (g FileGlob) Pattern() string { return g.pattern }

// Subtree reports whether g matches an entire directory tree (/**).
func (g FileGlob) Subtree() bool { return g.subtree }

// Matches reports whether filepath.Clean(path) is matched by g.
func (g FileGlob) Matches(path string) bool {
	if path == "" {
		return false
	}
	clean := filepath.Clean(path)
	if g.subtree {
		if g.dir == "/" {
			return strings.HasPrefix(clean, "/")
		}
		return clean == g.dir || strings.HasPrefix(clean, g.dir+"/")
	}
	if filepath.Dir(clean) != g.dir {
		return false
	}
	ok, err := filepath.Match(g.pattern, filepath.Base(clean))
	return err == nil && ok
}

// Regex returns an anchored POSIX-ERE-compatible regular expression equivalent
// to g (matching cleaned paths).
func (g FileGlob) Regex() string {
	if g.subtree {
		if g.dir == "/" {
			return "^/.*$"
		}
		return "^" + regexp.QuoteMeta(g.dir) + "(/.*)?$"
	}
	prefix := regexp.QuoteMeta(g.dir)
	if g.dir != "/" {
		prefix += "/"
	}
	return "^" + prefix + globPatternToPOSIXRegex(g.pattern) + "$"
}

func globPatternToPOSIXRegex(pat string) string {
	var b strings.Builder
	b.Grow(len(pat) * 2)
	for i := 0; i < len(pat); i++ {
		switch pat[i] {
		case '*':
			b.WriteString("[^/]*")
		case '?':
			b.WriteString("[^/]")
		case '\\':
			if i+1 < len(pat) {
				i++
				b.WriteString(regexp.QuoteMeta(pat[i : i+1]))
			}
		case '[':
			end := writeGlobCharClass(&b, pat, i)
			i = end
		default:
			b.WriteString(regexp.QuoteMeta(pat[i : i+1]))
		}
	}
	return b.String()
}

func writeGlobCharClass(b *strings.Builder, pat string, start int) int {
	i := start + 1
	b.WriteByte('[')
	if i < len(pat) && pat[i] == '^' {
		b.WriteString("^/")
		i++
	}
	// A leading ']' inside [...] is a literal character in filepath.Match.
	if i < len(pat) && pat[i] == ']' {
		b.WriteByte(']')
		i++
	}
	for i < len(pat) && pat[i] != ']' {
		b.WriteByte(pat[i])
		i++
	}
	b.WriteByte(']')
	return i
}

// FileRegex represents a compiled regular expression for read_regex or
// write_regex.
type FileRegex struct {
	raw string
	re  *regexp.Regexp
}

// ParseFileRegex compiles pattern as a FileRegex.
func ParseFileRegex(pattern string) (FileRegex, error) {
	if pattern == "" {
		return FileRegex{}, fmt.Errorf("%w: empty pattern", ErrInvalidFileRegex)
	}
	re, err := regexp.Compile(pattern)
	if err != nil {
		return FileRegex{}, fmt.Errorf("%w %q: %v", ErrInvalidFileRegex, pattern, err)
	}
	return FileRegex{raw: pattern, re: re}, nil
}

// String returns the original regular expression string.
func (r FileRegex) String() string { return r.raw }

// Regexp returns the compiled *regexp.Regexp.
func (r FileRegex) Regexp() *regexp.Regexp { return r.re }

// Matches reports whether filepath.Clean(path) matches r.
func (r FileRegex) Matches(path string) bool {
	if r.re == nil || path == "" {
		return false
	}
	return r.re.MatchString(filepath.Clean(path))
}
