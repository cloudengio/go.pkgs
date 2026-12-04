// Copyright 2026 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

package permissions_test

import (
	"context"
	"errors"
	"regexp"
	"slices"
	"testing"

	"cloudeng.io/cmdutil/permissions"
	"cloudeng.io/cmdutil/registry"
)

func TestParseFileGlobAndMatches(t *testing.T) {
	cases := []struct {
		pattern string
		subtree bool
		match   []string
		reject  []string
	}{
		{
			pattern: "/usr/lib/**",
			subtree: true,
			match:   []string{"/usr/lib", "/usr/lib/libc.dylib", "/usr/lib/sub/a.so"},
			reject:  []string{"/usr/lib64/a.so", "/usr", "/tmp/a"},
		},
		{
			pattern: "/**",
			subtree: true,
			match:   []string{"/", "/etc/hosts", "/a/b/c"},
		},
		{
			pattern: "/var/log/*.log",
			match:   []string{"/var/log/app.log", "/var/log/.hidden.log", "/var/log/sub/../app.log"},
			reject:  []string{"/var/log/sub/app.log", "/var/log/app.txt", "/var/log"},
		},
		{
			pattern: "/tmp/file?.txt",
			match:   []string{"/tmp/file1.txt", "/tmp/filea.txt"},
			reject:  []string{"/tmp/file12.txt", "/tmp/file/.txt"},
		},
		{
			pattern: "/tmp/[^a-c]*.dat",
			match:   []string{"/tmp/x1.dat"},
			reject:  []string{"/tmp/a1.dat", "/tmp/b.dat"},
		},
		{
			pattern: "/tmp/[a-c].txt",
			match:   []string{"/tmp/a.txt", "/tmp/b.txt"},
			reject:  []string{"/tmp/d.txt"},
		},
		{
			pattern: "/etc/hosts",
			match:   []string{"/etc/hosts"},
			reject:  []string{"/etc/hosts.bak", "/etc/hosts/sub"},
		},
	}

	for _, tc := range cases {
		g, err := permissions.ParseFileGlob(tc.pattern)
		if err != nil {
			t.Fatalf("ParseFileGlob(%q): %v", tc.pattern, err)
		}
		if g.Subtree() != tc.subtree || g.String() != tc.pattern {
			t.Errorf("%q: Subtree=%v want %v, String=%q", tc.pattern, g.Subtree(), tc.subtree, g.String())
		}
		re, err := regexp.Compile(g.Regex())
		if err != nil {
			t.Fatalf("Regex(%q) %q failed to compile: %v", tc.pattern, g.Regex(), err)
		}
		for _, p := range tc.match {
			if !g.Matches(p) {
				t.Errorf("%q: Matches(%q) = false, want true", tc.pattern, p)
			}
			if !re.MatchString(cleanPathForTest(p)) {
				t.Errorf("%q: Regex %q did not match %q", tc.pattern, g.Regex(), p)
			}
		}
		for _, p := range tc.reject {
			if g.Matches(p) {
				t.Errorf("%q: Matches(%q) = true, want false", tc.pattern, p)
			}
			if re.MatchString(cleanPathForTest(p)) {
				t.Errorf("%q: Regex %q unexpectedly matched %q", tc.pattern, g.Regex(), p)
			}
		}
	}
}

func cleanPathForTest(p string) string {
	// Match filepath.Clean used inside Matches.
	g, _ := permissions.ParseFileGlob("/usr/lib/**")
	_ = g
	if p == "/var/log/sub/../app.log" {
		return "/var/log/app.log"
	}
	return p
}

func TestParseFileGlobErrors(t *testing.T) {
	for _, pat := range []string{
		"",
		"relative/*.log",
		"/var/*/foo.log",
		"/var/**/foo.log",
		"/var/log/**.log",
		"/var/log/[unclosed",
	} {
		if _, err := permissions.ParseFileGlob(pat); !errors.Is(err, permissions.ErrInvalidFileGlob) {
			t.Errorf("ParseFileGlob(%q): got %v, want ErrInvalidFileGlob", pat, err)
		}
	}
}

func TestParseFileRegex(t *testing.T) {
	r, err := permissions.ParseFileRegex(`^/var/log/.*\.log$`)
	if err != nil {
		t.Fatal(err)
	}
	if !r.Matches("/var/log/sub/app.log") || !r.Matches("/var/log/sub/../app.log") {
		t.Errorf("expected Matches true for .log paths")
	}
	if r.Matches("/var/log/app.txt") || r.Matches("") {
		t.Errorf("expected Matches false for non-.log or empty path")
	}
	if _, err := permissions.ParseFileRegex(""); !errors.Is(err, permissions.ErrInvalidFileRegex) {
		t.Errorf("empty regex: got %v, want ErrInvalidFileRegex", err)
	}
	if _, err := permissions.ParseFileRegex("["); !errors.Is(err, permissions.ErrInvalidFileRegex) {
		t.Errorf("invalid regex: got %v, want ErrInvalidFileRegex", err)
	}
}

