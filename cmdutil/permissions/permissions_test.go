// Copyright 2026 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

package permissions_test

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"cloudeng.io/cmdutil/cmdjson"
	"cloudeng.io/cmdutil/cmdyaml"
	"cloudeng.io/cmdutil/permissions"
	"cloudeng.io/cmdutil/registry"
)

// compile compiles cfg with the built-in vocabulary and a refusal for the
// essential functions this package does not implement itself, which
// Config.Compile requires a program to provide one way or the other. The tests
// here are about actions, matching and environments, so refusing them is the
// honest choice; TestFileRequestKind and the tests beside it use an
// implementation instead.
func compile(ctx context.Context, cfg *permissions.Config, regs ...*permissions.Registry) (*permissions.Policy, error) {
	actionReg := &permissions.Registry{}
	permissions.Register(actionReg, permissions.FuncAction, newTestActionPerm)
	regs = append(regs, permissions.DefaultRegistry(), actionReg, permissions.UnsupportedFuncs())
	return cfg.Compile(ctx, regs...)
}

const testYAML = `
permissions:
  go-env:
    - env_new()
    - env_allow('^GO.*$', '^PATH$')
    - env_rm('^AWS_.*$', '.*TOKEN.*')
  git-runner:
    - use('go-env')
    - action('^git\s+(status|diff|log)(\s+.*)?$')
    - '!action("^git\\s+push\\b")'

deny:
  - match: '^rm\s+-rf\b'
  - name: no-push
    match: '^git\s+push\b'
allow:
  - name: inspect
    match: '^mytool\s+inspect(\s+.*)?$'
    permissions:
      - use('go-env', 'git-runner')
      - env_allow('^MYTOOL_DEBUG$')
      - env_rm('^SSH_AUTH_SOCK$')
      - env_set('MYTOOL_MODE=sandboxed')
  - match:
      program: '^ls$'
      args: ['^-la$']
    permissions:
      - use('go-env')
`

func TestYAMLAndJSONRoundTrip(t *testing.T) {
	cfg, err := permissions.ParseYAML([]byte(testYAML))
	if err != nil {
		t.Fatalf("ParseYAML failed: %v", err)
	}

	var jsonBuf bytes.Buffer
	if err := cfg.WriteJSON(&jsonBuf); err != nil {
		t.Fatalf("WriteJSON failed: %v", err)
	}
	fromJSON, err := permissions.ParseJSON(jsonBuf.Bytes())
	if err != nil {
		t.Fatalf("ParseJSON failed: %v\njson:\n%s", err, jsonBuf.String())
	}

	var yamlBuf bytes.Buffer
	if err := fromJSON.WriteYAML(&yamlBuf); err != nil {
		t.Fatalf("WriteYAML failed: %v", err)
	}
	roundTripped, err := permissions.ParseYAML(yamlBuf.Bytes())
	if err != nil {
		t.Fatalf("ParseYAML round-trip failed: %v\nyaml:\n%s", err, yamlBuf.String())
	}
	if _, err := compile(t.Context(), roundTripped); err != nil {
		t.Fatalf("Compile after round-trip failed: %v", err)
	}

	// File-based YAML parsing.
	dir := t.TempDir()
	path := filepath.Join(dir, "policy.yaml")
	if err := os.WriteFile(path, []byte(testYAML), 0o600); err != nil {
		t.Fatal(err)
	}
	fromFile, err := permissions.ParseYAMLFiles(t.Context(), []string{path})
	if err != nil {
		t.Fatalf("ParseYAMLFiles failed: %v", err)
	}
	if _, err := compile(t.Context(), fromFile); err != nil {
		t.Fatalf("Compile fromFile failed: %v", err)
	}
}

func TestStrictParsingErrors(t *testing.T) {
	if _, err := permissions.ParseYAML([]byte("unknown_field: true\n")); err == nil {
		t.Fatal("expected error for unknown YAML field")
	}
	if _, err := permissions.ParseYAML([]byte("allow:\n  - match:\n      program: '^ls$'\n      unknown: 1\n")); err == nil {
		t.Fatal("expected error for unknown YAML field in match")
	}
	if _, err := permissions.ParseJSON([]byte(`{"unknown_field": true}`)); err == nil {
		t.Fatal("expected error for unknown JSON field")
	}
	if _, err := permissions.ParseJSON([]byte(`{}` + `{"extra": 1}`)); err == nil {
		t.Fatal("expected error for trailing JSON data")
	}
}

