// Copyright 2026 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

package permissions_test

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"testing"

	"cloudeng.io/cmdutil/permissions"
	"cloudeng.io/cmdutil/registry"
)

type testMatcher interface {
	permissions.Permission
	matches(req any) bool
}

func testAllows(dec *permissions.Decision, req any) bool {
	for _, p := range dec.Deny() {
		if m, ok := p.(testMatcher); ok && m.matches(req) {
			return false
		}
	}
	for _, p := range dec.Allow() {
		if m, ok := p.(testMatcher); ok && m.matches(req) {
			return true
		}
	}
	return false
}

// filePerm stands in for a platform implementation's filesystem permission:
// it records the kind it was registered under and matches paths against
// compiled FileRegex rules.
type filePerm struct {
	op       string
	patterns []string
	regexes  []permissions.FileRegex
}

func (p *filePerm) Kind() string { return p.op }

func (p *filePerm) Patterns() []string { return slices.Clone(p.patterns) }

func (p *filePerm) Args(args ...string) error {
	if len(args) == 0 {
		return fmt.Errorf("file permission requires at least one regex argument")
	}
	regexes := make([]permissions.FileRegex, len(args))
	for i, s := range args {
		re, err := permissions.ParseFileRegex(s)
		if err != nil {
			return err
		}
		regexes[i] = re
	}
	p.patterns = slices.Clone(args)
	p.regexes = regexes
	return nil
}

func (p *filePerm) matches(req any) bool {
	r, ok := req.(permissions.FileRequest)
	if !ok || r.Op != p.op {
		return false
	}
	for _, re := range p.regexes {
		if re.Matches(r.Path) {
			return true
		}
	}
	return false
}

// sigPerm stands in for a platform's signal permission.
type sigPerm struct {
	target permissions.SignalTarget
}

func (*sigPerm) Kind() string { return permissions.KindSignal }

func (p *sigPerm) Args(args ...string) error {
	if len(args) != 1 {
		return fmt.Errorf("signal requires exactly one target")
	}
	t, err := permissions.ParseSignalTarget(args[0])
	if err != nil {
		return err
	}
	p.target = t
	return nil
}

func (p *sigPerm) matches(req any) bool {
	r, ok := req.(permissions.SignalRequest)
	return ok && p.target.Matches(r)
}

// netPerm stands in for a platform's outbound network permission. The targets
// are parsed and matched by the permissions package, so an implementation has
// only to decide whether it can enforce what they name.
type netPerm struct {
	targets []permissions.NetTarget
}

func (*netPerm) Kind() string { return permissions.KindNetConnect }

func (p *netPerm) Args(args ...string) error {
	targets := make([]permissions.NetTarget, len(args))
	for i, s := range args {
		t, err := permissions.ParseNetTarget(s)
		if err != nil {
			return err
		}
		targets[i] = t
	}
	p.targets = targets
	return nil
}

func (p *netPerm) matches(req any) bool {
	r, ok := req.(permissions.NetRequest)
	if !ok {
		return false
	}
	for _, t := range p.targets {
		if t.Matches(r) {
			return true
		}
	}
	return false
}

// actionPerm stands in for a platform implementation's action permission.
type actionPerm struct {
	patterns []string
	re       []*regexp.Regexp
}

func (*actionPerm) Kind() string { return permissions.KindAction }

func (p *actionPerm) Args(args ...string) error {
	if len(args) == 0 {
		return fmt.Errorf("action requires at least one regex argument")
	}
	re := make([]*regexp.Regexp, len(args))
	for i, s := range args {
		if s == "" {
			return fmt.Errorf("action: empty regex")
		}
		c, err := regexp.Compile(s)
		if err != nil {
			return fmt.Errorf("action: %w", err)
		}
		re[i] = c
	}
	p.patterns = slices.Clone(args)
	p.re = re
	return nil
}

type actionRequest struct {
	Name string
	Argv []string
}

func (p *actionPerm) matches(req any) bool {
	r, ok := req.(actionRequest)
	if !ok {
		return false
	}
	for _, re := range p.re {
		if (r.Name != "" && re.MatchString(r.Name)) ||
			(len(r.Argv) > 0 && re.MatchString(strings.Join(r.Argv, " "))) {
			return true
		}
	}
	return false
}

