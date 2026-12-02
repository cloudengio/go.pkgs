// Copyright 2026 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

package permissions

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"cloudeng.io/cmdutil/envfile"
	"cloudeng.io/cmdutil/registry"
)

const (
	// KindAction is the Request/Permission kind for child action invocations.
	KindAction = "action"
	// KindEnv is the Request/Permission kind for environment variables.
	KindEnv = "env"
)

// ActionRequest checks whether invoking Argv (or a named action) is permitted.
type ActionRequest struct {
	Name string
	Argv []string
}

// Kind returns KindAction.
func (ActionRequest) Kind() string { return KindAction }

// EnvRequest checks whether an environment variable named Name is permitted.
type EnvRequest struct{ Name string }

// Kind returns KindEnv.
func (EnvRequest) Kind() string { return KindEnv }

type defaultDenier interface {
	defaultDeny() bool
}

// EnvSetter is optionally implemented by Permission types that inject or
// override environment variables when filtering an action's environment.
type EnvSetter interface {
	ApplyEnv(env map[string]string)
}

type regexpRuleSet struct {
	patterns []string
	regexps  []*regexp.Regexp
}

func compileRegexps(name string, args ...any) (regexpRuleSet, error) {
	patterns := registry.ConvertAnyArgs[string](args...)
	if len(patterns) == 0 {
		return regexpRuleSet{}, fmt.Errorf("%s requires at least one regex argument", name)
	}
	regexps := make([]*regexp.Regexp, len(patterns))
	for i, p := range patterns {
		re, err := regexp.Compile(p)
		if err != nil {
			return regexpRuleSet{}, fmt.Errorf("%s: invalid regex %q: %w", name, p, err)
		}
		regexps[i] = re
	}
	return regexpRuleSet{patterns: patterns, regexps: regexps}, nil
}

// Patterns returns a copy of the configured regular expression strings.
func (r regexpRuleSet) Patterns() []string {
	return slices.Clone(r.patterns)
}

// Regexps returns a copy of the compiled regular expressions.
func (r regexpRuleSet) Regexps() []*regexp.Regexp {
	return slices.Clone(r.regexps)
}

func (r regexpRuleSet) matchAny(s string) (bool, string) {
	for i, re := range r.regexps {
		if re.MatchString(s) {
			return true, r.patterns[i]
		}
	}
	return false, ""
}

// ActionPermission matches ActionRequest command lines or action names.
type ActionPermission struct{ regexpRuleSet }

// Kind returns KindAction.
func (*ActionPermission) Kind() string { return KindAction }

// Match reports whether req.Name or strings.Join(req.Argv, " ") matches any
// configured regex.
func (p *ActionPermission) Match(_ context.Context, req Request) (bool, string, error) {
	r, ok := req.(ActionRequest)
	if !ok {
		return false, "", nil
	}
	if r.Name != "" {
		if matched, pat := p.matchAny(r.Name); matched {
			return true, pat, nil
		}
	}
	if len(r.Argv) > 0 {
		if matched, pat := p.matchAny(strings.Join(r.Argv, " ")); matched {
			return true, pat, nil
		}
	}
	return false, "", nil
}

// EnvAllowPermission matches EnvRequest names to include from the host env.
type EnvAllowPermission struct{ regexpRuleSet }

// Kind returns KindEnv.
func (*EnvAllowPermission) Kind() string { return KindEnv }

// Match reports whether req.Name matches any configured regex.
func (p *EnvAllowPermission) Match(_ context.Context, req Request) (bool, string, error) {
	r, ok := req.(EnvRequest)
	if !ok {
		return false, "", nil
	}
	ok, pat := p.matchAny(r.Name)
	return ok, pat, nil
}

// EnvRemovePermission matches EnvRequest names to strip from the environment.
type EnvRemovePermission struct{ regexpRuleSet }

// Kind returns KindEnv.
func (*EnvRemovePermission) Kind() string { return KindEnv }

func (*EnvRemovePermission) defaultDeny() bool { return true }

// Match reports whether req.Name matches any configured regex.
func (p *EnvRemovePermission) Match(_ context.Context, req Request) (bool, string, error) {
	r, ok := req.(EnvRequest)
	if !ok {
		return false, "", nil
	}
	ok, pat := p.matchAny(r.Name)
	return ok, pat, nil
}

type envPair struct {
	key, val string
}