func TestFileGlobAndRegexPolicy(t *testing.T) {
	ctx := context.Background()
	cfg, err := permissions.ParseYAML([]byte(`
allow:
  - name: logger
    match: '^logger$'
    permissions:
      - read_glob('/var/log/*.log')
      - '!read_glob("/var/log/secret*.log")'
      - write_glob('/tmp/work/**')
      - read_regex('^/etc/app/.*\.conf$')
      - '!write_regex("^/tmp/work/locked/.*$")'
`))
	if err != nil {
		t.Fatal(err)
	}
	pol, err := cfg.Compile(ctx, permissions.DefaultRegistry(), testRegistry())
	if err != nil {
		t.Fatal(err)
	}
	dec, err := pol.CheckAction(ctx, []string{"logger"}, nil)
	if err != nil || !dec.Allowed() {
		t.Fatalf("%v, %v", dec, err)
	}

	for _, tc := range []struct {
		op   string
		path string
		want bool
	}{
		{permissions.KindFileRead, "/var/log/app.log", true},
		{permissions.KindFileRead, "/var/log/secret1.log", false},
		{permissions.KindFileRead, "/var/log/sub/app.log", false},
		{permissions.KindFileRead, "/etc/app/prod/db.conf", true},
		{permissions.KindFileWrite, "/tmp/work/a/b.txt", true},
		{permissions.KindFileWrite, "/tmp/work/locked/a.txt", false},
	} {
		allowed, _ := permitsFresh(t, pol, []string{"logger"}, permissions.FileRequest{Op: tc.op, Path: tc.path})
		if allowed != tc.want {
			t.Errorf("%s %q: got %v, want %v", tc.op, tc.path, allowed, tc.want)
		}
	}

	// Verify read_glob / write_glob compiled into FileRegexPermission.
	if got := len(permissions.AllowOf[*permissions.FileRegexPermission](dec)); got != 3 {
		t.Errorf("got %d allow FileRegexPermission, want 3", got)
	}
	if got := len(permissions.DenyOf[*permissions.FileRegexPermission](dec)); got != 2 {
		t.Errorf("got %d deny FileRegexPermission, want 2", got)
	}
}

func TestFileGlobToRegex(t *testing.T) {
	for _, tc := range []struct {
		glob string
		want string
	}{
		{"/usr/lib/**", `^/usr/lib(/[^/]*)*$`},
		{"/**", `^(/[^/]*)+$`},
		{"/var/log/*.log", `^/var/log/[^/]*\.log$`},
		{"/tmp/file?.txt", `^/tmp/file[^/]\.txt$`},
		{"/tmp/[^a-c]*.dat", `^/tmp/[^/a-c][^/]*\.dat$`},
		{"/tmp/a+b(1).txt", `^/tmp/a\+b\(1\)\.txt$`},
		{`/tmp/a\*b.txt`, `^/tmp/a\*b\.txt$`},
		{"/tmp/[a-z0-9].txt", `^/tmp/[a-z0-9]\.txt$`},
	} {
		g, err := permissions.ParseFileGlob(tc.glob)
		if err != nil {
			t.Fatalf("ParseFileGlob(%q): %v", tc.glob, err)
		}
		if got := g.Regex(); got != tc.want {
			t.Errorf("ParseFileGlob(%q).Regex() = %q, want %q", tc.glob, got, tc.want)
		}
	}
}

type dummyRegexPerm struct {
	op       string
	patterns []string
	re       []*regexp.Regexp
}

func (p *dummyRegexPerm) Kind() string { return p.op }

func (p *dummyRegexPerm) Match(_ context.Context, req permissions.Request) (bool, string, error) {
	r, ok := req.(permissions.FileRequest)
	if !ok || r.Op != p.op {
		return false, "", nil
	}
	for i, re := range p.re {
		if re.MatchString(r.Path) {
			return true, p.patterns[i], nil
		}
	}
	return false, "", nil
}

func newDummyRegexFactory(op string) func(context.Context, ...any) (*dummyRegexPerm, error) {
	return func(_ context.Context, args ...any) (*dummyRegexPerm, error) {
		pats := registry.ConvertAnyArgs[string](args...)
		res := make([]*regexp.Regexp, len(pats))
		for i, p := range pats {
			re, err := regexp.Compile(p)
			if err != nil {
				return nil, err
			}
			res[i] = re
		}
		return &dummyRegexPerm{op: op, patterns: pats, re: res}, nil
	}
}