func newTestActionPerm(_ context.Context, _ ...any) (*actionPerm, error) {
	return &actionPerm{}, nil
}

// testRegistry registers every essential function this package does not
// implement itself, which is what a platform implementation is required to do.
func testRegistry() *permissions.Registry {
	reg := &permissions.Registry{}
	permissions.Register(reg, permissions.FuncAction, newTestActionPerm)
	for _, f := range permissions.FileFuncs() {
		if f.Builtin {
			continue
		}
		op := f.Kind
		permissions.Register(reg, f.Name,
			func(_ context.Context, _ ...any) (*filePerm, error) {
				return &filePerm{op: op}, nil
			})
	}
	permissions.Register(reg, permissions.FuncSignal,
		func(_ context.Context, _ ...any) (*sigPerm, error) {
			return &sigPerm{}, nil
		})
	permissions.Register(reg, permissions.FuncNetConnect,
		func(_ context.Context, _ ...any) (*netPerm, error) {
			return &netPerm{}, nil
		})
	return reg
}

// implemented returns the essential functions testRegistry provides, which is
// every one this package does not provide itself.
func implemented() []permissions.EssentialFunc {
	var out []permissions.EssentialFunc
	for _, f := range permissions.EssentialFuncs {
		if !f.Builtin {
			out = append(out, f)
		}
	}
	return out
}

// TestEssentialFuncs verifies the shape of the table itself, since everything
// else is generated from it: every function belongs to a group, no name is
// listed twice, and the groups are reported in the order they appear.
func TestEssentialFuncs(t *testing.T) {
	seen := map[string]bool{}
	for _, f := range permissions.EssentialFuncs {
		if seen[f.Name] {
			t.Errorf("%v is listed more than once", f.Name)
		}
		seen[f.Name] = true
		if f.Kind == "" || f.Group == "" {
			t.Errorf("%v: got kind %q group %q, want both", f.Name, f.Kind, f.Group)
		}
		if !slices.Contains(permissions.EssentialGroups(), f.Group) {
			t.Errorf("%v: group %v is not reported by EssentialGroups", f.Name, f.Group)
		}
	}

	want := []string{
		permissions.GroupAction, permissions.GroupFile,
		permissions.GroupNet, permissions.GroupSignal,
	}
	if got := permissions.EssentialGroups(); !slices.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}

	// Naming no group is every function, and the groups partition the table.
	if got, want := len(permissions.EssentialFuncsIn()), len(permissions.EssentialFuncs); got != want {
		t.Errorf("got %v functions, want %v", got, want)
	}
	var total int
	for _, g := range permissions.EssentialGroups() {
		in := permissions.EssentialFuncsIn(g)
		if len(in) == 0 {
			t.Errorf("group %v has no functions", g)
		}
		total += len(in)
	}
	if total != len(permissions.EssentialFuncs) {
		t.Errorf("the groups hold %v functions, want %v", total, len(permissions.EssentialFuncs))
	}

	if got, want := permissions.FileFuncs(), permissions.EssentialFuncsIn(permissions.GroupFile); !slices.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

// TestEssentialFuncsInUnknownGroup verifies that a group that does not exist
// is a mistake in the program rather than an empty result, which would silently
// register or refuse nothing.
func TestEssentialFuncsInUnknownGroup(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Error("naming a group that does not exist, want a panic")
		}
	}()
	permissions.EssentialFuncsIn("filesystem")
}

