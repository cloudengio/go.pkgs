// Copyright 2026 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

package permissions

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"
)

// RuleList holds compiled Permission instances evaluated uniformly for either
// a deny or an allow pass.
type RuleList struct {
	Rules []Permission
}

// Evaluate checks req against every rule matching req.Kind() in rl, returning
// true and the matching reason on the first match.
func (rl RuleList) Evaluate(ctx context.Context, req Request) (bool, string, error) {
	kind := req.Kind()
	for _, r := range rl.Rules {
		if r.Kind() != kind {
			continue
		}
		matched, reason, err := r.Match(ctx, req)
		if err != nil {
			return false, "", err
		}
		if matched {
			return true, reason, nil
		}
	}
	return false, "", nil
}

// PermissionSet holds the compiled deny and allow rules for an action or
// named permission set.
type PermissionSet struct {
	Deny  RuleList
	Allow RuleList
}

// Check evaluates req using the same Evaluate surface for Deny and then Allow:
// any Deny match denies the request; otherwise any Allow match permits it.
func (ps *PermissionSet) Check(ctx context.Context, req Request) (Decision, error) {
	if matched, reason, err := ps.Deny.Evaluate(ctx, req); err != nil {
		return Decision{}, err
	} else if matched {
		return Decision{Allowed: false, Reason: reason}, nil
	}
	if matched, reason, err := ps.Allow.Evaluate(ctx, req); err != nil {
		return Decision{}, err
	} else if matched {
		return Decision{Allowed: true, Reason: reason}, nil
	}
	return Decision{Allowed: false, Reason: "no matching allow rule"}, nil
}

// FilterEnv filters environ ("KEY=VALUE") by evaluating each variable name
// against Deny then Allow for KindEnv, and then applying any EnvSetter rules
// (such as env_set) in order.
func (ps *PermissionSet) FilterEnv(ctx context.Context, environ []string) ([]string, error) {
	kept := make(map[string]string)
	for _, entry := range environ {
		k, v, ok := strings.Cut(entry, "=")
		if !ok {
			continue
		}
		dec, err := ps.Check(ctx, EnvRequest{Name: k})
		if err != nil {
			return nil, err
		}
		if dec.Allowed {
			kept[k] = v
		}
	}
	for _, s := range Of[EnvSetter](ps.Allow.Rules) {
		s.ApplyEnv(kept)
	}
	keys := slices.Sorted(maps.Keys(kept))
	out := make([]string, len(keys))
	for i, k := range keys {
		out[i] = k + "=" + kept[k]
	}
	return out, nil
}

// Decision describes the outcome of Policy.CheckAction or PermissionSet.Check.
type Decision struct {
	Allowed bool
	Action  string       // matched action name, if any
	Argv    []string     // requested command line
	Env     []string     // resolved environment for Argv
	Reason  string       // explanation or matched rule
	Allow   []Permission // granted allow permissions for the matched action
	Deny    []Permission // deny permissions for the matched action
}

// Check evaluates req against the Allow and Deny permissions carried on d.
func (d Decision) Check(ctx context.Context, req Request) (Decision, error) {
	ps := PermissionSet{
		Deny:  RuleList{Rules: d.Deny},
		Allow: RuleList{Rules: d.Allow},
	}
	return ps.Check(ctx, req)
}

type compiledMatcher struct {
	command *regexp.Regexp
	program *regexp.Regexp
	args    []*regexp.Regexp
}

// compileToken compiles pattern so that it must match a whole argv token.
func compileToken(pattern string) (*regexp.Regexp, error) {
	return regexp.Compile(`^(?:` + pattern + `)$`)
}

// compileActionMatch compiles m. Command is an unanchored search over the
// joined command line, whereas Program and Args must each match a whole token.
func compileActionMatch(m ActionMatch) (compiledMatcher, error) {
	hasCmd := m.Command != ""
	hasStruct := m.Program != "" || m.Args != nil
	if !hasCmd && !hasStruct {
		return compiledMatcher{}, errors.New("action match must specify command or program/args")
	}
	if hasCmd && hasStruct {
		return compiledMatcher{}, errors.New("action match cannot specify both command and program/args")
	}
	var cm compiledMatcher
	if hasCmd {
		re, err := regexp.Compile(m.Command)
		if err != nil {
			return compiledMatcher{}, fmt.Errorf("invalid match.command %q: %w", m.Command, err)
		}
		cm.command = re
		return cm, nil
	}
	if m.Program == "" {
		return compiledMatcher{}, errors.New("action match.program must not be empty when args are specified")
	}
	re, err := compileToken(m.Program)
	if err != nil {
		return compiledMatcher{}, fmt.Errorf("invalid match.program %q: %w", m.Program, err)
	}
	cm.program = re
	if m.Args != nil {
		cm.args = make([]*regexp.Regexp, len(m.Args))
		for i, a := range m.Args {
			are, err := compileToken(a)
			if err != nil {
				return compiledMatcher{}, fmt.Errorf("invalid match.args[%d] %q: %w", i, a, err)
			}
			cm.args[i] = are
		}
	}
	return cm, nil
}

