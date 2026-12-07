// Copyright 2026 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

package permissions_test

import (
	"encoding/json"
	"slices"
	"testing"

	"cloudeng.io/cmdutil/cmdyaml"
	"cloudeng.io/cmdutil/permissions"
)

func TestURLACLConfig(t *testing.T) {
	cfg := permissions.URLACLConfig{
		AllowPrefixes: []string{"https://api.example.com/v1/"},
		DenyPrefixes:  []string{"https://api.example.com/v1/admin"},
		AllowRegexps:  []string{`^https://cdn\.example\.com/.*\.json$`},
		DenyRegexps:   []string{`/secret/`},
	}
	if err := cfg.Validate(); err != nil {
		t.Fatalf("Validate failed: %v", err)
	}
	cloned := cfg.Clone()
	cloned.AllowPrefixes[0] = "changed"
	cloned.AllowRegexps[0] = "changed"
	if cfg.AllowPrefixes[0] != "https://api.example.com/v1/" || cfg.AllowRegexps[0] != `^https://cdn\.example\.com/.*\.json$` {
		t.Errorf("Clone mutated original: %+v", cfg)
	}

	for _, bad := range []permissions.URLACLConfig{
		{AllowPrefixes: []string{""}},
		{DenyPrefixes: []string{"   "}},
		{AllowPrefixes: []string{"https://api.example.com"}},
		{AllowPrefixes: []string{"api.example.com/v1/"}},
		{AllowPrefixes: []string{"ftp://example.com/"}},
		{AllowPrefixes: []string{"https://user@example.com/"}},
		{DenyPrefixes: []string{"https:///path"}},
		{DenyPrefixes: []string{"https://exa mple.com/"}},
		{AllowRegexps: []string{""}},
		{DenyRegexps: []string{"["}},
	} {
		if err := bad.Validate(); err == nil {
			t.Errorf("expected Validate error for %+v", bad)
		}
	}
}

func TestPortACLConfig(t *testing.T) {
	cfg := permissions.PortACLConfig{
		Allow: []int{80, 443},
		Deny:  []int{22, 25},
	}
	if err := cfg.Validate(); err != nil {
		t.Fatalf("Validate failed: %v", err)
	}
	cloned := cfg.Clone()
	cloned.Allow[0] = 8080
	cloned.Deny[0] = 3306
	if cfg.Allow[0] != 80 || cfg.Deny[0] != 22 {
		t.Errorf("Clone mutated original: %+v", cfg)
	}

	for _, bad := range []permissions.PortACLConfig{
		{Allow: []int{0}},
		{Allow: []int{-1}},
		{Allow: []int{65536}},
		{Deny: []int{0}},
		{Deny: []int{70000}},
	} {
		if err := bad.Validate(); err == nil {
			t.Errorf("expected Validate error for %+v", bad)
		}
	}
}

func TestIPACLConfig(t *testing.T) {
	cfg := permissions.IPACLConfig{
		Allow:        []string{"93.184.216.0/24", "2606:2800:220::/48", "127.0.0.1"},
		Deny:         []string{"93.184.216.100", "::1"},
		AllowPrivate: true,
		AllowRaw:     true,
		AllowAll:     false,
	}
	if err := cfg.Validate(); err != nil {
		t.Fatalf("Validate failed: %v", err)
	}

	cloned := cfg.Clone()
	cloned.Allow[0] = "10.0.0.0/8"
	cloned.Deny[0] = "10.0.0.1"
	if cfg.Allow[0] != "93.184.216.0/24" || cfg.Deny[0] != "93.184.216.100" {
		t.Errorf("Clone mutated original: %+v", cfg)
	}

	for _, bad := range []permissions.IPACLConfig{
		{Allow: []string{""}},
		{Allow: []string{"not-an-ip"}},
		{Deny: []string{"192.168.1.0/99"}},
	} {
		if err := bad.Validate(); err == nil {
			t.Errorf("expected Validate error for %+v", bad)
		}
	}
}