// EnvSetPermission sets explicit KEY=VALUE environment entries for an action.
type EnvSetPermission struct {
	pairs []envPair
}

// Kind returns KindEnv.
func (*EnvSetPermission) Kind() string { return KindEnv }

// Match returns false; EnvSetPermission applies explicit values via ApplyEnv.
func (*EnvSetPermission) Match(context.Context, Request) (bool, string, error) {
	return false, "", nil
}

// ApplyEnv sets all configured KEY=VALUE pairs in env.
func (p *EnvSetPermission) ApplyEnv(env map[string]string) {
	for _, kv := range p.pairs {
		env[kv.key] = kv.val
	}
}

// Vars returns a copy of the configured KEY=VALUE map.
func (p *EnvSetPermission) Vars() map[string]string {
	out := make(map[string]string, len(p.pairs))
	for _, kv := range p.pairs {
		out[kv.key] = kv.val
	}
	return out
}

func newActionPerm(_ context.Context, args ...any) (*ActionPermission, error) {
	rs, err := compileRegexps("action", args...)
	if err != nil {
		return nil, err
	}
	return &ActionPermission{regexpRuleSet: rs}, nil
}

func newEnvAllow(_ context.Context, args ...any) (*EnvAllowPermission, error) {
	rs, err := compileRegexps("env_allow", args...)
	if err != nil {
		return nil, err
	}
	return &EnvAllowPermission{regexpRuleSet: rs}, nil
}

func newEnvRemove(_ context.Context, args ...any) (*EnvRemovePermission, error) {
	rs, err := compileRegexps("env_rm", args...)
	if err != nil {
		return nil, err
	}
	return &EnvRemovePermission{regexpRuleSet: rs}, nil
}

func newEnvSet(_ context.Context, args ...any) (*EnvSetPermission, error) {
	raw := registry.ConvertAnyArgs[string](args...)
	if len(raw) == 0 {
		return nil, fmt.Errorf("env_set requires at least one KEY=VALUE argument")
	}
	pairs := make([]envPair, len(raw))
	for i, s := range raw {
		k, v, ok := strings.Cut(s, "=")
		if !ok || k == "" {
			return nil, fmt.Errorf("env_set: invalid entry %q: expected KEY=VALUE", s)
		}
		pairs[i] = envPair{key: k, val: v}
	}
	return &EnvSetPermission{pairs: pairs}, nil
}

// EnvFilePermission loads environment variables from one or more .env files
// using cmdutil/envfile.
type EnvFilePermission struct {
	files []string
	vars  map[string]string
}

// Kind returns KindEnv.
func (*EnvFilePermission) Kind() string { return KindEnv }

// Match returns false; EnvFilePermission applies loaded values via ApplyEnv.
func (*EnvFilePermission) Match(context.Context, Request) (bool, string, error) {
	return false, "", nil
}

// ApplyEnv sets all variables loaded from the configured .env files in env.
func (p *EnvFilePermission) ApplyEnv(env map[string]string) {
	for k, v := range p.vars {
		env[k] = v
	}
}

// Files returns a copy of the configured .env file paths.
func (p *EnvFilePermission) Files() []string {
	return slices.Clone(p.files)
}

// Vars returns a copy of the variables loaded from the .env files.
func (p *EnvFilePermission) Vars() map[string]string {
	out := make(map[string]string, len(p.vars))
	for k, v := range p.vars {
		out[k] = v
	}
	return out
}

func newEnvFile(_ context.Context, args ...any) (*EnvFilePermission, error) {
	files := registry.ConvertAnyArgs[string](args...)
	if len(files) == 0 {
		return nil, fmt.Errorf("env_file requires at least one filename argument")
	}
	vars := make(map[string]string)
	for _, f := range files {
		parsed, err := envfile.ParseFile(f)
		if err != nil {
			return nil, fmt.Errorf("env_file %q: %w", f, err)
		}
		for k, v := range parsed {
			vars[k] = v
		}
	}
	return &EnvFilePermission{files: files, vars: vars}, nil
}

func init() {
	Register(defaultRegistry, "action", newActionPerm)
	Register(defaultRegistry, "env_allow", newEnvAllow)
	Register(defaultRegistry, "env_rm", newEnvRemove)
	Register(defaultRegistry, "env_set", newEnvSet)
	Register(defaultRegistry, "env_file", newEnvFile)
}