func (cm compiledMatcher) match(argv []string) bool {
	if len(argv) == 0 {
		return false
	}
	if cm.command != nil {
		return cm.command.MatchString(strings.Join(argv, " "))
	}
	if !cm.program.MatchString(argv[0]) {
		return false
	}
	if cm.args != nil {
		if len(argv)-1 != len(cm.args) {
			return false
		}
		for i, are := range cm.args {
			if !are.MatchString(argv[i+1]) {
				return false
			}
		}
	}
	return true
}

type compiledAction struct {
	name    string
	matcher compiledMatcher
	perms   *PermissionSet
}

// Policy is a compiled configuration ready to evaluate actions, environments,
// and system-interaction permissions.
type Policy struct {
	deny  []compiledAction
	allow []compiledAction
}

// Compile validates and compiles c against regs in order. If no registries are
// supplied, DefaultRegistry() and UnsupportedFuncs() are used, which is to say
// a program that enforces only the environment and action functions.
//
// The registries must between them provide every function in EssentialFuncs,
// or an error wrapping ErrMissingEssentialFuncs is returned before anything is
// compiled. The requirement is on the program rather than on the
// configuration: a program that cannot enforce the essential vocabulary should
// say so the first time it compiles anything, rather than at whichever
// configuration first happens to use it. A program with no means of enforcing
// part of it registers UnsupportedFuncs for those groups, and they are then
// refused explicitly instead of being unimplemented silently.
func (c *Config) Compile(ctx context.Context, regs ...*Registry) (*Policy, error) {
	if c == nil {
		return nil, errors.New("config must not be nil")
	}
	if len(regs) == 0 {
		regs = []*Registry{DefaultRegistry(), UnsupportedFuncs()}
	}
	if err := VerifyEssentialFuncs(regs...); err != nil {
		return nil, err
	}
	comp := &compiler{
		cfg:      c,
		regs:     regs,
		resolved: make(map[string]*PermissionSet),
		visiting: make(map[string]bool),
	}
	for _, name := range slices.Sorted(maps.Keys(c.Permissions)) {
		if _, err := comp.resolveNamed(ctx, name); err != nil {
			return nil, err
		}
	}
	seenNames := make(map[string]bool)
	deny, err := comp.compileActions(ctx, c.Deny, false, seenNames)
	if err != nil {
		return nil, err
	}
	allow, err := comp.compileActions(ctx, c.Allow, true, seenNames)
	if err != nil {
		return nil, err
	}
	return &Policy{deny: deny, allow: allow}, nil
}

type compiler struct {
	cfg      *Config
	regs     []*Registry
	resolved map[string]*PermissionSet
	visiting map[string]bool
}

func (comp *compiler) compileActions(ctx context.Context, specs []ActionSpec, withPerms bool, seenNames map[string]bool) ([]compiledAction, error) {
	out := make([]compiledAction, 0, len(specs))
	for i, spec := range specs {
		if spec.Name != "" {
			if seenNames[spec.Name] {
				return nil, fmt.Errorf("duplicate action name %q", spec.Name)
			}
			seenNames[spec.Name] = true
		}
		if !withPerms && len(spec.Permissions) > 0 {
			return nil, fmt.Errorf("action[%d] (%s): deny actions cannot have permissions", i, spec.Name)
		}
		matcher, err := compileActionMatch(spec.Match)
		if err != nil {
			return nil, fmt.Errorf("action[%d] (%s): %w", i, spec.Name, err)
		}
		var perms *PermissionSet
		if withPerms {
			perms, err = comp.compileList(ctx, spec.Permissions)
			if err != nil {
				return nil, fmt.Errorf("action[%d] (%s): %w", i, spec.Name, err)
			}
		}
		out = append(out, compiledAction{
			name:    spec.Name,
			matcher: matcher,
			perms:   perms,
		})
	}
	return out, nil
}

func (comp *compiler) resolveNamed(ctx context.Context, name string) (*PermissionSet, error) {
	if ps, ok := comp.resolved[name]; ok {
		return ps, nil
	}
	if comp.visiting[name] {
		return nil, fmt.Errorf("cyclic permission reference involving %q", name)
	}
	exprs, ok := comp.cfg.Permissions[name]
	if !ok {
		return nil, fmt.Errorf("unknown named permission %q", name)
	}
	comp.visiting[name] = true
	ps, err := comp.compileList(ctx, exprs)
	delete(comp.visiting, name)
	if err != nil {
		return nil, fmt.Errorf("permission %q: %w", name, err)
	}
	comp.resolved[name] = ps
	return ps, nil
}