func TestDomainACLConfig(t *testing.T) {
	cfg := permissions.DomainACLConfig{
		Allow:    []string{"api.example.com", "*.example.org", ".example.net."},
		Deny:     []string{"evil.example.org"},
		AllowAll: true,
	}
	if err := cfg.Validate(); err != nil {
		t.Fatalf("Validate failed: %v", err)
	}

	cloned := cfg.Clone()
	cloned.Allow[0] = "changed.example"
	cloned.Deny[0] = "changed-deny.example"
	if cfg.Allow[0] != "api.example.com" || cfg.Deny[0] != "evil.example.org" {
		t.Errorf("Clone mutated original: %+v", cfg)
	}

	for _, bad := range []permissions.DomainACLConfig{
		{Allow: []string{""}},
		{Allow: []string{"*."}},
		{Allow: []string{"."}},
		{Allow: []string{"foo.*.example.com"}},
		{Allow: []string{"example.com:443"}},
		{Allow: []string{"127.0.0.1"}},
		{Deny: []string{"a..b.com"}},
	} {
		if err := bad.Validate(); err == nil {
			t.Errorf("expected Validate error for %+v", bad)
		}
	}
}

func TestNetworkACLConfigYAMLAndJSON(t *testing.T) {
	const spec = `
domains:
  allow:
    - api.example.com
    - '*.example.org'
  deny:
    - bad.example.org
  allow_all: false
ips:
  allow:
    - 93.184.216.0/24
  deny:
    - 93.184.216.100
  allow_private: true
  allow_raw: true
ports:
  allow:
    - 443
    - 8443
  deny:
    - 22
`
	var cfg permissions.NetworkACLConfig
	p := cmdyaml.NewParser(cmdyaml.WithStrictFields(true))
	if err := p.Parse(&cfg, []byte(spec)); err != nil {
		t.Fatalf("Parse YAML failed: %v", err)
	}
	if err := cfg.Validate(); err != nil {
		t.Fatalf("Validate failed: %v", err)
	}

	data, err := json.Marshal(cfg)
	if err != nil {
		t.Fatal(err)
	}
	var fromJSON permissions.NetworkACLConfig
	if err := json.Unmarshal(data, &fromJSON); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(fromJSON.Domains.Allow, cfg.Domains.Allow) ||
		!slices.Equal(fromJSON.IPs.Deny, cfg.IPs.Deny) ||
		!slices.Equal(fromJSON.Ports.Allow, cfg.Ports.Allow) ||
		!slices.Equal(fromJSON.Ports.Deny, cfg.Ports.Deny) ||
		!fromJSON.IPs.AllowPrivate || !fromJSON.IPs.AllowRaw {
		t.Errorf("JSON round-trip mismatch: %+v", fromJSON)
	}

	cloned := cfg.Clone()
	cloned.Domains.Allow[0] = "x"
	cloned.IPs.Allow[0] = "1.2.3.4"
	cloned.Ports.Allow[0] = 80
	if cfg.Domains.Allow[0] != "api.example.com" || cfg.IPs.Allow[0] != "93.184.216.0/24" || cfg.Ports.Allow[0] != 443 {
		t.Errorf("Clone mutated original: %+v", cfg)
	}
}

