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
		{AllowRegexps: []string{""}},
		{DenyRegexps: []string{"["}},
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
		!fromJSON.IPs.AllowPrivate || !fromJSON.IPs.AllowRaw {
		t.Errorf("JSON round-trip mismatch: %+v", fromJSON)
	}

	cloned := cfg.Clone()
	cloned.Domains.Allow[0] = "x"
	cloned.IPs.Allow[0] = "1.2.3.4"
	if cfg.Domains.Allow[0] != "api.example.com" || cfg.IPs.Allow[0] != "93.184.216.0/24" {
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