// TestVerifyEssentialFuncs verifies that the contract is checkable: an
// implementation that provides only some of the vocabulary is reported, naming
// the functions it left out.
func TestVerifyEssentialFuncs(t *testing.T) {
	if err := permissions.VerifyEssentialFuncs(permissions.DefaultRegistry(), testRegistry()); err != nil {
		t.Errorf("a registry set providing every function: %v", err)
	}

	// The default registry provides what this package implements and nothing
	// else, so it is missing exactly the platform's share of the vocabulary.
	err := permissions.VerifyEssentialFuncs(permissions.DefaultRegistry())
	if err == nil {
		t.Fatal("the default registry alone, want an error")
	}
	for _, f := range implemented() {
		if !strings.Contains(err.Error(), f.Name) {
			t.Errorf("got %v, want it to name the missing %v", err, f.Name)
		}
	}

	// Without an implementation, VerifyEssentialFuncs reports the missing functions.
	if err := permissions.VerifyEssentialFuncs(testRegistry()); err != nil {
		t.Errorf("testRegistry should provide all essential functions: %v", err)
	}

	partial := &permissions.Registry{}
	permissions.Register(partial, permissions.FuncNetConnect,
		func(context.Context, ...any) (*netPerm, error) {
			return &netPerm{}, nil
		})
	err = permissions.VerifyEssentialFuncs(partial)
	if err == nil {
		t.Fatal("a registry providing one function, want an error")
	}
	if !strings.Contains(err.Error(), permissions.FuncSignal) ||
		strings.Contains(err.Error(), permissions.FuncNetConnect) {
		t.Errorf("got %v, want it to name signal and not net_connect", err)
	}

	// The registries are searched in order, as Config.Compile searches them,
	// so a function missing from one and present in another is provided.
	if err := permissions.VerifyEssentialFuncs(
		partial, permissions.DefaultRegistry(), testRegistry()); err != nil {
		t.Errorf("registries that provide every function between them: %v", err)
	}
}

// TestCompileRequiresEssentialFuncs verifies that a program which does not
// implement the vocabulary is told so the first time it compiles anything,
// rather than at whichever configuration first happens to use it.
func TestCompileRequiresEssentialFuncs(t *testing.T) {
	// A configuration that uses nothing but the built-in functions. The
	// requirement is on the program, so this is refused too.
	const spec = `
allow:
  - match: '^build\b'
    permissions:
      - env_allow('^PATH$')
`
	ctx := context.Background()
	cfg, err := permissions.ParseYAML([]byte(spec))
	if err != nil {
		t.Fatal(err)
	}
	_, err = cfg.Compile(ctx, permissions.DefaultRegistry())
	if !errors.Is(err, permissions.ErrMissingEssentialFuncs) {
		t.Fatalf("got %v, want %v", err, permissions.ErrMissingEssentialFuncs)
	}
	for _, f := range implemented() {
		if !strings.Contains(err.Error(), f.Name) {
			t.Errorf("got %v, want it to name %v", err, f.Name)
		}
	}

	if _, err := cfg.Compile(ctx, permissions.DefaultRegistry(), testRegistry()); err != nil {
		t.Errorf("with an implementation: %v", err)
	}
	// With no registries, a program that enforces only the environment and
	// action functions is assumed.
	if _, err := cfg.Compile(ctx); err != nil {
		t.Errorf("with no registries: %v", err)
	}
}

// TestEssentialKindChecked verifies that an implementation of an essential
// function must report the kind the vocabulary assigns it, since a permission
// of any other kind would never be asked about a request.
func TestEssentialKindChecked(t *testing.T) {
	ctx := context.Background()
	reg := &permissions.Registry{}
	permissions.Register(reg, permissions.FuncReadRegex,
		func(context.Context, ...any) (*filePerm, error) {
			return &filePerm{op: permissions.KindFileWrite}, nil
		})
	cfg, err := permissions.ParseYAML([]byte(
		"allow:\n  - match: ls\n    permissions: [\"read_regex('^/tmp$')\"]\n"))
	if err != nil {
		t.Fatal(err)
	}
	_, err = cfg.Compile(ctx, reg, testRegistry(), permissions.DefaultRegistry())
	if err == nil || !strings.Contains(err.Error(), "must report kind") {
		t.Errorf("got %v, want a kind mismatch", err)
	}
}

// TestDefaultDeny verifies that the initial state of every level is to deny
// everything: nothing is permitted until a rule says so.
func TestDefaultDeny(t *testing.T) {
	ctx := context.Background()
	if dec, err := (&permissions.Policy{}).CheckAction(ctx, []string{"ls"}, []string{"PATH=/bin", "HOME=/h"}); err != nil || dec.Allowed() || len(dec.Env()) != 0 {
		t.Errorf("zero Policy: %v, %v", dec, err)
	}
	if !((*permissions.Decision)(nil)).Expired() || ((*permissions.Decision)(nil)).Allowed() {
		t.Error("nil Decision must be expired and not allowed")
	}
}

