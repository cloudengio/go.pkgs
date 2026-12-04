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

// permitsFresh evaluates req against a new Decision for argv, since a Decision
// answers one request only.
func permitsFresh(t *testing.T, pol *permissions.Policy, argv []string, req permissions.Request) (bool, string) {
	t.Helper()
	dec, err := pol.CheckAction(t.Context(), argv, nil)
	if err != nil {
		t.Fatal(err)
	}
	allowed, reason, err := dec.Permits(t.Context(), req)
	if err != nil {
		t.Fatal(err)
	}
	return allowed, reason
}

func TestPolicyCheckPermissions(t *testing.T) {
	ctx := t.Context()
	pol := mustCompileTestPolicy(t)
	dec, err := pol.CheckAction(ctx, []string{"mytool", "inspect", "/workspace"}, nil)
	if err != nil || !dec.Allowed() {
		t.Fatalf("CheckAction failed: %v, err=%v", dec, err)
	}

	for _, tc := range []struct {
		req  permissions.Request
		want bool
	}{
		{permissions.ActionRequest{Argv: []string{"git", "status"}}, true},
		{permissions.ActionRequest{Argv: []string{"git", "push", "origin"}}, false},
		{permissions.ActionRequest{Argv: []string{"curl", "https://example.com"}}, false},
		{permissions.EnvRequest{Name: "GOPATH"}, true},
		{permissions.EnvRequest{Name: "AWS_SECRET"}, false},
	} {
		allowed, reason := permitsFresh(t, pol, []string{"mytool", "inspect", "/workspace"}, tc.req)
		if allowed != tc.want {
			t.Errorf("Permits(%#v) = %v, want %v (reason: %s)", tc.req, allowed, tc.want, reason)
		}
	}

	// Generic extraction of built-in concrete types (go-env is included
	// both directly and transitively via git-runner).
	envAllows := permissions.AllowOf[*permissions.EnvAllowPermission](dec)
	envDenies := permissions.DenyOf[*permissions.EnvRemovePermission](dec)
	if len(envAllows) != 3 || len(envDenies) != 3 {
		t.Errorf("got %d allow and %d deny env permissions, want 3 each", len(envAllows), len(envDenies))
	}
}

// Custom extension permission + OS-backend interface demonstration.
type networkRequest struct{ HostPort string }

func (networkRequest) Kind() string { return "network" }

type seatbeltRule interface {
	permissions.Permission
	SeatbeltRules(deny bool) []string
}

type networkPerm struct {
	patterns []string
	re       []*regexp.Regexp
}

func (n *networkPerm) Kind() string { return "network" }

