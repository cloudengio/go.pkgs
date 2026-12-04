// Copyright 2026 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

package permissions

import (
	"context"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"

	"cloudeng.io/cmdutil/envfile"
)

const (
	// KindAction is the Request/Permission kind for child action invocations.
	KindAction = "action"
)

// The canonical names of the essential action permission function and the
// built-in environment functions. FuncAction is part of the essential
// vocabulary implemented externally; the FuncEnv* functions are handled
// directly by Config.Compile and Policy.CheckAction.
const (
	FuncAction    = "action"
	FuncEnvNew    = "env_new"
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

type envOp func(host, current map[string]string)

func isEnvFunc(name string) bool {
	switch name {
	case FuncEnvNew, FuncEnvAllow, FuncEnvRemove, FuncEnvSet, FuncEnvFile:
		return true
	}
	return false
}

func compileEnvOp(ctx context.Context, expr parsedExpr, raw string) (envOp, error) {
	if expr.deny {
		return nil, fmt.Errorf("cannot negate %s in %q", expr.name, raw)
	}
	switch expr.name {
	case FuncEnvNew:
		if len(expr.args) != 0 {
			return nil, fmt.Errorf("%q: %s takes no arguments", raw, expr.name)
		}
		return func(_, current map[string]string) {
			clear(current)
		}, nil
	case FuncEnvAllow:
		regexps, err := compileEnvRegexps(FuncEnvAllow, expr.args)
		if err != nil {
			return nil, fmt.Errorf("%q: %w", raw, err)
		}
		return func(host, current map[string]string) {
			for k, v := range host {
				if matchAnyRegexp(regexps, k) {
					current[k] = v
				}
			}
		}, nil
	case FuncEnvRemove:
		regexps, err := compileEnvRegexps(FuncEnvRemove, expr.args)
		if err != nil {
			return nil, fmt.Errorf("%q: %w", raw, err)
		}
		return func(_, current map[string]string) {
			for k := range current {
				if matchAnyRegexp(regexps, k) {
					delete(current, k)
				}
			}
		}, nil
	case FuncEnvSet:
		return compileEnvSet(expr.args, raw)
	case FuncEnvFile:
		return compileEnvFile(ctx, expr.args, raw)
	default:
		return nil, fmt.Errorf("unknown env function %q in %q", expr.name, raw)
	}
}

func compileEnvSet(args []string, raw string) (envOp, error) {
	if len(args) == 0 {
		return nil, fmt.Errorf("%q: env_set requires at least one KEY=VALUE argument", raw)
	}
	vars := make(map[string]string, len(args))
	for _, s := range args {
		k, v, ok := strings.Cut(s, "=")
		if !ok || k == "" {
			return nil, fmt.Errorf("%q: env_set: invalid entry %q: expected KEY=VALUE", raw, s)
		}
		vars[k] = v
	}
	return func(_, current map[string]string) {
		maps.Copy(current, vars)
	}, nil
}

func compileEnvFile(ctx context.Context, args []string, raw string) (envOp, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if len(args) == 0 {
		return nil, fmt.Errorf("%q: env_file requires at least one filename argument", raw)
	}
	vars := make(map[string]string)
	for _, f := range args {
		parsed, err := envfile.ParseFile(f)
		if err != nil {
			return nil, fmt.Errorf("%q: env_file %q: %w", raw, f, err)
		}
		maps.Copy(vars, parsed)
	}
	return func(_, current map[string]string) {
		maps.Copy(current, vars)
	}, nil
}

func compileEnvRegexps(name string, patterns []string) ([]*regexp.Regexp, error) {
	if len(patterns) == 0 {
		return nil, fmt.Errorf("%s requires at least one regex argument", name)
	}
	regexps := make([]*regexp.Regexp, len(patterns))
	for i, p := range patterns {
		if p == "" {
			return nil, fmt.Errorf("%s: empty regex", name)
		}
		re, err := regexp.Compile(p)
		if err != nil {
			return nil, fmt.Errorf("%s: invalid regex %q: %w", name, p, err)
		}
		regexps[i] = re
	}
	return regexps, nil
}

func matchAnyRegexp(regexps []*regexp.Regexp, s string) bool {
	for _, re := range regexps {
		if re.MatchString(s) {
			return true
		}
	}
	return false
}

func applyEnvOps(ops []envOp, environ []string) []string {
	host := make(map[string]string, len(environ))
	current := make(map[string]string, len(environ))
	for _, entry := range environ {
		k, v, ok := strings.Cut(entry, "=")
		if !ok {
			continue
		}
		host[k] = v
		current[k] = v
	}
	for _, op := range ops {
		op(host, current)
	}
	if len(current) == 0 {
		return nil
	}
	keys := slices.Sorted(maps.Keys(current))
	out := make([]string, len(keys))
	for i, k := range keys {
		out[i] = k + "=" + current[k]
	}
	return out
}