// TestDefaultDenyPolicy verifies the same for compiled configurations that
// grant nothing: an empty one, and one that allows a command but no
// permissions.
func TestDefaultDenyPolicy(t *testing.T) {
	ctx := context.Background()
	for _, spec := range []string{
		"{}\n",
		"allow:\n  - match: ls\n    permissions: [\"env_new()\"]\n",
	} {
		cfg, err := permissions.ParseYAML([]byte(spec))
		if err != nil {
			t.Fatal(err)
		}
		pol, err := cfg.Compile(ctx)
		if err != nil {
			t.Fatal(err)
		}
		dec, err := pol.CheckAction(ctx, []string{"rm", "-rf", "/"}, []string{"PATH=/bin"})
		if err != nil || dec.Allowed() {
			t.Errorf("%q: unlisted command allowed: %v, %v", spec, dec, err)
		}
		dec, err = pol.CheckAction(ctx, []string{"ls"}, []string{"PATH=/bin"})
		if err != nil || len(dec.Env()) != 0 {
			t.Errorf("%q: environment not empty: %v, %v", spec, dec, err)
		}
		if len(dec.Allow()) != 0 || len(dec.Deny()) != 0 {
			t.Errorf("%q: permissions not empty: %v", spec, dec)
		}
	}
}

// TestUnsupportedFuncs verifies the way out for a program that has no means of
// enforcing part of the vocabulary: it provides those functions as refusals, so
// a configuration that uses one is told that this program cannot carry out the
// rule rather than that the rule was misspelled.
func TestUnsupportedFuncs(t *testing.T) {
	ctx := context.Background()
	refusing := permissions.UnsupportedFuncs()

	const envOnly = `
allow:
  - match: '^build\b'
    permissions:
      - env_allow('^PATH$')
`
	cfg, err := permissions.ParseYAML([]byte(envOnly))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := cfg.Compile(ctx, permissions.DefaultRegistry(), refusing); err != nil {
		t.Errorf("a configuration using only the built-in functions: %v", err)
	}

	for _, tc := range []struct {
		name string
		expr string
		fn   string
	}{
		{"signal", `signal(self)`, permissions.FuncSignal},
		{"network", `net_connect('127.0.0.1:8080')`, permissions.FuncNetConnect},
	} {
		cfg, err := permissions.ParseYAML([]byte(`
allow:
  - match: '^build\b'
    permissions:
      - ` + tc.expr + `
`))
		if err != nil {
			t.Fatal(err)
		}
		_, err = cfg.Compile(ctx, permissions.DefaultRegistry(), refusing)
		if !errors.Is(err, permissions.ErrFuncUnsupported) {
			t.Fatalf("%v: got %v, want %v", tc.name, err, permissions.ErrFuncUnsupported)
		}
		if !strings.Contains(err.Error(), tc.fn) {
			t.Errorf("%v: got %v, want it to name %v", tc.name, err, tc.fn)
		}

		// An implementation searched before the refusals is the one that is
		// used, since registries are searched in order.
		if _, err := cfg.Compile(ctx, testRegistry(),
			permissions.DefaultRegistry(), refusing); err != nil {
			t.Errorf("%v: an implementation ahead of the refusals: %v", tc.name, err)
		}
	}
}

