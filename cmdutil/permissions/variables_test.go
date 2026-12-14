// Copyright 2026 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

package permissions_test

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	"cloudeng.io/cmdutil/permissions"
)

const variablesYAML = `
variables:
  root: /srv/app
  data: ${root}/data       # refers to another variable.
  prog: mytool
deny:
  - name: no-delete
    match:
      program: '^/bin/rm$'
      args: ['^${root}/.*$']
allow:
  - name: tool
    match: '^$prog\s+run(\s+.*)?$'
    permissions:
      - env_set('DATA=${data}')
      - env_set('PRICE=$5 and $${root}')
      - read_glob('${data}/**')
  - name: end
    match: '^ls$'
`

func TestVariables(t *testing.T) {
	cfg, err := permissions.ParseYAML([]byte(variablesYAML))
	if err != nil {
		t.Fatal(err)
	}
	before := *cfg
	pol, err := compile(t.Context(), cfg, permissions.AccessFuncs())
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(before, *cfg) || cfg.Allow[0].Permissions[0] != "env_set('DATA=${data}')" {
		t.Error("Compile changed the configuration")
	}
	dec, err := pol.CheckAction(t.Context(), []string{"mytool", "run"}, nil)
	if err != nil || !dec.Allowed() {
		t.Fatalf("got %v, %v", dec, err)
	}
	env := dec.Env()
	slices.Sort(env)
	// $5 is not a variable and is left alone, and $${root} is a $ and the value.
	if want := []string{"DATA=/srv/app/data", "PRICE=$5 and $/srv/app"}; !slices.Equal(env, want) {
		t.Errorf("got %v, want %v", env, want)
	}
	// The $ that ends a pattern is not a reference.
	if dec, err := pol.CheckAction(t.Context(), []string{"ls"}, nil); err != nil || !dec.Allowed() {
		t.Errorf("got %v, %v", dec, err)
	}
	if dec, err := pol.CheckAction(t.Context(), []string{"ls", "x"}, nil); err != nil || dec.Allowed() {
		t.Errorf("got %v, %v", dec, err)
	}
	// The variable in the args of a deny rule is expanded.
	if dec, err := pol.CheckAction(t.Context(), []string{"/bin/rm", "/srv/app/x"}, nil); err != nil || dec.Allowed() || dec.Action() != "no-delete" {
		t.Errorf("got %v, %v", dec, err)
	}
}

func TestVariablesJSONAndNetwork(t *testing.T) {
	const spec = `{
  "variables": {"host": "api.example.com", "port": "8080"},
  "network": {"web": {"domains": {"allow": ["${host}"]}, "urls": {"allow_prefixes": ["https://${host}/"]}}},
  "permissions": {"net": ["netacl('web')", "net_connect('${host}:${port}')"]},
  "allow": [{"match": "^fetch$", "permissions": ["use('net')"]}]
}`
	cfg, err := permissions.ParseJSON([]byte(spec))
	if err != nil {
		t.Fatal(err)
	}
	pol, err := compile(t.Context(), cfg, permissions.AccessFuncs())
	if err != nil {
		t.Fatal(err)
	}
	dec, err := pol.CheckAction(t.Context(), []string{"fetch"}, nil)
	if err != nil || !dec.Allowed() {
		t.Fatalf("got %v, %v", dec, err)
	}
	if got := cfg.Network["web"].Domains.Allow[0]; got != "${host}" {
		t.Errorf("the configuration was changed: %v", got)
	}
}

func TestVariablesErrors(t *testing.T) {
	for _, tc := range []struct{ spec, want string }{
		{"variables: {a: '${b}', b: '${a}'}\n", "refers to itself"},
		{"variables: {a: '${a}x'}\n", "refers to itself"},
		{"variables: {'bad-name': x}\n", "invalid name"},
		{"variables: {'': x}\n", "invalid name"},
	} {
		cfg, err := permissions.ParseYAML([]byte(tc.spec))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := compile(t.Context(), cfg, permissions.AccessFuncs()); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%q: got %v, want %q", tc.spec, err, tc.want)
		}
	}
}
