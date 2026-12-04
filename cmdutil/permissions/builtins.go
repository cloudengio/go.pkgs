// Copyright 2026 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

package permissions

import (
	"context"
	"fmt"
	"maps"
	"path/filepath"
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

// The canonical names of the permission functions this package implements
// itself, which DefaultRegistry provides. They are part of the essential
// vocabulary like the rest, so that a program compiling a configuration
// without DefaultRegistry is told which functions it is missing rather than
// reporting them as unknown when a configuration uses one. See EssentialFuncs.
const (
	FuncAction    = "action"
	FuncEnvAllow  = "env_allow"
	FuncEnvRemove = "env_rm"
	FuncEnvSet    = "env_set"
	FuncEnvFile   = "env_file"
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
		if p == "" {
			return regexpRuleSet{}, fmt.Errorf("%s: empty regex", name)
		}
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

func (r regexpRuleSet) matchEnv(req Request) (bool, string, error) {
	e, ok := req.(EnvRequest)
	if !ok {
		return false, "", nil
	}
	ok, pat := r.matchAny(e.Name)
	return ok, pat, nil
}

// ActionPermission matches ActionRequest command lines or action names. As
// for all regular expression permissions, patterns are unanchored searches:
// use ^ and $ to match whole names. Empty patterns are rejected.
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
	return p.matchEnv(req)
}

// EnvRemovePermission matches EnvRequest names to strip from the environment.
type EnvRemovePermission struct{ regexpRuleSet }

// Kind returns KindEnv.
func (*EnvRemovePermission) Kind() string { return KindEnv }

func (*EnvRemovePermission) defaultDeny() bool { return true }

// Match reports whether req.Name matches any configured regex.
func (p *EnvRemovePermission) Match(_ context.Context, req Request) (bool, string, error) {
	return p.matchEnv(req)
}

// EnvSetPermission sets explicit KEY=VALUE environment entries for an action.
type EnvSetPermission struct {
	vars map[string]string
}

// Kind returns KindEnv.
func (*EnvSetPermission) Kind() string { return KindEnv }

// Match returns false; EnvSetPermission applies explicit values via ApplyEnv.
func (*EnvSetPermission) Match(context.Context, Request) (bool, string, error) {
	return false, "", nil
}

// ApplyEnv sets all configured KEY=VALUE pairs in env.
func (p *EnvSetPermission) ApplyEnv(env map[string]string) {
	maps.Copy(env, p.vars)
}

// Vars returns a copy of the configured KEY=VALUE map.
func (p *EnvSetPermission) Vars() map[string]string {
	return maps.Clone(p.vars)
}

// newRegexpPerm returns a factory that compiles its arguments, which must be
// non-empty regular expressions, and wraps them using wrap.
func newRegexpPerm[T Permission](name string, wrap func(regexpRuleSet) T) registry.New[T] {
	return func(_ context.Context, args ...any) (T, error) {
		rs, err := compileRegexps(name, args...)
		if err != nil {
			var zero T
			return zero, err
		}
		return wrap(rs), nil
	}
}

var (
	newActionPerm = newRegexpPerm("action", func(rs regexpRuleSet) *ActionPermission {
		return &ActionPermission{rs}
	})
	newEnvAllow = newRegexpPerm("env_allow", func(rs regexpRuleSet) *EnvAllowPermission {
		return &EnvAllowPermission{rs}
	})
	newEnvRemove = newRegexpPerm("env_rm", func(rs regexpRuleSet) *EnvRemovePermission {
		return &EnvRemovePermission{rs}
	})
)

func newEnvSet(_ context.Context, args ...any) (*EnvSetPermission, error) {
	raw := registry.ConvertAnyArgs[string](args...)
	if len(raw) == 0 {
		return nil, fmt.Errorf("env_set requires at least one KEY=VALUE argument")
	}
	vars := make(map[string]string, len(raw))
	for _, s := range raw {
		k, v, ok := strings.Cut(s, "=")
		if !ok || k == "" {
			return nil, fmt.Errorf("env_set: invalid entry %q: expected KEY=VALUE", s)
		}
		vars[k] = v
	}
	return &EnvSetPermission{vars: vars}, nil
}

// EnvFilePermission loads environment variables from one or more .env files
// using cmdutil/envfile. The files are read once, when the configuration is
// compiled, so later changes to them are not seen by the resulting Policy.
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
	maps.Copy(env, p.vars)
}