func (comp *compiler) compileList(ctx context.Context, exprs []string) (*PermissionSet, error) {
	ps := &PermissionSet{}
	for _, raw := range exprs {
		expr, err := parseExpr(raw)
		if err != nil {
			return nil, err
		}
		if expr.name == "use" {
			if err := comp.compileUse(ctx, ps, expr, raw); err != nil {
				return nil, err
			}
			continue
		}
		perm, isDeny, err := comp.compilePermission(ctx, expr, raw)
		if err != nil {
			return nil, err
		}
		if isDeny {
			ps.Deny.Rules = append(ps.Deny.Rules, perm)
		} else {
			ps.Allow.Rules = append(ps.Allow.Rules, perm)
		}
	}
	return ps, nil
}

// compileUse appends the rules of the named permissions referenced by expr to ps.
func (comp *compiler) compileUse(ctx context.Context, ps *PermissionSet, expr parsedExpr, raw string) error {
	if expr.deny {
		return fmt.Errorf("cannot negate use(...) in %q", raw)
	}
	if len(expr.args) == 0 {
		return errors.New("use() requires at least one permission name")
	}
	for _, ref := range expr.args {
		sub, err := comp.resolveNamed(ctx, ref)
		if err != nil {
			return err
		}
		ps.Deny.Rules = append(ps.Deny.Rules, sub.Deny.Rules...)
		ps.Allow.Rules = append(ps.Allow.Rules, sub.Allow.Rules...)
	}
	return nil
}

// compilePermission creates the Permission for expr and reports whether it is
// a deny rule.
func (comp *compiler) compilePermission(ctx context.Context, expr parsedExpr, raw string) (Permission, bool, error) {
	funcName, funcArgs, err := resolveGlobCall(expr.name, expr.args)
	if err != nil {
		return nil, false, fmt.Errorf("%q: %w", raw, err)
	}
	factory := lookupFactory(funcName, comp.regs)
	if factory == nil {
		return nil, false, fmt.Errorf("unknown permission function %q in %q", funcName, raw)
	}
	anyArgs := make([]any, len(funcArgs))
	for i, a := range funcArgs {
		anyArgs[i] = a
	}
	perm, err := factory(ctx, anyArgs...)
	if err != nil {
		return nil, false, fmt.Errorf("%q: %w", raw, err)
	}
	if f, ok := essentialFunc(funcName); ok && perm.Kind() != f.Kind {
		return nil, false, fmt.Errorf("%q: %s must report kind %q, not %q", raw, expr.name, f.Kind, perm.Kind())
	}
	if _, ok := perm.(EnvSetter); ok && expr.deny {
		return nil, false, fmt.Errorf("cannot negate %s in %q", expr.name, raw)
	}
	isDeny := expr.deny
	if dd, ok := perm.(defaultDenier); ok && dd.defaultDeny() {
		isDeny = !isDeny
	}
	return perm, isDeny, nil
}

func resolveGlobCall(name string, args []string) (string, []string, error) {
	var target string
	switch name {
	case FuncReadGlob:
		target = FuncReadRegex
	case FuncWriteGlob:
		target = FuncWriteRegex
	case FuncExecGlob:
		target = FuncExecRegex
	default:
		return name, args, nil
	}
	if len(args) == 0 {
		return "", nil, fmt.Errorf("%s requires at least one glob argument", name)
	}
	regexArgs := make([]string, len(args))
	for i, a := range args {
		g, err := ParseFileGlob(a)
		if err != nil {
			return "", nil, err
		}
		regexArgs[i] = g.Regex()
	}
	return target, regexArgs, nil
}

// CheckAction evaluates argv against the policy's deny actions and then its
// allow actions, returning a Decision containing the requested Argv, filtered
// Env, and granted/denied Permission instances.
func (p *Policy) CheckAction(ctx context.Context, argv, environ []string) (Decision, error) {
	if act, ok := matchActions(p.deny, argv); ok {
		reason := "denied by a deny action"
		if act.name != "" {
			reason = fmt.Sprintf("denied by action %q", act.name)
		}
		return Decision{
			Allowed: false,
			Action:  act.name,
			Argv:    slices.Clone(argv),
			Reason:  reason,
		}, nil
	}
	if act, ok := matchActions(p.allow, argv); ok {
		env, err := act.perms.FilterEnv(ctx, environ)
		if err != nil {
			return Decision{}, err
		}
		return Decision{
			Allowed: true,
			Action:  act.name,
			Argv:    slices.Clone(argv),
			Env:     env,
			Allow:   slices.Clone(act.perms.Allow.Rules),
			Deny:    slices.Clone(act.perms.Deny.Rules),
		}, nil
	}
	return Decision{
		Allowed: false,
		Argv:    slices.Clone(argv),
		Reason:  "no matching allow action",
	}, nil
}

func matchActions(actions []compiledAction, argv []string) (compiledAction, bool) {
	for _, a := range actions {
		if a.matcher.match(argv) {
			return a, true
		}
	}
	return compiledAction{}, false
}
