// Copyright 2026 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

package permissions

import (
	"errors"
	"fmt"
	"path"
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
// is a single-directory path.Match pattern (or an exact filename).
type FileGlob struct {
	raw     string
	dir     string
	pattern string
	subtree bool
}

// ParseFileGlob parses an absolute file glob pattern. Paths are slash
// separated, and a caller on a platform that does otherwise converts them, for
// example with filepath.ToSlash.
//
// Supported forms:
//   - /dir/** — the directory /dir and everything below it (Subtree() == true).
//   - /dir/*.log — files in /dir matching a single-directory path.Match pattern.
//   - /dir/file — an exact file path.
//
// Relative paths, paths that are not clean (such as those with a trailing
// slash, a "." or ".." element, or repeated slashes), wildcards in directory
// components, and "**" anywhere other than a trailing "/**" are rejected with
// ErrInvalidFileGlob.
func ParseFileGlob(pattern string) (FileGlob, error) {
	if pattern == "" {
		return FileGlob{}, fmt.Errorf("%w: empty pattern", ErrInvalidFileGlob)
	}
	if !path.IsAbs(pattern) {
		return FileGlob{}, fmt.Errorf("%w %q: path must be absolute", ErrInvalidFileGlob, pattern)
	}
	if pattern == "/**" || strings.HasSuffix(pattern, "/**") {
		dir := strings.TrimSuffix(pattern, "/**")
		if dir == "" {
			dir = "/"
		}
		if path.Clean(dir) != dir {
			return FileGlob{}, fmt.Errorf("%w %q: path must be clean", ErrInvalidFileGlob, pattern)
		}
		if strings.ContainsAny(dir, "*?[") {
			return FileGlob{}, fmt.Errorf("%w %q: wildcards are not allowed in directory components", ErrInvalidFileGlob, pattern)
		}
		return FileGlob{raw: pattern, dir: dir, subtree: true}, nil
	}
	if strings.Contains(pattern, "**") {
		return FileGlob{}, fmt.Errorf("%w %q: ** is only supported as a trailing /**", ErrInvalidFileGlob, pattern)
	}
	if pattern == "/" {
		return FileGlob{}, fmt.Errorf("%w %q: use /** for the whole tree", ErrInvalidFileGlob, pattern)
	}
	if path.Clean(pattern) != pattern {
		return FileGlob{}, fmt.Errorf("%w %q: path must be clean", ErrInvalidFileGlob, pattern)
	}
	dir := path.Dir(pattern)
	if strings.ContainsAny(dir, "*?[") {
		return FileGlob{}, fmt.Errorf("%w %q: wildcards are not allowed in directory components", ErrInvalidFileGlob, pattern)
	}
	base := path.Base(pattern)
	if _, err := path.Match(base, ""); err != nil {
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

// Matches reports whether path.Clean(p) is matched by g.
func (g FileGlob) Matches(p string) bool {
	if p == "" {
		return false
	}
	clean := path.Clean(p)
	if g.subtree {
		if g.dir == "/" {
			return strings.HasPrefix(clean, "/")
		}
		return clean == g.dir || strings.HasPrefix(clean, g.dir+"/")
	}
	if path.Dir(clean) != g.dir {
		return false
	}
	ok, err := path.Match(g.pattern, path.Base(clean))
	return err == nil && ok
}

// Regex returns an anchored POSIX-ERE-compatible regular expression equivalent
// to g (matching cleaned paths). A subtree is matched with (/[^/]*)* rather
// than .* since the latter does not match a newline in some dialects, and a
// path containing one would then escape a rule that denies the tree.
func (g FileGlob) Regex() string {
	if g.subtree {
		if g.dir == "/" {
			return "^(/[^/]*)+$"
		}
		return "^" + regexp.QuoteMeta(g.dir) + "(/[^/]*)*$"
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
	// A leading ']' inside [...] is a literal character in path.Match.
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

// FileRegex represents a compiled regular expression for read_regex,
// write_regex or exec_regex. It must match the whole of a cleaned path, so
// that a pattern such as /tmp does not also match /var/tmpfoo or /home/x/tmp/y.
type FileRegex struct {
	raw string
	re  *regexp.Regexp
}

// ParseFileRegex compiles pattern as a FileRegex.
func ParseFileRegex(pattern string) (FileRegex, error) {
	if pattern == "" {
		return FileRegex{}, fmt.Errorf("%w: empty pattern", ErrInvalidFileRegex)
	}
	re, err := regexp.Compile(`^(?:` + pattern + `)$`)
	if err != nil {
		return FileRegex{}, fmt.Errorf("%w %q: %v", ErrInvalidFileRegex, pattern, err)
	}
	return FileRegex{raw: pattern, re: re}, nil
}

// String returns the original regular expression string.
func (r FileRegex) String() string { return r.raw }

// Regexp returns the compiled *regexp.Regexp, which is the original expression
// anchored at both ends.
func (r FileRegex) Regexp() *regexp.Regexp { return r.re }

// Matches reports whether path.Clean(p) matches r.
func (r FileRegex) Matches(p string) bool {
	if r.re == nil || p == "" {
		return false
	}
	return r.re.MatchString(path.Clean(p))
}