// Files returns a copy of the configured .env file paths.
func (p *EnvFilePermission) Files() []string {
	return slices.Clone(p.files)
}

// Vars returns a copy of the variables loaded from the .env files.
func (p *EnvFilePermission) Vars() map[string]string {
	return maps.Clone(p.vars)
}

func newEnvFile(ctx context.Context, args ...any) (*EnvFilePermission, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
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
		maps.Copy(vars, parsed)
	}
	return &EnvFilePermission{files: files, vars: vars}, nil
}

// FileRegexPermission matches FileRequest paths (for KindFileRead or
// KindFileWrite) against compiled regular expressions.
type FileRegexPermission struct {
	op string
	regexpRuleSet
}

// Kind returns the file operation kind (KindFileRead or KindFileWrite).
func (p *FileRegexPermission) Kind() string { return p.op }

// Match reports whether filepath.Clean(req.Path) matches any configured regex
// when req is a FileRequest with matching Op.
func (p *FileRegexPermission) Match(_ context.Context, req Request) (bool, string, error) {
	r, ok := req.(FileRequest)
	if !ok || r.Op != p.op {
		return false, "", nil
	}
	matched, pat := p.matchAny(filepath.Clean(r.Path))
	return matched, pat, nil
}

func newFileRegex(name, op string, args ...any) (*FileRegexPermission, error) {
	rs, err := compileRegexps(name, args...)
	if err != nil {
		return nil, err
	}
	return &FileRegexPermission{op: op, regexpRuleSet: rs}, nil
}

func newReadRegex(_ context.Context, args ...any) (*FileRegexPermission, error) {
	return newFileRegex(FuncReadRegex, KindFileRead, args...)
}

func newWriteRegex(_ context.Context, args ...any) (*FileRegexPermission, error) {
	return newFileRegex(FuncWriteRegex, KindFileWrite, args...)
}

func newExecRegex(_ context.Context, args ...any) (*FileRegexPermission, error) {
	return newFileRegex(FuncExecRegex, KindFileExec, args...)
}

func newFileGlob(name, op string, args ...any) (*FileRegexPermission, error) {
	raw := registry.ConvertAnyArgs[string](args...)
	if len(raw) == 0 {
		return nil, fmt.Errorf("%s requires at least one glob argument", name)
	}
	regexArgs := make([]any, len(raw))
	for i, s := range raw {
		g, err := ParseFileGlob(s)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
		regexArgs[i] = g.Regex()
	}
	return newFileRegex(name, op, regexArgs...)
}

func newReadGlob(_ context.Context, args ...any) (*FileRegexPermission, error) {
	return newFileGlob(FuncReadGlob, KindFileRead, args...)
}

func newWriteGlob(_ context.Context, args ...any) (*FileRegexPermission, error) {
	return newFileGlob(FuncWriteGlob, KindFileWrite, args...)
}

func newExecGlob(_ context.Context, args ...any) (*FileRegexPermission, error) {
	return newFileGlob(FuncExecGlob, KindFileExec, args...)
}

func init() {
	Register(defaultRegistry, FuncAction, newActionPerm)
	Register(defaultRegistry, FuncEnvAllow, newEnvAllow)
	Register(defaultRegistry, FuncEnvRemove, newEnvRemove)
	Register(defaultRegistry, FuncEnvSet, newEnvSet)
	Register(defaultRegistry, FuncEnvFile, newEnvFile)
	Register(defaultRegistry, FuncReadRegex, newReadRegex)
	Register(defaultRegistry, FuncWriteRegex, newWriteRegex)
	Register(defaultRegistry, FuncExecRegex, newExecRegex)
	Register(defaultRegistry, FuncReadGlob, newReadGlob)
	Register(defaultRegistry, FuncWriteGlob, newWriteGlob)
	Register(defaultRegistry, FuncExecGlob, newExecGlob)
}