func (n *networkPerm) Match(_ context.Context, req permissions.Request) (bool, string, error) {
	nr, ok := req.(networkRequest)
	if !ok {
		return false, "", nil
	}
	for i, r := range n.re {
		if r.MatchString(nr.HostPort) {
			return true, n.patterns[i], nil
		}
	}
	return false, "", nil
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

func newNetworkPerm(_ context.Context, args ...any) (*networkPerm, error) {
	patterns := registry.ConvertAnyArgs[string](args...)
	re := make([]*regexp.Regexp, len(patterns))
	for i, p := range patterns {
		c, err := regexp.Compile(p)
		if err != nil {
			return nil, err
		}
		re[i] = c
	}
	return &networkPerm{patterns: patterns, re: re}, nil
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
		dec, err := pol.CheckAction(t.Context(), []string{"fetch"}, nil)
		if err != nil || !dec.Allowed() {
			t.Fatalf("CheckAction failed: %v, err=%v", dec, err)
		}

		allowed, reason, err := dec.Permits(t.Context(), networkRequest{HostPort: "api.github.com:443"})
		if err != nil || !allowed {
			t.Errorf("expected api.github.com:443 allowed, got %v (%s), err=%v", allowed, reason, err)
		}
		allowed, reason, err = dec.Permits(t.Context(), networkRequest{HostPort: "169.254.169.254:80"})
		if err != nil || allowed {
			t.Errorf("expected metadata IP denied, got %v (%s), err=%v", allowed, reason, err)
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

	if allowed, _, err := dec.Permits(t.Context(), permissions.ActionRequest{Argv: []string{"go", "test", "/repo"}}); err != nil || !allowed {
		t.Errorf("expected expanded WORKSPACE action allowed: %v, err=%v", allowed, err)
	}
	envPerms := permissions.AllowOf[*permissions.EnvFilePermission](dec)
	if len(envPerms) != 1 || !slices.Equal(envPerms[0].Files(), []string{env1, env2}) {
		t.Errorf("unexpected EnvFilePermission: %+v", envPerms)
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
	if allowed, _, err := mapDec.Permits(t.Context(), permissions.ActionRequest{Argv: []string{"echo", "/srv/app"}}); err != nil || !allowed {
		t.Errorf("expected /srv/app allowed via WithExpandMapping: %v, err=%v", allowed, err)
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
	if allowed, _, err := jsonDec.Permits(t.Context(), permissions.ActionRequest{Argv: []string{"echo", "/srv/json"}}); err != nil || !allowed {
		t.Errorf("expected /srv/json allowed via cmdjson.WithExpandMapping: %v, err=%v", allowed, err)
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
		{"deny permissions", "deny:\n  - match: rm\n    permissions: [\"env_allow('X')\"]\n", "action[0] (rm): deny actions cannot have permissions"},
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

func assertFileCheck(t *testing.T, dec *permissions.Decision, op, path string, want bool) {
	t.Helper()
	allowed, _, err := dec.Permits(t.Context(), permissions.FileRequest{Op: op, Path: path})
	if err != nil {
		t.Fatal(err)
	}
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
	cfg.AddAllowPermission(permissions.Expr(permissions.FuncEnvAllow, "^PATH$"))
	cfg.AddDeny(permissions.ActionSpec{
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
		assertFileCheck(t, dec, permissions.KindFileRead, filepath.Join(cwd, "a.go"), true)
		assertFileCheck(t, dec, permissions.KindFileRead, filepath.Join(cwd, ".git", "config"), false)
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

// TestDecisionEachMethodOnce verifies that every method of a Decision answers
// once, in any order, and that Expired reports once a state-bearing method is used.
func TestDecisionEachMethodOnce(t *testing.T) {
	ctx := t.Context()
	pol := mustCompileTestPolicy(t)
	argv := []string{"mytool", "inspect", "/workspace"}
	req := permissions.EnvRequest{Name: "GOPATH"}

	methods := map[string]func(d *permissions.Decision) (first, second bool){
		"Allowed": func(d *permissions.Decision) (bool, bool) { return d.Allowed(), d.Allowed() },
		"Action":  func(d *permissions.Decision) (bool, bool) { return d.Action() != "", d.Action() != "" },
		"Argv":    func(d *permissions.Decision) (bool, bool) { return d.Argv() != nil, d.Argv() != nil },
		"Env":     func(d *permissions.Decision) (bool, bool) { return d.Env() != nil, d.Env() != nil },
		"Reason": func(d *permissions.Decision) (bool, bool) {
			return d.Reason() != "", d.Reason() != ""
		},
		"Allow": func(d *permissions.Decision) (bool, bool) { return d.Allow() != nil, d.Allow() != nil },
		"Deny":  func(d *permissions.Decision) (bool, bool) { return d.Deny() != nil, d.Deny() != nil },
		"Permits": func(d *permissions.Decision) (bool, bool) {
			a, _, _ := d.Permits(ctx, req)
			b, _, _ := d.Permits(ctx, req)
			return a, b
		},
	}
	// Reason is empty for an allowed decision, so only the methods that return
	// something for this decision are asserted to do so the first time; Reason is
	// checked separately on a denied decision below.
	mustReturn := map[string]bool{
		"Allowed": true, "Action": true, "Argv": true, "Env": true, "Allow": true, "Deny": true, "Permits": true,
	}
	for name, call := range methods {
		dec, err := pol.CheckAction(ctx, argv, []string{"GOPATH=/go"})
		if err != nil {
			t.Fatal(err)
		}
		first, second := call(dec)
		if mustReturn[name] && !first {
			t.Errorf("%v: the first call returned nothing", name)
		}
		if second {
			t.Errorf("%v: the second call returned a value", name)
		}
		if want := name != "Allowed" && name != "Action" && name != "Reason"; dec.Expired() != want {
			t.Errorf("%v: Expired() = %v, want %v", name, dec.Expired(), want)
		}
	}

	dec, err := pol.CheckAction(ctx, argv, nil)
	if err != nil {
		t.Fatal(err)
	}
	if dec.Expired() {
		t.Fatal("fresh decision must not be expired")
	}
	dec.Allowed()
	dec.Action()
	dec.Reason()
	if dec.Expired() {
		t.Error("using Allowed, Action and Reason must not expire a decision")
	}
	dec.Argv()
	if !dec.Expired() {
		t.Error("using Argv must expire a decision")
	}
	if !((*permissions.Decision)(nil)).Expired() {
		t.Fatal("nil Decision must report Expired() == true")
	}
}

func TestDecisionReasonOnce(t *testing.T) {
	ctx := t.Context()
	pol := mustCompileTestPolicy(t)
	denied, err := pol.CheckAction(ctx, []string{"rm", "-rf", "/"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !denied.Expired() {
		t.Error("denied decision must be returned already expired")
	}
	if denied.Argv() != nil || denied.Env() != nil || denied.Allow() != nil || denied.Deny() != nil {
		t.Error("expired denied decision must return nil from state-bearing methods")
	}
	if ok, _, err := denied.Permits(ctx, permissions.EnvRequest{Name: "GOPATH"}); err != nil || ok {
		t.Errorf("expired denied decision must deny Permits, got %v, %v", ok, err)
	}
	if denied.Reason() == "" || denied.Reason() != "" {
		t.Error("Reason() must return a non-empty reason once and empty on the second call")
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
	if got := permissions.AllowOf[*permissions.EnvAllowPermission](dec); len(got) == 0 {
		t.Fatal("first AllowOf returned nothing")
	}
	if got := permissions.AllowOf[*permissions.EnvAllowPermission](dec); len(got) != 0 {
		t.Errorf("second AllowOf returned %v", got)
	}
	if got := permissions.DenyOf[*permissions.EnvRemovePermission](dec); len(got) == 0 {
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
	var c permissions.Config
	c.AddAllow(spec)
	c.AddDeny(spec)
	c.AddAllowPermission("env_allow('^B$')")
	spec.Permissions[0] = "changed"
	spec.Match.Args[0] = "changed"
	if perms[0] != "changed" || len(c.Allow[0].Permissions) != 2 || c.Allow[0].Permissions[0] != "env_allow('^A$')" ||
		c.Allow[0].Match.Args[0] != "a" || c.Deny[0].Permissions[0] != "env_allow('^A$')" {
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