func TestConfigNetworkAndNetACL(t *testing.T) {
	const spec = `
network:
  github:
    domains:
      allow: [api.github.com]
    urls:
      allow_prefixes: [https://api.github.com/repos/]
      deny_regexps: ['/admin$']
  internal:
    ips:
      allow: [10.0.0.0/8]
      allow_private: true

permissions:
  gh-net:
    - netacl('github')

apply_permissions:
  gh-net: [fetch]

allow:
  - name: fetch
    match: '^fetch\b'
    permissions:
      - netacl('internal')
  - name: offline
    match: '^offline\b'
`
	cfg, err := permissions.ParseYAML([]byte(spec))
	if err != nil {
		t.Fatal(err)
	}

	// Config.NetworkACLs returns ACLs from apply_permissions + direct netacl.
	acls, err := cfg.NetworkACLs("fetch")
	if err != nil {
		t.Fatal(err)
	}
	if len(acls) != 2 || !slices.Equal(acls[0].Domains.Allow, []string{"api.github.com"}) || !slices.Equal(acls[1].IPs.Allow, []string{"10.0.0.0/8"}) {
		t.Fatalf("unexpected NetworkACLs(fetch): %+v", acls)
	}

	// Action without netacl has networking disabled (nil).
	offlineACLs, err := cfg.NetworkACLs("offline")
	if err != nil || offlineACLs != nil {
		t.Fatalf("expected nil NetworkACLs(offline), got %+v, err=%v", offlineACLs, err)
	}
	if _, err := cfg.NetworkACLs("missing"); err == nil {
		t.Error("expected error for unknown action")
	}

	// Clone + AddNetwork.
	cloned := cfg.Clone()
	cloned.AddNetwork("extra", permissions.NetworkACLConfig{
		Domains: permissions.DomainACLConfig{Allow: []string{"extra.example"}},
	})
	if _, ok := cfg.Network["extra"]; ok {
		t.Fatal("Clone mutated original Network map")
	}
}

func TestDecisionNetACLs(t *testing.T) {
	const spec = `
network:
  github:
    domains:
      allow: [api.github.com]
    urls:
      allow_prefixes: [https://api.github.com/repos/]
      deny_regexps: ['/admin$']
  internal:
    ips:
      allow: [10.0.0.0/8]
      allow_private: true

permissions:
  gh-net:
    - netacl('github')

apply_permissions:
  gh-net: [fetch]

allow:
  - name: fetch
    match: '^fetch\b'
    permissions:
      - netacl('internal')
  - name: offline
    match: '^offline\b'
`
	cfg, err := permissions.ParseYAML([]byte(spec))
	if err != nil {
		t.Fatal(err)
	}
	pol, err := cfg.Compile(t.Context(), permissions.DefaultRegistry(), testRegistry())
	if err != nil {
		t.Fatal(err)
	}
	dec, err := pol.CheckAction(t.Context(), []string{"fetch"}, nil)
	if err != nil || !dec.Allowed() {
		t.Fatalf("fetch failed: %v, %v", dec, err)
	}
	decACLs := dec.NetACLs()
	if len(decACLs) != 2 || !slices.Equal(decACLs[0].URLs.AllowPrefixes, []string{"https://api.github.com/repos/"}) {
		t.Fatalf("unexpected dec.NetACLs(): %+v", decACLs)
	}
	if !dec.Expired() || dec.NetACLs() != nil {
		t.Error("NetACLs() must be single-use and mark Decision expired")
	}

	offDec, err := pol.CheckAction(t.Context(), []string{"offline"}, nil)
	if err != nil || !offDec.Allowed() {
		t.Fatalf("offline failed: %v, %v", offDec, err)
	}
	if got := offDec.NetACLs(); got != nil {
		t.Errorf("offline NetACLs() = %+v, want nil (networking disabled)", got)
	}
}

func TestConfigNetworkAndNetACLErrors(t *testing.T) {
	for _, badSpec := range []string{
		"allow:\n  - match: x\n    permissions: [\"netacl('nope')\"]\n",
		"network:\n  g: {}\nallow:\n  - match: x\n    permissions: [\"!netacl('g')\"]\n",
		"network:\n  g:\n    ips:\n      allow: [bad-ip]\n",
		"network:\n  g:\n    ports:\n      allow: [70000]\n",
	} {
		badCfg, err := permissions.ParseYAML([]byte(badSpec))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := badCfg.Compile(t.Context(), permissions.DefaultRegistry(), testRegistry()); err == nil {
			t.Errorf("expected Compile error for %q", badSpec)
		}
	}
}