// TestUnsupportedFuncsByGroup verifies that a program implementing one group
// and not another declines only what it cannot do, which is what keeps the
// refusal informative.
func TestUnsupportedFuncsByGroup(t *testing.T) {
	ctx := context.Background()
	fileReg := &permissions.Registry{}
	for _, f := range permissions.FileFuncs() {
		op := f.Kind
		permissions.Register(fileReg, f.Name,
			func(_ context.Context, args ...any) (*filePerm, error) {
				patterns := registry.ConvertAnyArgs[string](args...)
				regexes := make([]permissions.FileRegex, len(patterns))
				for i, s := range patterns {
					re, err := permissions.ParseFileRegex(s)
					if err != nil {
						return nil, err
					}
					regexes[i] = re
				}
				return &filePerm{op: op, patterns: patterns, regexes: regexes}, nil
			})
	}
	regs := []*permissions.Registry{
		permissions.DefaultRegistry(),
		fileReg,
		permissions.UnsupportedFuncs(permissions.GroupAction, permissions.GroupNet, permissions.GroupSignal),
	}

	for _, tc := range []struct {
		name string
		expr string
		want error
	}{
		{"what it implements", `read_glob('/usr/lib/**')`, nil},
		{"what it declines", `net_connect('127.0.0.1:8080')`, permissions.ErrFuncUnsupported},
		{"what else it declines", `signal(self)`, permissions.ErrFuncUnsupported},
	} {
		cfg, err := permissions.ParseYAML([]byte(`
allow:
  - match: '^build\b'
    permissions:
      - ` + tc.expr + `
`))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := cfg.Compile(ctx, regs...); !errors.Is(err, tc.want) {
			t.Errorf("%v: got %v, want %v", tc.name, err, tc.want)
		}
	}
}