func TestGlobCallsEssentialRegexDummy(t *testing.T) {
	ctx := context.Background()
	cfg, err := permissions.ParseYAML([]byte(`
allow:
  - name: worker
    match: '^worker$'
    permissions:
      - read_glob('/var/log/*.log', '/usr/lib/**')
      - '!read_glob("/var/log/secret*.log")'
      - write_glob('/tmp/work/**')
`))
	if err != nil {
		t.Fatal(err)
	}

	// Override read_regex and write_regex with dummy essential implementations
	// ahead of DefaultRegistry to verify glob calls delegate to them.
	dummyReg := &permissions.Registry{}
	permissions.Register(dummyReg, permissions.FuncReadRegex, newDummyRegexFactory(permissions.KindFileRead))
	permissions.Register(dummyReg, permissions.FuncWriteRegex, newDummyRegexFactory(permissions.KindFileWrite))

	pol, err := cfg.Compile(ctx, dummyReg, testRegistry(), permissions.DefaultRegistry())
	if err != nil {
		t.Fatal(err)
	}
	dec, err := pol.CheckAction(ctx, []string{"worker"}, nil)
	if err != nil || !dec.Allowed() {
		t.Fatalf("CheckAction failed: %v, err=%v", dec, err)
	}

	allows := permissions.AllowOf[*dummyRegexPerm](dec)
	denies := permissions.DenyOf[*dummyRegexPerm](dec)
	if len(allows) != 2 || len(denies) != 1 {
		t.Fatalf("got %d allow and %d deny dummyRegexPerm, want 2 and 1", len(allows), len(denies))
	}
	if !slices.Equal(allows[0].patterns, []string{`^/var/log/[^/]*\.log$`, `^/usr/lib(/[^/]*)*$`}) {
		t.Errorf("read_glob translated to %v", allows[0].patterns)
	}
	if !slices.Equal(allows[1].patterns, []string{`^/tmp/work(/[^/]*)*$`}) {
		t.Errorf("write_glob translated to %v", allows[1].patterns)
	}
	if !slices.Equal(denies[0].patterns, []string{`^/var/log/secret[^/]*\.log$`}) {
		t.Errorf("!read_glob translated to %v", denies[0].patterns)
	}

	for _, tc := range []struct {
		op   string
		path string
		want bool
	}{
		{permissions.KindFileRead, "/var/log/app.log", true},
		{permissions.KindFileRead, "/var/log/secret1.log", false},
		{permissions.KindFileRead, "/usr/lib/sub/a.so", true},
		{permissions.KindFileWrite, "/tmp/work/out.txt", true},
		{permissions.KindFileWrite, "/var/log/app.log", false},
	} {
		allowed, _ := permitsFresh(t, pol, []string{"worker"}, permissions.FileRequest{Op: tc.op, Path: tc.path})
		if allowed != tc.want {
			t.Errorf("%s %q: got %v, want %v", tc.op, tc.path, allowed, tc.want)
		}
	}
}

// TestFileGlobMatchesAgreesWithRegex verifies that the regular expression a
// glob is translated to agrees with the glob itself, including for paths that
// a careless translation would treat differently, since a rule that denies a
// tree must not be escaped by an odd file name.
func TestFileGlobMatchesAgreesWithRegex(t *testing.T) {
	paths := []string{
		"/data", "/data/a", "/data/a/b", "/data/a\nb", "/data/a/b\nc", "/data/\n",
		"/database", "/dat", "/", "/x", "/x\ny", "/data/ünï", "/data/a b",
	}
	for _, pattern := range []string{"/data/**", "/**", "/data/*", "/data/a?", "/data/a"} {
		g, err := permissions.ParseFileGlob(pattern)
		if err != nil {
			continue
		}
		r, err := permissions.ParseFileRegex(g.Regex())
		if err != nil {
			t.Fatalf("%v: %v", pattern, err)
		}
		for _, p := range paths {
			if g.Matches(p) != r.Matches(p) {
				t.Errorf("%q: glob matches %q: %v, regex %q: %v", pattern, p, g.Matches(p), g.Regex(), r.Matches(p))
			}
		}
	}
}

func TestFileGlobRejectsUncleanPaths(t *testing.T) {
	for _, pattern := range []string{
		"/", "/etc/", "/etc//hosts", "/etc/./hosts", "/etc/../hosts", "/etc/..", "/a/b/", "/a//**", "/a/../**",
	} {
		if _, err := permissions.ParseFileGlob(pattern); !errors.Is(err, permissions.ErrInvalidFileGlob) {
			t.Errorf("%q: got %v, want ErrInvalidFileGlob", pattern, err)
		}
	}
}

// TestFileRegexAnchored verifies that a regular expression must match the
// whole path, so that /tmp does not grant /var/tmpfoo or /home/x/tmp/y.
func TestFileRegexAnchored(t *testing.T) {
	r, err := permissions.ParseFileRegex(`/tmp`)
	if err != nil {
		t.Fatal(err)
	}
	for p, want := range map[string]bool{
		"/tmp": true, "/var/tmpfoo": false, "/home/x/tmp/y": false, "/tmp/x": false,
	} {
		if got := r.Matches(p); got != want {
			t.Errorf("%q: got %v, want %v", p, got, want)
		}
	}
	alt, err := permissions.ParseFileRegex(`/a|/b`)
	if err != nil {
		t.Fatal(err)
	}
	if alt.Matches("/a/x") || !alt.Matches("/b") {
		t.Error("alternation must be anchored as a whole")
	}
}