func TestMergeNetworkACLs(t *testing.T) {
	if got := permissions.MergeNetworkACLs(); len(got.Domains.Allow) != 0 || got.Domains.AllowAll || got.IPs.AllowAll {
		t.Fatalf("expected zero NetworkACLConfig, got %+v", got)
	}

	a := permissions.NetworkACLConfig{
		Domains: permissions.DomainACLConfig{
			Allow: []string{"api.github.com", "*.golang.org"},
			Deny:  []string{"evil.example"},
		},
		IPs: permissions.IPACLConfig{
			Allow: []string{"93.184.216.0/24"},
			Deny:  []string{"93.184.216.5"},
		},
		Ports: permissions.PortACLConfig{
			Allow: []int{443},
			Deny:  []int{22},
		},
		URLs: permissions.URLACLConfig{
			AllowPrefixes: []string{"https://api.github.com/repos/"},
			DenyPrefixes:  []string{"https://api.github.com/admin"},
			AllowRegexps:  []string{`^https://.*`},
			DenyRegexps:   []string{`/secret/`},
		},
	}
	b := permissions.NetworkACLConfig{
		Domains: permissions.DomainACLConfig{
			Allow: []string{"*.golang.org", "proxy.golang.org"},
			Deny:  []string{"evil.example", "bad.golang.org"},
		},
		IPs: permissions.IPACLConfig{
			Allow:        []string{"93.184.216.0/24", "10.0.0.0/8"},
			Deny:         []string{"93.184.216.5"},
			AllowPrivate: true,
			AllowRaw:     true,
		},
		Ports: permissions.PortACLConfig{
			Allow: []int{443, 8443},
			Deny:  []int{22, 25},
		},
		URLs: permissions.URLACLConfig{
			AllowPrefixes: []string{"https://proxy.golang.org/"},
			DenyRegexps:   []string{`/secret/`, `/internal/`},
		},
	}

	merged := permissions.MergeNetworkACLs(a, b)
	want := permissions.NetworkACLConfig{
		Domains: permissions.DomainACLConfig{
			Allow: []string{"api.github.com", "*.golang.org", "proxy.golang.org"},
			Deny:  []string{"evil.example", "bad.golang.org"},
		},
		IPs: permissions.IPACLConfig{
			Allow:        []string{"93.184.216.0/24", "10.0.0.0/8"},
			Deny:         []string{"93.184.216.5"},
			AllowPrivate: true,
			AllowRaw:     true,
		},
		Ports: permissions.PortACLConfig{
			Allow: []int{443, 8443},
			Deny:  []int{22, 25},
		},
		URLs: permissions.URLACLConfig{
			AllowPrefixes: []string{"https://api.github.com/repos/", "https://proxy.golang.org/"},
			DenyPrefixes:  []string{"https://api.github.com/admin"},
			AllowRegexps:  []string{`^https://.*`},
			DenyRegexps:   []string{`/secret/`, `/internal/`},
		},
	}
	assertNetworkACLConfigEqual(t, merged, want)

	// Mutating merged must not mutate inputs.
	merged.Domains.Allow[0] = "changed"
	if a.Domains.Allow[0] != "api.github.com" {
		t.Errorf("MergeNetworkACLs aliased input slice")
	}
}

