// Copyright 2026 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

package permissions_test

import (
	"context"
	"fmt"
	"regexp"

	"cloudeng.io/cmdutil/cmdjson"
	"cloudeng.io/cmdutil/cmdyaml"
	"cloudeng.io/cmdutil/permissions"
	"cloudeng.io/cmdutil/registry"
)

func ExamplePolicy_CheckAction() {
	const spec = `
permissions:
  go-env:
    - env_allow('^PATH$', '^GOPATH$')
    - env_rm('^AWS_.*$')

actions:
  deny:
    - name: no-push
      match: '^git\s+push\b'
  allow:
    - name: inspect
      match: '^mytool\s+inspect(\s+.*)?$'
      permissions:
        - use('go-env')
        - action('^git\s+status$')
        - env_set('MODE=sandboxed')
`
	ctx := context.Background()
	cfg, err := permissions.ParseYAML([]byte(spec))
	if err != nil {
		panic(err)
	}
	pol, err := cfg.Compile(ctx, permissions.DefaultRegistry(), permissions.UnsupportedFuncs())
	if err != nil {
		panic(err)
	}

	hostEnv := []string{"PATH=/usr/bin", "GOPATH=/go", "AWS_SECRET=secret", "OTHER=ignored"}
	dec, err := pol.CheckAction(ctx, []string{"mytool", "inspect", "."}, hostEnv)
	if err != nil {
		panic(err)
	}
	fmt.Println("allowed:", dec.Allowed, "action:", dec.Action, "env:", dec.Env)

	child, err := dec.Check(ctx, permissions.ActionRequest{Argv: []string{"git", "status"}})
	if err != nil {
		panic(err)
	}
	fmt.Println("git status allowed:", child.Allowed)

	denied, err := pol.CheckAction(ctx, []string{"git", "push", "origin"}, hostEnv)
	if err != nil {
		panic(err)
	}
	fmt.Println("git push allowed:", denied.Allowed, "reason:", denied.Reason)

	// Output:
	// allowed: true action: inspect env: [GOPATH=/go MODE=sandboxed PATH=/usr/bin]
	// git status allowed: true
	// git push allowed: false reason: denied by action "no-push"
}

type exampleNetReq struct{ Host string }

func (exampleNetReq) Kind() string { return "net" }

type exampleNetPerm struct {
	re *regexp.Regexp
}

func (p *exampleNetPerm) Kind() string { return "net" }
func (p *exampleNetPerm) Match(_ context.Context, req permissions.Request) (bool, string, error) {
	if r, ok := req.(exampleNetReq); ok && p.re.MatchString(r.Host) {
		return true, p.re.String(), nil
	}
	return false, "", nil
}
func (p *exampleNetPerm) Pattern() string { return p.re.String() }

func newExampleNetPerm(_ context.Context, args ...any) (*exampleNetPerm, error) {
	pats := registry.ConvertAnyArgs[string](args...)
	re, err := regexp.Compile(pats[0])
	if err != nil {
		return nil, err
	}
	return &exampleNetPerm{re: re}, nil
}

func ExampleRegister() {
	const spec = `
actions:
  allow:
    - match: '^fetch\b'
      permissions:
        - env_allow('^PATH$')
        - net('^api\.github\.com$')
        - '!net("^169\\.254\\.")'
`
	ctx := context.Background()
	cfg, err := permissions.ParseYAML([]byte(spec))
	if err != nil {
		panic(err)
	}

	custom := &permissions.Registry{}
	permissions.Register(custom, "net", newExampleNetPerm)

	pol, err := cfg.Compile(ctx, permissions.DefaultRegistry(), custom, permissions.UnsupportedFuncs())
	if err != nil {
		panic(err)
	}
	dec, err := pol.CheckAction(ctx, []string{"fetch"}, []string{"PATH=/usr/bin"})
	if err != nil {
		panic(err)
	}
	for _, p := range permissions.AllowOf[*exampleNetPerm](dec) {
		fmt.Println("allow:", p.Pattern())
	}
	for _, p := range permissions.DenyOf[*exampleNetPerm](dec) {
		fmt.Println("deny:", p.Pattern())
	}

	// Output:
	// allow: ^api\.github\.com$
	// deny: ^169\.254\.
}

func ExampleParseJSON() {
	const spec = `{"actions":{"allow":[{"match":"^echo\\b","permissions":["env_set('ROOT=${ROOT}')"]}]}}`
	ctx := context.Background()
	cfg, err := permissions.ParseJSON([]byte(spec), cmdjson.WithExpandMapping(func(k string) string {
		if k == "ROOT" {
			return "/workspace"
		}
		return ""
	}))
	if err != nil {
		panic(err)
	}
	pol, err := cfg.Compile(ctx, permissions.DefaultRegistry(), permissions.UnsupportedFuncs())
	if err != nil {
		panic(err)
	}
	dec, err := pol.CheckAction(ctx, []string{"echo", "hi"}, nil)
	if err != nil {
		panic(err)
	}
	fmt.Println("env:", dec.Env)

	// Output:
	// env: [ROOT=/workspace]
}

func ExampleParseYAML_expandMapping() {
	const spec = `
actions:
  allow:
    - match: '^build\b'
      permissions:
        - env_set('WORKDIR=${WORKDIR}')
`
	ctx := context.Background()
	cfg, err := permissions.ParseYAML([]byte(spec), cmdyaml.WithExpandMapping(func(k string) string {
		if k == "WORKDIR" {
			return "/tmp/work"
		}
		return ""
	}))
	if err != nil {
		panic(err)
	}
	pol, err := cfg.Compile(ctx, permissions.DefaultRegistry(), permissions.UnsupportedFuncs())
	if err != nil {
		panic(err)
	}
	dec, err := pol.CheckAction(ctx, []string{"build"}, nil)
	if err != nil {
		panic(err)
	}
	fmt.Println("env:", dec.Env)

	// Output:
	// env: [WORKDIR=/tmp/work]
}