// TestFileOps verifies that the three kinds are distinct and in a stable
// order, since they appear in configurations and in diagnostics.
func TestFileOps(t *testing.T) {
	want := []string{permissions.KindFileRead, permissions.KindFileWrite, permissions.KindFileExec}
	if got := permissions.FileOps(); !slices.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

// TestFileRequestKind verifies that a request is evaluated only against
// permissions governing the same kind of access, which is what keeps a rule
// about reading from answering a question about writing.
func TestFileRequestKind(t *testing.T) {
	const spec = `
allow:
  - name: build
    match: '^build\b'
    permissions:
      - read_glob('/usr/lib/**')
      - write_glob('/tmp/out')
      - net_connect('127.0.0.1:8080')
`
	ctx := context.Background()
	cfg, err := permissions.ParseYAML([]byte(spec))
	if err != nil {
		t.Fatal(err)
	}
	pol, err := cfg.Compile(ctx, permissions.DefaultRegistry(), testRegistry())
	if err != nil {
		t.Fatal(err)
	}
	dec, err := pol.CheckAction(ctx, []string{"build"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !dec.Allowed() {
		t.Fatalf("action not allowed: %v", dec.Reason())
	}

	for _, tc := range []struct {
		name string
		req  any
		want bool
	}{
		{"a read inside the readable tree",
			permissions.FileRequest{Op: permissions.KindFileRead, Path: "/usr/lib/libc.dylib"}, true},
		{"a write to the writable file",
			permissions.FileRequest{Op: permissions.KindFileWrite, Path: "/tmp/out"}, true},
		// The readable tree says nothing about writing, and the writable file
		// says nothing about reading: each kind is answered on its own.
		{"a write inside the readable tree",
			permissions.FileRequest{Op: permissions.KindFileWrite, Path: "/usr/lib/libc.dylib"}, false},
		{"a read of the writable file",
			permissions.FileRequest{Op: permissions.KindFileRead, Path: "/tmp/out"}, false},
		{"executing something in the readable tree",
			permissions.FileRequest{Op: permissions.KindFileExec, Path: "/usr/lib/libc.dylib"}, false},
		// write_glob('/tmp/out') names one path, so nothing below it is covered.
		{"a write below the writable file",
			permissions.FileRequest{Op: permissions.KindFileWrite, Path: "/tmp/out/deeper"}, false},
		// The network is a dimension of its own, and a path is not a host.
		{"the permitted connection",
			permissions.NetRequest{Network: "tcp", Host: "127.0.0.1", Port: 8080}, true},
		{"the same port on another host",
			permissions.NetRequest{Network: "tcp", Host: "10.0.0.1", Port: 8080}, false},
		{"another port on the permitted host",
			permissions.NetRequest{Network: "tcp", Host: "127.0.0.1", Port: 8081}, false},
	} {
		allowed, _ := permitsFresh(t, pol, []string{"build"}, tc.req)
		if allowed != tc.want {
			t.Errorf("%v: got %v, want %v", tc.name, allowed, tc.want)
		}
	}
}

// TestFileFuncsWithheld verifies that the ! form reaches an implementation as
// a deny rule, so that withholding a path is expressible in the same
// vocabulary as granting one.
func TestFileFuncsWithheld(t *testing.T) {
	const spec = `
allow:
  - match: '^build\b'
    permissions:
      - read_glob('/Users/me/**')
      - '!read_glob("/Users/me/.ssh/**")'
`
	ctx := context.Background()
	cfg, err := permissions.ParseYAML([]byte(spec))
	if err != nil {
		t.Fatal(err)
	}
	pol, err := cfg.Compile(ctx, permissions.DefaultRegistry(), testRegistry())
	if err != nil {
		t.Fatal(err)
	}
	dec, err := pol.CheckAction(ctx, []string{"build"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := len(permissions.AllowOf[*filePerm](dec)), 1; got != want {
		t.Errorf("granted permissions: got %v, want %v", got, want)
	}
	withheld := permissions.DenyOf[*filePerm](dec)
	if got, want := len(withheld), 1; got != want {
		t.Fatalf("withheld permissions: got %v, want %v", got, want)
	}
	if got, want := withheld[0].Patterns(), []string{`^/Users/me/\.ssh(/[^/]*)*$`}; !slices.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}

	// A deny match is answered before any allow, so the withheld path is
	// denied although the granted tree contains it.
	for _, tc := range []struct {
		path string
		want bool
	}{
		{"/Users/me/src/main.go", true},
		{"/Users/me/.ssh/id_ed25519", false},
	} {
		allowed, reason := permitsFresh(t, pol, []string{"build"}, permissions.FileRequest{Op: permissions.KindFileRead, Path: tc.path})
		if allowed != tc.want {
			t.Errorf("reading %v: got %v (%v), want %v", tc.path, allowed, reason, tc.want)
		}
	}
}

func assertPanics(t *testing.T, name string, fn func()) {
	t.Helper()
	defer func() {
		if recover() == nil {
			t.Errorf("%s: expected panic, got none", name)
		}
	}()
	fn()
}

func TestReservedFuncs(t *testing.T) {
	reserved := []string{
		"use",
		"allow",
		"deny",
		permissions.FuncNetACL,
		permissions.FuncEnvNew,
		permissions.FuncEnvAllow,
		permissions.FuncEnvRemove,
		permissions.FuncEnvSet,
		permissions.FuncEnvFile,
	}
	for _, name := range reserved {
		assertPanics(t, "Register("+name+")", func() {
			reg := &permissions.Registry{}
			permissions.Register(reg, name, func(context.Context, ...any) (*actionPerm, error) {
				return &actionPerm{}, nil
			})
		})
		assertPanics(t, "RegistryOf("+name+")", func() {
			typed := &registry.T[*actionPerm]{}
			typed.Register(name, func(context.Context, ...any) (*actionPerm, error) {
				return &actionPerm{}, nil
			})
			permissions.RegistryOf(typed)
		})
	}

	// Even if a caller bypasses permissions.Register via Registry.Register
	// directly, Config.Compile handles env_* directly and ignores the registry.
	evil := &permissions.Registry{}
	for _, name := range reserved {
		evil.Register(name, func(context.Context, ...any) (permissions.Permission, error) {
			return nil, fmt.Errorf("override %s should never run", name)
		})
	}
	cfg, err := permissions.ParseYAML([]byte(`
allow:
  - match: '^ls$'
    permissions:
      - env_new()
      - env_allow('^PATH$')
      - env_rm('^AWS_.*$')
      - env_set('MODE=safe')
`))
	if err != nil {
		t.Fatal(err)
	}
	pol, err := cfg.Compile(t.Context(), evil, permissions.DefaultRegistry(), permissions.UnsupportedFuncs())
	if err != nil {
		t.Fatalf("Compile with bypassed Registry.Register failed: %v", err)
	}
	dec, err := pol.CheckAction(t.Context(), []string{"ls"}, []string{"PATH=/bin", "AWS_SECRET=x", "OTHER=ignored"})
	if err != nil || !dec.Allowed() {
		t.Fatalf("CheckAction failed: %v, %v", dec, err)
	}
	if got := dec.Env(); !slices.Equal(got, []string{"MODE=safe", "PATH=/bin"}) {
		t.Errorf("got Env %v, want [MODE=safe PATH=/bin]", got)
	}
}