func assertNetworkACLConfigEqual(t *testing.T, got, want permissions.NetworkACLConfig) {
	t.Helper()
	assertSliceEq(t, "Domains.Allow", got.Domains.Allow, want.Domains.Allow)
	assertSliceEq(t, "Domains.Deny", got.Domains.Deny, want.Domains.Deny)
	assertSliceEq(t, "IPs.Allow", got.IPs.Allow, want.IPs.Allow)
	assertSliceEq(t, "IPs.Deny", got.IPs.Deny, want.IPs.Deny)
	assertSliceEq(t, "Ports.Allow", got.Ports.Allow, want.Ports.Allow)
	assertSliceEq(t, "Ports.Deny", got.Ports.Deny, want.Ports.Deny)
	assertSliceEq(t, "URLs.AllowPrefixes", got.URLs.AllowPrefixes, want.URLs.AllowPrefixes)
	assertSliceEq(t, "URLs.DenyPrefixes", got.URLs.DenyPrefixes, want.URLs.DenyPrefixes)
	assertSliceEq(t, "URLs.AllowRegexps", got.URLs.AllowRegexps, want.URLs.AllowRegexps)
	assertSliceEq(t, "URLs.DenyRegexps", got.URLs.DenyRegexps, want.URLs.DenyRegexps)
	if got.Domains.AllowAll != want.Domains.AllowAll ||
		got.IPs.AllowPrivate != want.IPs.AllowPrivate ||
		got.IPs.AllowRaw != want.IPs.AllowRaw ||
		got.IPs.AllowAll != want.IPs.AllowAll {
		t.Errorf("flags mismatch: got=(%+v,%+v) want=(%+v,%+v)", got.Domains, got.IPs, want.Domains, want.IPs)
	}
}

func assertSliceEq[T comparable](t *testing.T, name string, got, want []T) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Errorf("%s = %v, want %v", name, got, want)
	}
}

func TestMergeNetworkACLsAllowAll(t *testing.T) {
	scoped := permissions.NetworkACLConfig{
		Domains: permissions.DomainACLConfig{
			Allow: []string{"api.github.com"},
			Deny:  []string{"evil.example"},
		},
		IPs: permissions.IPACLConfig{
			Allow: []string{"93.184.216.0/24"},
			Deny:  []string{"93.184.216.5"},
		},
	}
	wide := permissions.MergeNetworkACLs(scoped, permissions.NetworkACLConfig{
		Domains: permissions.DomainACLConfig{AllowAll: true},
		IPs:     permissions.IPACLConfig{AllowAll: true},
	})
	if !wide.Domains.AllowAll || wide.Domains.Allow != nil {
		t.Errorf("expected cleared Domains.Allow with AllowAll, got %+v", wide.Domains)
	}
	if !wide.IPs.AllowAll || wide.IPs.Allow != nil {
		t.Errorf("expected cleared IPs.Allow with AllowAll, got %+v", wide.IPs)
	}
	if !slices.Equal(wide.Domains.Deny, []string{"evil.example"}) || !slices.Equal(wide.IPs.Deny, []string{"93.184.216.5"}) {
		t.Errorf("deny rules were lost during AllowAll merge: %+v", wide)
	}
}

func TestURLPrefixBoundary(t *testing.T) {
	for _, ok := range []string{"https://api.example.com/", "https://api.example.com/v1", "http://localhost:8080/"} {
		if err := (permissions.URLACLConfig{AllowPrefixes: []string{ok}}).Validate(); err != nil {
			t.Errorf("%q: %v", ok, err)
		}
	}
}

func TestNetworkACLConfigValidateErrors(t *testing.T) {
	for _, bad := range []permissions.NetworkACLConfig{
		{Domains: permissions.DomainACLConfig{Allow: []string{""}}},
		{IPs: permissions.IPACLConfig{Deny: []string{"x"}}},
		{Ports: permissions.PortACLConfig{Allow: []int{0}}},
		{URLs: permissions.URLACLConfig{DenyRegexps: []string{"["}}},
	} {
		if err := bad.Validate(); err == nil {
			t.Errorf("expected error for %+v", bad)
		}
	}
}