func TestYAMLAnchorInActionMatch(t *testing.T) {
	const spec = `
vars:
  prog: &prog '^mytool$'
allow:
  - name: anchored
    match:
      program: *prog
      args: ['^status$']
`
	cfg, err := permissions.ParseYAML([]byte(spec), cmdyaml.WithYAMLVariables("vars"))
	if err != nil {
		t.Fatalf("ParseYAML with anchor failed: %v", err)
	}
	pol, err := compile(t.Context(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	if dec, err := pol.CheckAction(t.Context(), []string{"mytool", "status"}, nil); err != nil || !dec.Allowed() {
		t.Errorf("expected anchored match allowed: %v, err=%v", dec, err)
	}
}

func mustCompileTestPolicy(t *testing.T) *permissions.Policy {
	t.Helper()
	cfg, err := permissions.ParseYAML([]byte(testYAML))
	if err != nil {
		t.Fatal(err)
	}
	pol, err := compile(t.Context(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	return pol
}

func TestPolicyCheckActionAndEnv(t *testing.T) {
	ctx := t.Context()
	pol := mustCompileTestPolicy(t)

	hostEnv := []string{
		"PATH=/usr/bin",
		"GOPATH=/go",
		"AWS_SECRET=xyz",
		"GITHUB_TOKEN=abc",
		"SSH_AUTH_SOCK=/tmp/agent.sock",
		"MYTOOL_DEBUG=1",
		"UNRELATED=ignored",
	}

	// Denied by actions.deny; returned already expired.
	dec, err := pol.CheckAction(ctx, []string{"rm", "-rf", "/"}, hostEnv)
	if err != nil || dec.Allowed() || !dec.Expired() {
		t.Fatalf("unexpected rm -rf decision: %v, err=%v", dec, err)
	}

	// Denied by default when no allow matches; returned already expired.
	dec, err = pol.CheckAction(ctx, []string{"ls", "/tmp"}, hostEnv)
	if err != nil || dec.Allowed() || !dec.Expired() {
		t.Fatalf("expected unmatched ls /tmp to be denied and expired: %v, err=%v", dec, err)
	}

	// Allowed by structured {program, args} matcher (anonymous action).
	dec, err = pol.CheckAction(ctx, []string{"ls", "-la"}, hostEnv)
	if err != nil || !dec.Allowed() || dec.Action() != "program: '^ls$'\nargs: ['^-la$']" {
		t.Fatalf("expected anonymous ls -la to be allowed, got %v, err=%v", dec, err)
	}

	// Allowed by inspect action.
	argv := []string{"mytool", "inspect", "/workspace"}
	dec, err = pol.CheckAction(ctx, argv, hostEnv)
	if err != nil || !dec.Allowed() || dec.Action() != "inspect" || !slices.Equal(dec.Argv(), argv) {
		t.Fatalf("unexpected inspect decision: %v, err=%v", dec, err)
	}

	wantEnv := []string{
		"GOPATH=/go",
		"MYTOOL_DEBUG=1",
		"MYTOOL_MODE=sandboxed",
		"PATH=/usr/bin",
	}
	if !slices.Equal(dec.Env(), wantEnv) {
		t.Errorf("got Env %v, want %v", dec.Env(), wantEnv)
	}
}

// permitsFresh evaluates req against a new Decision for argv, since a Decision's
// Allow/Deny are single-use.
func permitsFresh(t *testing.T, pol *permissions.Policy, argv []string, req any) (bool, string) {
	t.Helper()
	dec, err := pol.CheckAction(t.Context(), argv, nil)
	if err != nil {
		t.Fatal(err)
	}
	return testAllows(dec, req), ""
}

func TestPolicyCheckPermissions(t *testing.T) {
	ctx := t.Context()
	pol := mustCompileTestPolicy(t)
	dec, err := pol.CheckAction(ctx, []string{"mytool", "inspect", "/workspace"}, nil)
	if err != nil || !dec.Allowed() {
		t.Fatalf("CheckAction failed: %v, err=%v", dec, err)
	}

	for _, tc := range []struct {
		req  actionRequest
		want bool
	}{
		{actionRequest{Argv: []string{"git", "status"}}, true},
		{actionRequest{Argv: []string{"git", "push", "origin"}}, false},
		{actionRequest{Argv: []string{"curl", "https://example.com"}}, false},
	} {
		allowed, _ := permitsFresh(t, pol, []string{"mytool", "inspect", "/workspace"}, tc.req)
		if allowed != tc.want {
			t.Errorf("testAllows(%#v) = %v, want %v", tc.req, allowed, tc.want)
		}
	}

	actionAllows := permissions.AllowOf[*actionPerm](dec)
	actionDenies := permissions.DenyOf[*actionPerm](dec)
	if len(actionAllows) != 1 || len(actionDenies) != 1 {
		t.Errorf("got %d allow and %d deny action permissions, want 1 each", len(actionAllows), len(actionDenies))
	}
}

// Custom extension permission + OS-backend interface demonstration.
type networkRequest struct{ HostPort string }

type seatbeltRule interface {
	permissions.Permission
	SeatbeltRules(deny bool) []string
}

type networkPerm struct {
	patterns []string
	re       []*regexp.Regexp
}

func (n *networkPerm) Kind() string { return "network" }

func (n *networkPerm) Args(args ...string) error {
	re := make([]*regexp.Regexp, len(args))
	for i, p := range args {
		c, err := regexp.Compile(p)
		if err != nil {
			return err
		}
		re[i] = c
	}
	n.patterns = slices.Clone(args)
	n.re = re
	return nil
}

func (n *networkPerm) matches(req any) bool {
	nr, ok := req.(networkRequest)
	if !ok {
		return false
	}
	for _, r := range n.re {
		if r.MatchString(nr.HostPort) {
			return true
		}
	}
	return false
}

func (n *networkPerm) SeatbeltRules(deny bool) []string {
	op := "allow"
	if deny {
		op = "deny"
	}
	out := make([]string, len(n.patterns))
	for i, p := range n.patterns {
		out[i] = "(" + op + " network-outbound " + p + ")"
	}
	return out
}

func newNetworkPerm(_ context.Context, _ ...any) (*networkPerm, error) {
	return &networkPerm{}, nil
}

func TestCustomExtensionAndTypedRegistries(t *testing.T) {
	const extYAML = `
allow:
  - name: fetch
    match: '^fetch\b'
    permissions:
      - env_allow('^PATH$')
      - network('^api\.github\.com:443$')
      - '!network("^169\\.254\\.")'
`
	cfg, err := permissions.ParseYAML([]byte(extYAML))
	if err != nil {
		t.Fatal(err)
	}

	// Register concrete *networkPerm into a typed registry and adapt it with RegistryOf.
	extReg := &registry.T[seatbeltRule]{}
	extReg.Register("network", func(ctx context.Context, args ...any) (seatbeltRule, error) {
		return newNetworkPerm(ctx, args...)
	})

	// Also verify direct permissions.Register with concrete *networkPerm.
	directReg := &permissions.Registry{}
	permissions.Register(directReg, "network", newNetworkPerm)

	for _, regs := range [][]*permissions.Registry{
		{permissions.DefaultRegistry(), permissions.RegistryOf(extReg)},
		{permissions.DefaultRegistry(), directReg},
	} {
		pol, err := compile(t.Context(), cfg, regs...)
		if err != nil {
			t.Fatal(err)
		}
		if !func() bool {
			ok, _ := permitsFresh(t, pol, []string{"fetch"}, networkRequest{HostPort: "api.github.com:443"})
			return ok
		}() {
			t.Error("expected api.github.com:443 allowed")
		}
		if func() bool {
			ok, _ := permitsFresh(t, pol, []string{"fetch"}, networkRequest{HostPort: "169.254.169.254:80"})
			return ok
		}() {
			t.Error("expected metadata IP denied")
		}
		dec, err := pol.CheckAction(t.Context(), []string{"fetch"}, nil)
		if err != nil || !dec.Allowed() {
			t.Fatalf("CheckAction failed: %v, err=%v", dec, err)
		}

		var rules []string
		for _, p := range permissions.AllowOf[seatbeltRule](dec) {
			rules = append(rules, p.SeatbeltRules(false)...)
		}
		for _, p := range permissions.DenyOf[seatbeltRule](dec) {
			rules = append(rules, p.SeatbeltRules(true)...)
		}
		wantRules := []string{
			`(allow network-outbound ^api\.github\.com:443$)`,
			`(deny network-outbound ^169\.254\.)`,
		}
		if !slices.Equal(rules, wantRules) {
			t.Errorf("got seatbelt rules %v, want %v", rules, wantRules)
		}
	}
}

func TestCompileErrors(t *testing.T) {
	for _, spec := range []string{
		`
permissions:
  a: ["use('b')"]
  b: ["use('a')"]
`,
		`
allow:
  - match: '^a$'
    permissions: ["use('missing')"]
`,
		`
allow:
  - match: '^a$'
    permissions: ["unknown_fn('x')"]
`,
		`
allow:
  - match: '^a$'
    permissions: ["action('unterminated)"]
`,
		`
allow:
  - name: dup
    match: '^a$'
  - name: dup
    match: '^b$'
`,
	} {
		cfg, err := permissions.ParseYAML([]byte(spec))
		if err != nil {
			t.Fatalf("ParseYAML unexpected error: %v\nspec:\n%s", err, spec)
		}
		if _, err := compile(t.Context(), cfg); err == nil {
			t.Errorf("expected Compile error for spec:\n%s", spec)
		}
	}
}

func TestEnvFilePermissionAndYAMLParser(t *testing.T) {
	dir := t.TempDir()
	env1 := filepath.Join(dir, "base.env")
	env2 := filepath.Join(dir, "override.env")
	if err := os.WriteFile(env1, []byte("WORKSPACE=/repo\nMODE=dev\nSHARED=from1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(env2, []byte("SHARED=from2\nEXTRA=ok\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	spec := "allow:\n  - name: build\n    match: '^make(\\s+.*)?$'\n    permissions:\n" +
		"      - action('^go\\s+test(\\s+${WORKSPACE})?$')\n" +
		"      - env_new()\n" +
		"      - env_allow('^PATH$')\n" +
		"      - env_file('" + env1 + "', '" + env2 + "')\n" +
		"      - env_set('MODE=override')\n"

	mapping, err := cmdyaml.ExpandMappingFromEnvFiles(env1, env2)
	if err != nil {
		t.Fatalf("ExpandMappingFromEnvFiles failed: %v", err)
	}
	cfg, err := permissions.ParseYAML([]byte(spec), cmdyaml.WithExpandMapping(mapping))
	if err != nil {
		t.Fatalf("ParseYAML failed: %v", err)
	}
	pol, err := compile(t.Context(), cfg)
	if err != nil {
		t.Fatalf("Compile failed: %v", err)
	}

	dec, err := pol.CheckAction(t.Context(), []string{"make", "test"}, []string{"PATH=/usr/bin", "IGNORED=1"})
	if err != nil || !dec.Allowed() {
		t.Fatalf("CheckAction failed: %v, err=%v", dec, err)
	}
	wantEnv := []string{
		"EXTRA=ok",
		"MODE=override",
		"PATH=/usr/bin",
		"SHARED=from2",
		"WORKSPACE=/repo",
	}
	if !slices.Equal(dec.Env(), wantEnv) {
		t.Errorf("got Env %v, want %v", dec.Env(), wantEnv)
	}

	if !testAllows(dec, actionRequest{Argv: []string{"go", "test", "/repo"}}) {
		t.Error("expected expanded WORKSPACE action allowed")
	}
	if _, err := cmdyaml.ExpandMappingFromEnvFiles(filepath.Join(dir, "missing.env")); err == nil {
		t.Fatal("expected error for missing .env file")
	}
}

func TestYAMLParserWithExpandMapping(t *testing.T) {
	// Direct mapping function without a .env file.
	mapCfg, err := permissions.ParseYAML(
		[]byte("allow:\n  - match: '^cat\\b'\n    permissions:\n        - action('^echo\\s+${ROOT}$')\n"),
		cmdyaml.WithExpandMapping(func(k string) string {
			if k == "ROOT" {
				return "/srv/app"
			}
			return ""
		}),
	)
	if err != nil {
		t.Fatal(err)
	}
	mapPol, err := compile(t.Context(), mapCfg)
	if err != nil {
		t.Fatal(err)
	}
	mapDec, err := mapPol.CheckAction(t.Context(), []string{"cat", "/srv/app/x"}, nil)
	if err != nil || !mapDec.Allowed() {
		t.Fatalf("CheckAction failed: %v, err=%v", mapDec, err)
	}
	if !testAllows(mapDec, actionRequest{Argv: []string{"echo", "/srv/app"}}) {
		t.Error("expected /srv/app allowed via WithExpandMapping")
	}

	// JSON variable expansion via cmdjson.WithExpandMapping.
	jsonCfg, err := permissions.ParseJSON(
		[]byte(`{"allow":[{"match":"^cat\\b","permissions":["action('^echo\\s+${ROOT}$')"]}]}`),
		cmdjson.WithExpandMapping(func(k string) string {
			if k == "ROOT" {
				return "/srv/json"
			}
			return ""
		}),
	)
	if err != nil {
		t.Fatal(err)
	}
	jsonPol, err := compile(t.Context(), jsonCfg)
	if err != nil {
		t.Fatal(err)
	}
	jsonDec, err := jsonPol.CheckAction(t.Context(), []string{"cat", "/srv/json/x"}, nil)
	if err != nil || !jsonDec.Allowed() {
		t.Fatalf("JSON CheckAction failed: %v, err=%v", jsonDec, err)
	}
	if !testAllows(jsonDec, actionRequest{Argv: []string{"echo", "/srv/json"}}) {
		t.Error("expected /srv/json allowed via cmdjson.WithExpandMapping")
	}
}

func TestActionMatchEmptyVsOmittedArgs(t *testing.T) {
	const spec = `
allow:
  - name: no-args
    match:
      program: '^tool$'
      args: []
  - name: any-args
    match:
      program: '^anytool$'
`
	cfg, err := permissions.ParseYAML([]byte(spec))
	if err != nil {
		t.Fatal(err)
	}

	// Round-trip through JSON and YAML must preserve empty args vs omitted args.
	var jsonBuf bytes.Buffer
	if err := cfg.WriteJSON(&jsonBuf); err != nil {
		t.Fatal(err)
	}
	fromJSON, err := permissions.ParseJSON(jsonBuf.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	var yamlBuf bytes.Buffer
	if err := fromJSON.WriteYAML(&yamlBuf); err != nil {
		t.Fatal(err)
	}
	roundTripped, err := permissions.ParseYAML(yamlBuf.Bytes())
	if err != nil {
		t.Fatal(err)
	}

	pol, err := compile(t.Context(), roundTripped)
	if err != nil {
		t.Fatal(err)
	}

	// Explicit args: [] allows zero arguments and rejects any argument.
	if dec, err := pol.CheckAction(t.Context(), []string{"tool"}, nil); err != nil || !dec.Allowed() {
		t.Errorf("expected tool with 0 args allowed: %v, err=%v", dec, err)
	}
	if dec, err := pol.CheckAction(t.Context(), []string{"tool", "--dangerous"}, nil); err != nil || dec.Allowed() {
		t.Errorf("expected tool --dangerous denied when args: []: %v, err=%v", dec, err)
	}

	// Omitted args allows zero or arbitrary arguments.
	for _, argv := range [][]string{{"anytool"}, {"anytool", "--flag", "val"}} {
		if dec, err := pol.CheckAction(t.Context(), argv, nil); err != nil || !dec.Allowed() {
			t.Errorf("expected %v allowed when args omitted: %v, err=%v", argv, dec, err)
		}
	}
}

func TestStructuredMatchAnchored(t *testing.T) {
	ctx := context.Background()
	cfg, err := permissions.ParseYAML([]byte(`
allow:
  - name: git
    match: {program: git, args: [status]}
`))
	if err != nil {
		t.Fatal(err)
	}
	p, err := compile(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	for argv, want := range map[string]bool{
		"git status":          true,
		"/usr/bin/git status": false,
		"digit status":        false,
		"git status-all":      false,
		"git status extra":    false,
	} {
		dec, err := p.CheckAction(ctx, strings.Fields(argv), nil)
		if err != nil || dec.Allowed() != want {
			t.Errorf("%q: got %v, want %v, err=%v", argv, dec.Allowed(), want, err)
		}
	}
}

func TestCompileRejectsIneffectiveConfig(t *testing.T) {
	ctx := context.Background()
	for _, tc := range []struct{ name, spec, msg string }{
		{"empty regex", "allow:\n  - match: ls\n    permissions: [\"env_allow('')\"]\n", "action[0] (ls): \"env_allow('')\": env_allow: empty regex"},
		{"negated env_set", "allow:\n  - match: ls\n    permissions: [\"!env_set('A=1')\"]\n", "action[0] (ls): cannot negate"},
	} {
		cfg, err := permissions.ParseYAML([]byte(tc.spec))
		if err != nil {
			t.Fatalf("%v: %v", tc.name, err)
		}
		_, err = compile(ctx, cfg)
		if err == nil || !strings.Contains(err.Error(), tc.msg) {
			t.Errorf("%v: got %v, want error containing %q", tc.name, err, tc.msg)
		}
	}
}

func TestUnnamedDenyReason(t *testing.T) {
	ctx := context.Background()
	cfg, err := permissions.ParseYAML([]byte("deny:\n  - match: '^rm'\n"))
	if err != nil {
		t.Fatal(err)
	}
	p, err := compile(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	dec, err := p.CheckAction(ctx, []string{"rm", "x"}, nil)
	if err != nil || dec.Allowed() || dec.Action() != "^rm" || dec.Reason() != `denied by action "^rm"` {
		t.Errorf("unexpected: %v, %v", dec, err)
	}
}

func TestEnvOps(t *testing.T) {
	ctx := t.Context()
	host := []string{"PATH=/bin", "HOME=/home/u", "AWS_SECRET=s"}

	// Without env_new(), the action starts with host and applies env_rm/env_set in order.
	cfg, err := permissions.ParseYAML([]byte(`
allow:
  - match: '^keep$'
    permissions:
      - env_rm('^AWS_')
      - env_set('MODE=keep')
  - match: '^reset$'
    permissions:
      - env_set('BEFORE=gone')
      - env_new()
      - env_allow('^PATH$')
      - env_set('AFTER=ok')
`))
	if err != nil {
		t.Fatal(err)
	}
	pol, err := compile(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}

	dec, err := pol.CheckAction(ctx, []string{"keep"}, host)
	if err != nil || !dec.Allowed() {
		t.Fatalf("keep failed: %v, %v", dec, err)
	}
	if got, want := dec.Env(), []string{"HOME=/home/u", "MODE=keep", "PATH=/bin"}; !slices.Equal(got, want) {
		t.Errorf("keep Env = %v, want %v", got, want)
	}

	dec, err = pol.CheckAction(ctx, []string{"reset"}, host)
	if err != nil || !dec.Allowed() {
		t.Fatalf("reset failed: %v, %v", dec, err)
	}
	if got, want := dec.Env(), []string{"AFTER=ok", "PATH=/bin"}; !slices.Equal(got, want) {
		t.Errorf("reset Env = %v, want %v", got, want)
	}
}

func assertFileCheck(t *testing.T, pol *permissions.Policy, cmd []string, op, path string, want bool) {
	t.Helper()
	allowed, _ := permitsFresh(t, pol, cmd, permissions.FileRequest{Op: op, Path: path})
	if allowed != want {
		t.Errorf("FileRequest(%s, %q) = %v, want %v", op, path, allowed, want)
	}
}

func TestConfigProgrammaticExtend(t *testing.T) {
	base, err := permissions.ParseYAML([]byte(`
allow:
  - name: ls
    match: '^ls\b'
  - name: grep
    match: '^grep\b'
`))
	if err != nil {
		t.Fatal(err)
	}

	cwd := "/tmp/my project's dir"
	cfg := base.Clone()
	cfg.AddPermission("cwd",
		permissions.Expr(permissions.FuncReadGlob, filepath.Join(cwd, "**")),
		permissions.DenyExpr(permissions.FuncReadGlob, filepath.Join(cwd, ".git", "**")),
	)
	cfg.UseForAllAllow("cwd")
	cfg.AddAllow(permissions.ActionSpec{
		Name:  "cat",
		Match: permissions.ActionMatch{Program: `^cat$`},
	})
	cfg.AddAllowPermission(
		permissions.Expr(permissions.FuncEnvNew),
		permissions.Expr(permissions.FuncEnvAllow, "^PATH$"),
	)
	cfg.AddDeny(permissions.DenySpec{
		Name:  "no-rm",
		Match: permissions.ActionMatch{Command: `^rm\b`},
	})

	ctx := t.Context()
	pol, err := cfg.Compile(ctx, permissions.DefaultRegistry(), testRegistry())
	if err != nil {
		t.Fatal(err)
	}

	if len(base.Allow) != 2 || len(base.Deny) != 0 || len(base.Permissions) != 0 {
		t.Fatalf("base config was mutated: %+v", base)
	}

	for _, cmd := range [][]string{{"ls"}, {"grep", "foo"}} {
		dec, err := pol.CheckAction(ctx, cmd, []string{"PATH=/bin"})
		if err != nil || !dec.Allowed() {
			t.Fatalf("%v: %v, err=%v", cmd, dec, err)
		}
		assertFileCheck(t, pol, cmd, permissions.KindFileRead, filepath.Join(cwd, "a.go"), true)
		assertFileCheck(t, pol, cmd, permissions.KindFileRead, filepath.Join(cwd, ".git", "config"), false)
	}
	dec, err := pol.CheckAction(ctx, []string{"cat", "x"}, []string{"PATH=/bin"})
	if err != nil || !dec.Allowed() {
		t.Fatalf("cat decision unexpected: %v, err=%v", dec, err)
	}
	if !slices.Equal(dec.Env(), []string{"PATH=/bin"}) {
		t.Errorf("cat env = %v, want [PATH=/bin]", dec.Env())
	}
	denied, err := pol.CheckAction(ctx, []string{"rm", "x"}, nil)
	if err != nil || denied.Allowed() {
		t.Errorf("expected rm denied: %v, err=%v", denied, err)
	}
}

// TestDecisionEachMethodOnce verifies that the state-bearing methods of a
// Decision answer once, that the informational ones are repeatable, and that
// Expired reports when a state-bearing method has been used.
func TestDecisionEachMethodOnce(t *testing.T) {
	ctx := t.Context()
	pol := mustCompileTestPolicy(t)
	argv := []string{"mytool", "inspect", "/workspace"}

	once := map[string]func(d *permissions.Decision) (first, second bool){
		"Argv":  func(d *permissions.Decision) (bool, bool) { return d.Argv() != nil, d.Argv() != nil },
		"Env":   func(d *permissions.Decision) (bool, bool) { return d.Env() != nil, d.Env() != nil },
		"Allow": func(d *permissions.Decision) (bool, bool) { return d.Allow() != nil, d.Allow() != nil },
		"Deny":  func(d *permissions.Decision) (bool, bool) { return d.Deny() != nil, d.Deny() != nil },
	}
	newDecision := func() *permissions.Decision {
		dec, err := pol.CheckAction(ctx, argv, []string{"GOPATH=/go"})
		if err != nil {
			t.Fatal(err)
		}
		return dec
	}
	for name, call := range once {
		dec := newDecision()
		if dec.Expired() {
			t.Fatalf("%v: fresh decision is expired", name)
		}
		first, second := call(dec)
		if !first {
			t.Errorf("%v: the first call returned nothing", name)
		}
		if second {
			t.Errorf("%v: the second call returned a value", name)
		}
		if !dec.Expired() {
			t.Errorf("%v: not expired after use", name)
		}
	}

	dec := newDecision()
	for i := 0; i < 2; i++ {
		if !dec.Allowed() || dec.Action() != "inspect" || dec.Reason() != "" {
			t.Errorf("call %v: Allowed=%v Action=%q Reason=%q", i, dec.Allowed(), dec.Action(), dec.Reason())
		}
	}
	if dec.Expired() {
		t.Error("informational methods must not expire a decision")
	}
	if !((*permissions.Decision)(nil)).Expired() {
		t.Fatal("nil Decision must report Expired() == true")
	}
	if ((*permissions.Decision)(nil)).Allowed() {
		t.Fatal("nil Decision must not be allowed")
	}
}

// TestDecisionAllowOfOnce verifies that AllowOf and DenyOf consume the
// permissions of the Decision, as they are obtained through Allow and Deny.
func TestDecisionAllowOfOnce(t *testing.T) {
	ctx := t.Context()
	pol := mustCompileTestPolicy(t)
	dec, err := pol.CheckAction(ctx, []string{"mytool", "inspect", "/workspace"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := permissions.AllowOf[*actionPerm](dec); len(got) == 0 {
		t.Fatal("first AllowOf returned nothing")
	}
	if got := permissions.AllowOf[*actionPerm](dec); len(got) != 0 {
		t.Errorf("second AllowOf returned %v", got)
	}
	if got := permissions.DenyOf[*actionPerm](dec); len(got) == 0 {
		t.Fatal("first DenyOf returned nothing")
	}
}

func TestActionMatchRawAndNameOrMatch(t *testing.T) {
	yamlCfg, err := permissions.ParseYAML([]byte(`
allow:
  - name: named-cmd
    match: '^echo\b'
  - match: '^ls\b'
  - match: {program: '^git$', args: ['status']}
  - match:
      program: '^cat$'
      args: []
`))
	if err != nil {
		t.Fatal(err)
	}
	wantYAML := []struct {
		raw         string
		nameOrMatch string
	}{
		{`^echo\b`, "named-cmd"},
		{`^ls\b`, `^ls\b`},
		{`{program: '^git$', args: ['status']}`, `{program: '^git$', args: ['status']}`},
		{"program: '^cat$'\nargs: []", "program: '^cat$'\nargs: []"},
	}
	for i, w := range wantYAML {
		got := yamlCfg.Allow[i]
		if got.Match.Raw != w.raw {
			t.Errorf("yaml[%d].Match.Raw = %q, want %q", i, got.Match.Raw, w.raw)
		}
		if got.NameOrMatch() != w.nameOrMatch {
			t.Errorf("yaml[%d].NameOrMatch() = %q, want %q", i, got.NameOrMatch(), w.nameOrMatch)
		}
	}

	cloned := yamlCfg.Clone()
	if cloned.Allow[1].NameOrMatch() != `^ls\b` {
		t.Errorf("cloned NameOrMatch() = %q, want %q", cloned.Allow[1].NameOrMatch(), `^ls\b`)
	}

	jsonCfg, err := permissions.ParseJSON([]byte(`{
  "allow": [
    {"name": "named-cmd", "match": "^echo\\b"},
    {"match": "^ls\\b"},
    {"match": {"program": "^git$", "args": ["status"]}}
  ]
}`))
	if err != nil {
		t.Fatal(err)
	}
	wantJSON := []struct {
		raw         string
		nameOrMatch string
	}{
		{`^echo\b`, "named-cmd"},
		{`^ls\b`, `^ls\b`},
		{`{"program":"^git$","args":["status"]}`, `{"program":"^git$","args":["status"]}`},
	}
	for i, w := range wantJSON {
		got := jsonCfg.Allow[i]
		if got.Match.Raw != w.raw {
			t.Errorf("json[%d].Match.Raw = %q, want %q", i, got.Match.Raw, w.raw)
		}
		if got.NameOrMatch() != w.nameOrMatch {
			t.Errorf("json[%d].NameOrMatch() = %q, want %q", i, got.NameOrMatch(), w.nameOrMatch)
		}
	}
}

func TestConfigAddDoesNotShareSlices(t *testing.T) {
	perms := []string{"env_allow('^A$')"}
	spec := permissions.ActionSpec{
		Match:       permissions.ActionMatch{Program: "x", Args: []string{"a"}},
		Permissions: perms,
	}
	deny := permissions.DenySpec{Match: permissions.ActionMatch{Program: "x", Args: []string{"a"}}}
	var c permissions.Config
	c.AddAllow(spec)
	c.AddDeny(deny)
	c.AddAllowPermission("env_allow('^B$')")
	spec.Permissions[0] = "changed"
	spec.Match.Args[0] = "changed"
	deny.Match.Args[0] = "changed"
	if perms[0] != "changed" || len(c.Allow[0].Permissions) != 2 || c.Allow[0].Permissions[0] != "env_allow('^A$')" ||
		c.Allow[0].Match.Args[0] != "a" || c.Deny[0].Match.Args[0] != "a" {
		t.Errorf("config shares slices with its argument: %+v %+v", c.Allow, c.Deny)
	}
}

func TestNilPolicyDenies(t *testing.T) {
	var pol *permissions.Policy
	dec, err := pol.CheckAction(t.Context(), []string{"ls"}, nil)
	if err != nil || dec.Allowed() {
		t.Errorf("nil policy: %v, %v", dec, err)
	}
}

func TestNameOrMatchFallback(t *testing.T) {
	for want, spec := range map[string]permissions.ActionSpec{
		"n":   {Name: "n"},
		"cmd": {Match: permissions.ActionMatch{Command: "cmd"}},
		"prg": {Match: permissions.ActionMatch{Program: "prg"}},
	} {
		if got := spec.NameOrMatch(); got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	}
}

func TestParseCommandLine(t *testing.T) {
	for _, bad := range [][]string{nil, {}, {""}, {"no-such-executable-anywhere-12345"}} {
		if _, err := permissions.ParseCommandLine(bad); err == nil {
			t.Errorf("ParseCommandLine(%v): expected error", bad)
		}
	}

	dir := t.TempDir()
	bin := filepath.Join(dir, "mytool")
	if err := os.WriteFile(bin, []byte("#!/bin/sh\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(bin, 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)

	in := []string{"mytool", "--flag", "arg"}
	got, err := permissions.ParseCommandLine(in)
	if err != nil {
		t.Fatalf("ParseCommandLine(PATH): %v", err)
	}
	if !filepath.IsAbs(got[0]) || got[0] != bin || !slices.Equal(got[1:], in[1:]) {
		t.Errorf("got %v, want [%s --flag arg]", got, bin)
	}
	if in[0] != "mytool" {
		t.Errorf("input slice mutated: %v", in)
	}

	t.Chdir(dir)
	relGot, err := permissions.ParseCommandLine([]string{filepath.Join(".", "mytool"), "x"})
	if err != nil {
		t.Fatalf("ParseCommandLine(relative): %v", err)
	}
	if !filepath.IsAbs(relGot[0]) || relGot[0] != bin || !slices.Equal(relGot[1:], []string{"x"}) {
		t.Errorf("got %v, want [%s x]", relGot, bin)
	}
}

func TestConfigFileHelpers(t *testing.T) {
	cfg, err := permissions.ParseYAML([]byte("allow:\n  - match: '^tool$'\n"))
	if err != nil {
		t.Fatal(err)
	}

	// No-op when args or ops are empty.
	cfg.AllowReadGlob("")
	cfg.AllowFileGlob("", nil, "/tmp/**")

	cfg.AllowReadGlob("", "/src/**")
	cfg.DenyReadGlob("", "/src/.git/**")
	cfg.AllowWriteGlob("", "/tmp/out")
	cfg.DenyWriteGlob("", "/tmp/out/locked")
	cfg.AllowExecGlob("", "/usr/bin/*")
	cfg.DenyExecGlob("", "/usr/bin/sudo")
	cfg.AllowReadRegex("", `^/etc/hosts$`)
	cfg.DenyReadRegex("", `^/etc/shadow$`)
	cfg.AllowWriteRegex("", `^/var/tmp/.*$`)
	cfg.DenyWriteRegex("", `^/var/tmp/keep$`)
	cfg.AllowExecRegex("", `^/opt/bin/run$`)
	cfg.DenyExecRegex("", `^/opt/bin/bad$`)
	cfg.AllowFileGlob("", []string{permissions.KindFileRead, permissions.KindFileWrite}, "/work/**")
	cfg.DenyFileRegex("", []string{permissions.KindFileRead, permissions.KindFileWrite}, `^/work/secret$`)

	// Relative paths/patterns with cwd (including regex metacharacters in cwd),
	// while absolute paths/patterns remain unchanged.
	cwd := "/srv/app.v1"
	cfg.AllowReadGlob(cwd, "rel/**", "/abs/only")
	cfg.DenyReadGlob(cwd, ".env")
	cfg.AllowReadRegex(cwd, `^data/.*\.json$`, `^/abs/re$`)
	cfg.DenyWriteRegex(cwd, `locked/.*`)

	pol, err := cfg.Compile(t.Context(), permissions.DefaultRegistry(), testRegistry())
	if err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		op   string
		path string
		want bool
	}{
		{permissions.KindFileRead, "/src/main.go", true},
		{permissions.KindFileRead, "/src/.git/config", false},
		{permissions.KindFileWrite, "/tmp/out", true},
		{permissions.KindFileWrite, "/tmp/out/locked", false},
		{permissions.KindFileExec, "/usr/bin/env", true},
		{permissions.KindFileExec, "/usr/bin/sudo", false},
		{permissions.KindFileRead, "/etc/hosts", true},
		{permissions.KindFileRead, "/etc/shadow", false},
		{permissions.KindFileWrite, "/var/tmp/a", true},
		{permissions.KindFileWrite, "/var/tmp/keep", false},
		{permissions.KindFileExec, "/opt/bin/run", true},
		{permissions.KindFileExec, "/opt/bin/bad", false},
		{permissions.KindFileRead, "/work/file.txt", true},
		{permissions.KindFileWrite, "/work/file.txt", true},
		{permissions.KindFileRead, "/work/secret", false},
		{permissions.KindFileWrite, "/work/secret", false},
		{permissions.KindFileRead, "/srv/app.v1/rel/a.go", true},
		{permissions.KindFileRead, "/srv/app.v1/.env", false},
		{permissions.KindFileRead, "/abs/only", true},
		{permissions.KindFileRead, "/srv/app.v1/data/cfg.json", true},
		{permissions.KindFileRead, "/srv/appXv1/data/cfg.json", false},
		{permissions.KindFileRead, "/abs/re", true},
		{permissions.KindFileWrite, "/srv/app.v1/locked/x", false},
	} {
		assertFileCheck(t, pol, []string{"tool"}, tc.op, tc.path, tc.want)
	}
}

func TestActionAliasesAndTildeNegation(t *testing.T) {
	ctx := t.Context()
	// Unquoted ~action, deny, and allow in YAML without needing YAML tag quoting.
	cfg, err := permissions.ParseYAML([]byte(`
allow:
  - match: '^runner$'
    permissions:
      - allow('^git\s+')
      - ~action('^git\s+push\b')
      - deny('^git\s+reset\b')
      - ~allow('^git\s+rebase\b')
`))
	if err != nil {
		t.Fatal(err)
	}
	pol, err := compile(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		argv []string
		want bool
	}{
		{[]string{"git", "status"}, true},
		{[]string{"git", "push", "origin"}, false},
		{[]string{"git", "reset", "--hard"}, false},
		{[]string{"git", "rebase", "main"}, false},
	} {
		allowed, _ := permitsFresh(t, pol, []string{"runner"}, actionRequest{Argv: tc.argv})
		if allowed != tc.want {
			t.Errorf("%v: got %v, want %v", tc.argv, allowed, tc.want)
		}
	}

	// Negating deny() is rejected.
	badCfg, err := permissions.ParseYAML([]byte("allow:\n  - match: ls\n    permissions: [\"!deny('x')\"]\n"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := compile(ctx, badCfg); err == nil {
		t.Error("expected error for negated deny()")
	}
}

func TestConfigRegexCWDGroupsAlternation(t *testing.T) {
	cfg, err := permissions.ParseYAML([]byte("allow:\n  - match: '^tool$'\n"))
	if err != nil {
		t.Fatal(err)
	}
	read := []string{permissions.KindFileRead}
	cfg.AllowFileRegex("/work/", read, ".*")
	cfg.DenyFileRegex("/work", read, "secret|key")
	cfg.DenyFileRegex("/work/../work", read, "^x|y")
	pol, err := cfg.Compile(t.Context(), permissions.DefaultRegistry(), testRegistry())
	if err != nil {
		t.Fatal(err)
	}
	for p, want := range map[string]bool{
		"/work/ok": true, "/work/sub/ok": true,
		"/work/secret": false, "/work/key": false,
		"/work/x": false, "/work/y": false,
		// Patterns match the whole path, so only the files directly in /work
		// are denied; and nothing outside of /work is allowed at all.
		"/work/sub/key": true, "/work/zy": true,
		"/other/key": false, "key": false,
	} {
		assertFileCheck(t, pol, []string{"tool"}, permissions.KindFileRead, p, want)
	}
}

func TestAliasNeedsArguments(t *testing.T) {
	for _, e := range []string{"allow()", "deny()", "~allow()"} {
		cfg := &permissions.Config{Allow: []permissions.ActionSpec{{
			Match: permissions.ActionMatch{Command: "^ls$"}, Permissions: []string{e},
		}}}
		_, err := compile(t.Context(), cfg)
		if err == nil || !strings.Contains(err.Error(), "requires at least one regex argument") {
			t.Errorf("%v: got %v", e, err)
		}
	}
}

func TestDenyRejectsPermissions(t *testing.T) {
	_, err := permissions.ParseYAML([]byte("deny:\n  - match: rm\n    permissions: [\"env_allow('X')\"]\n"))
	if err == nil {
		t.Error("deny with permissions must not parse")
	}
	if _, err := permissions.ParseJSON([]byte(`{"deny":[{"match":"rm","permissions":["env_allow('X')"]}]}`)); err == nil {
		t.Error("json deny with permissions must not parse")
	}
}

const applySpec = `
permissions:
  base:
    - env_new()
    - env_allow('^PATH$')
  docs:
    - action('^doc$')
apply_permissions:
  base: [all]
  docs: [reader]
deny:
  - name: no-rm
    match: '^rm'
allow:
  - name: reader
    match: '^cat '
  - name: other
    match: '^ls$'
    permissions: [env_set('A=1')]
  - match: '^true$'
`

func TestApplyPermissions(t *testing.T) {
	ctx := t.Context()
	cfg, err := permissions.ParseYAML([]byte(applySpec))
	if err != nil {
		t.Fatal(err)
	}
	pol, err := compile(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	host := []string{"PATH=/bin", "HOME=/h"}
	for _, tc := range []struct {
		argv   []string
		env    []string
		allows int
	}{
		{[]string{"cat", "x"}, []string{"PATH=/bin"}, 1},
		{[]string{"ls"}, []string{"A=1", "PATH=/bin"}, 0},
		{[]string{"true"}, []string{"PATH=/bin"}, 0},
	} {
		dec, err := pol.CheckAction(ctx, tc.argv, host)
		if err != nil || !dec.Allowed() {
			t.Fatalf("%v: %v, %v", tc.argv, dec, err)
		}
		env := dec.Env()
		slices.Sort(env)
		if !slices.Equal(env, tc.env) {
			t.Errorf("%v: env %v, want %v", tc.argv, env, tc.env)
		}
		if n := len(dec.Allow()); n != tc.allows {
			t.Errorf("%v: %v allow permissions, want %v", tc.argv, n, tc.allows)
		}
	}
}

func TestApplyPermissionErrors(t *testing.T) {
	ctx := t.Context()
	for _, tc := range []struct{ name, spec, msg string }{
		{"unknown permission", "apply_permissions:\n  x: [all]\nallow:\n  - match: ls\n", `unknown named permission "x"`},
		{"unknown action", "permissions:\n  p: [env_new()]\napply_permissions:\n  p: [nope]\nallow:\n  - match: ls\n", `unknown allow action "nope"`},
		{"deny action", "permissions:\n  p: [env_new()]\napply_permissions:\n  p: [d]\ndeny:\n  - name: d\n    match: rm\n", `"d" is a deny action`},
		{"duplicate deny", "deny:\n  - name: d\n    match: rm\n  - name: d\n    match: mv\n", `deny[1] (d): duplicate action name "d"`},
		{"reserved name", "allow:\n  - name: all\n    match: ls\n", `action[0] (all): action name "all" is reserved`},
		{"reserved deny name", "deny:\n  - name: all\n    match: rm\n", `deny[0] (all): action name "all" is reserved`},
	} {
		cfg, err := permissions.ParseYAML([]byte(tc.spec))
		if err != nil {
			t.Fatalf("%v: %v", tc.name, err)
		}
		if _, err = compile(ctx, cfg); err == nil || !strings.Contains(err.Error(), tc.msg) {
			t.Errorf("%v: got %v, want error containing %q", tc.name, err, tc.msg)
		}
	}
}

func TestApplyPermissionHelper(t *testing.T) {
	var c permissions.Config
	c.AddPermission("p", "env_new()")
	c.AddAllow(permissions.ActionSpec{Name: "a", Match: permissions.ActionMatch{Command: "^a$"}})
	c.AddApplyPermission("p", permissions.AllActions)
	c.AddApplyPermission("p", "a")
	clone := c.Clone()
	clone.ApplyPermissions["p"][0] = "changed"
	if c.ApplyPermissions["p"][0] != permissions.AllActions {
		t.Error("Clone shares ApplyPermissions")
	}
	if _, err := compile(t.Context(), &c); err != nil {
		t.Error(err)
	}
}

func TestApplyPermissionsBlockLists(t *testing.T) {
	cfg, err := permissions.ParseYAML([]byte(`
permissions:
  p:
    - env_new()
apply_permissions:
  p:
    - a
    - b
allow:
  - name: a
    match: ^a$
  - name: b
    match: ^b$
`))
	if err != nil {
		t.Fatal(err)
	}
	if got := cfg.ApplyPermissions["p"]; !slices.Equal(got, []string{"a", "b"}) {
		t.Errorf("got %v", got)
	}
}

func TestActionPermissionHelpers(t *testing.T) {
	var c permissions.Config
	c.AddPermission("p", "env_new()")
	c.AddAllow(permissions.ActionSpec{Name: "a", Match: permissions.ActionMatch{Command: "^a$"}})
	if err := c.AddActionPermissions("a", "env_allow('^A$')", "env_allow('^B$')"); err != nil {
		t.Fatal(err)
	}
	if err := c.RemoveActionPermissions("a", "env_allow('^A$')", "absent"); err != nil {
		t.Fatal(err)
	}
	if got := c.Allow[0].Permissions; !slices.Equal(got, []string{"env_allow('^B$')"}) {
		t.Errorf("got %v", got)
	}
	for _, name := range []string{"nope", ""} {
		if c.AddActionPermissions(name, "x") == nil || c.RemoveActionPermissions(name, "x") == nil {
			t.Errorf("%q: expected an error", name)
		}
	}
	c.AddApplyPermission("p", "a", "b")
	c.RemoveApplyPermission("p", "a")
	if got := c.ApplyPermissions["p"]; !slices.Equal(got, []string{"b"}) {
		t.Errorf("got %v", got)
	}
	c.RemoveApplyPermission("p", "b")
	if _, ok := c.ApplyPermissions["p"]; ok {
		t.Error("empty entry should be removed")
	}
	c.AddApplyPermission("p")
	c.RemoveApplyPermission("p")
	if len(c.ApplyPermissions) != 0 {
		t.Errorf("empty action lists must do nothing: %v", c.ApplyPermissions)
	}
	c.AddApplyPermission("p", permissions.AllActions)
	c.RemoveApplyPermission("p")
	if len(c.ApplyPermissions["p"]) != 1 {
		t.Error("an empty list must not remove anything")
	}
	c.RemoveApplyPermission("p", permissions.AllActions)
	if len(c.ApplyPermissions) != 0 {
		t.Error("expected all removed")
	}
}