// An unrestricted ACL merged with a restricted one must stay unrestricted.
func TestMergeNetworkACLsPortsAndURLsAllowAll(t *testing.T) {
	open := permissions.NetworkACLConfig{
		Ports: permissions.PortACLConfig{AllowAll: true, Deny: []int{22}},
		URLs:  permissions.URLACLConfig{AllowAll: true, DenyRegexps: []string{`/admin`}},
	}
	narrow := permissions.NetworkACLConfig{
		Ports: permissions.PortACLConfig{Allow: []int{443}},
		URLs: permissions.URLACLConfig{
			AllowPrefixes: []string{"https://a.example/"},
			AllowRegexps:  []string{`^https://b\.example/`},
		},
	}
	for _, order := range [][]permissions.NetworkACLConfig{{open, narrow}, {narrow, open}} {
		m := permissions.MergeNetworkACLs(order...)
		if !m.Ports.AllowAll || m.Ports.Allow != nil || !slices.Equal(m.Ports.Deny, []int{22}) {
			t.Errorf("ports: %+v", m.Ports)
		}
		if !m.URLs.AllowAll || m.URLs.AllowPrefixes != nil || m.URLs.AllowRegexps != nil ||
			!slices.Equal(m.URLs.DenyRegexps, []string{`/admin`}) {
			t.Errorf("urls: %+v", m.URLs)
		}
	}
}

func TestNetACLUseChains(t *testing.T) {
	const spec = `
network:
  a: {domains: {allow: [a.example]}}
  b: {domains: {allow: [b.example]}}
permissions:
  inner: ["netacl('a')"]
  outer: ["use('inner')", "netacl('b')"]
allow:
  - name: x
    match: '^x$'
    permissions: ["use('outer')"]
`
	cfg, err := permissions.ParseYAML([]byte(spec))
	if err != nil {
		t.Fatal(err)
	}
	acls, err := cfg.NetworkACLs("x")
	if err != nil || len(acls) != 2 {
		t.Fatalf("%+v, %v", acls, err)
	}
	// Config.NetworkACLs and the compiled Decision must agree.
	pol, err := cfg.Compile(t.Context(), permissions.DefaultRegistry(), testRegistry())
	if err != nil {
		t.Fatal(err)
	}
	dec, err := pol.CheckAction(t.Context(), []string{"x"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	got := dec.NetACLs()
	if len(got) != len(acls) {
		t.Fatalf("decision %+v != config %+v", got, acls)
	}
	for i := range got {
		if !slices.Equal(got[i].Domains.Allow, acls[i].Domains.Allow) {
			t.Errorf("%d: decision %+v != config %+v", i, got[i], acls[i])
		}
	}
}

func TestNetACLConfigErrors(t *testing.T) {
	for _, tc := range []struct{ name, spec string }{
		{"negated use", "permissions:\n  p: []\nallow:\n  - name: x\n    match: x\n    permissions: [\"!use('p')\"]\n"},
		{"cycle", "permissions:\n  p: [\"use('q')\"]\n  q: [\"use('p')\"]\nallow:\n  - name: x\n    match: x\n    permissions: [\"use('p')\"]\n"},
		{"unknown use", "allow:\n  - name: x\n    match: x\n    permissions: [\"use('nope')\"]\n"},
		{"empty netacl", "allow:\n  - name: x\n    match: x\n    permissions: [\"netacl()\"]\n"},
		{"negated netacl", "network:\n  g: {}\nallow:\n  - name: x\n    match: x\n    permissions: [\"!netacl('g')\"]\n"},
		{"unknown netacl", "allow:\n  - name: x\n    match: x\n    permissions: [\"netacl('g')\"]\n"},
	} {
		cfg, err := permissions.ParseYAML([]byte(tc.spec))
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		if _, err := cfg.NetworkACLs("x"); err == nil {
			t.Errorf("%s: expected NetworkACLs error", tc.name)
		}
	}
}

func TestAddNetworkAndClone(t *testing.T) {
	var cfg permissions.Config
	if cfg.Clone().Network != nil {
		t.Error("Clone of a nil Network must stay nil")
	}
	acl := permissions.NetworkACLConfig{Domains: permissions.DomainACLConfig{Allow: []string{"a.example"}}}
	cfg.AddNetwork("a", acl)
	acl.Domains.Allow[0] = "changed"
	if cfg.Network["a"].Domains.Allow[0] != "a.example" {
		t.Error("AddNetwork aliased its argument")
	}
}
