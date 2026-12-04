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
	"sync/atomic"
)

var grantsEnabled atomic.Bool

func init() {
	grantsEnabled.Store(true)
}

// KillSwitch permanently disables all permission grants for the remainder of the
// process. Once called, Decision.Allowed returns false, Decision.Allow returns
// nil, Decision.Env returns nil, and Decision.Permits denies all requests.
func KillSwitch() {
	grantsEnabled.Store(false)
}

// KillSwitchActive reports whether KillSwitch has been activated.
func KillSwitchActive() bool {
	return !grantsEnabled.Load()
}

type noCopy struct{}

func (*noCopy) Lock()   {}
func (*noCopy) Unlock() {}

type ruleList []Permission

func (rl ruleList) evaluate(ctx context.Context, req Request) (bool, string, error) {
	kind := req.Kind()
	for _, r := range rl {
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

type permissionSet struct {
	deny  ruleList
	allow ruleList
}

func evaluatePermissionRules(ctx context.Context, deny, allow ruleList, req Request) (bool, string, error) {
	if matched, reason, err := deny.evaluate(ctx, req); err != nil {
		return false, "", err
	} else if matched {
		return false, reason, nil
	}
	if matched, reason, err := allow.evaluate(ctx, req); err != nil {
		return false, "", err
	} else if matched {
		return true, reason, nil
	}
	return false, "no matching allow rule", nil
}

func (ps *permissionSet) filterEnv(ctx context.Context, environ []string) ([]string, error) {
	kept := make(map[string]string)
	for _, entry := range environ {
		k, v, ok := strings.Cut(entry, "=")
		if !ok {
			continue
		}
		allowed, _, err := evaluatePermissionRules(ctx, ps.deny, ps.allow, EnvRequest{Name: k})
		if err != nil {
			return nil, err
		}
		if allowed {
			kept[k] = v
		}
	}
	for _, s := range Of[EnvSetter](ps.allow) {
		s.ApplyEnv(kept)
	}
	keys := slices.Sorted(maps.Keys(kept))
	out := make([]string, len(keys))
	for i, k := range keys {
		out[i] = k + "=" + kept[k]
	}
	return out, nil
}

// The methods of a Decision, each of which may be called once.
const (
	useAllowed uint32 = 1 << iota
	useAction
	useArgv
	useEnv
	useReason
	useAllow
	useDeny
	usePermits
	// useState are the methods that return what is needed to act on a decision,
	// using any of them makes the decision unusable. Allowed, Action and Reason
	// are informational.
	useState = useArgv | useEnv | useAllow | useDeny | usePermits
)

// Decision describes the outcome of Policy.CheckAction. It is opaque and
// non-copyable, and the methods that are essential to running an action
// (Argv, Env, Allow, Deny, Permits) can only be called once each, the
// other methods (Allowed, Action, Reason) are considered
// informational and can be called multiple times as can Expired.
// Second and subsequent calls to an 'expired' method return nil.
// This behaviour prevents a Decision from being used more than once
// and hence enables a kill switch that can disable all future
// actions without concern for cached previous decisions.
//
// A Decision is also disabled by KillSwitch, which is process-wide and cannot
// be undone. Once the KillSwitch is activated all future decisions are
// created as immediately expired.
type Decision struct {
	_noCopy noCopy //nolint:unused // enforces non-copyability via go vet copylocks

	used    atomic.Uint32 // bitmap of the methods already called.
	allowed bool
	action  string
	argv    []string
	env     []string
	reason  string
	allow   []Permission
	deny    []Permission
}

// take reports whether d may still be used and, if so, marks method m as used.
func (d *Decision) take(m uint32) bool {
	if d == nil || !grantsEnabled.Load() {
		return false
	}
	return d.used.Or(m)&m == 0
}

// Allowed reports whether the requested action is permitted.
func (d *Decision) Allowed() bool {
	return d.take(useAllowed) && d.allowed
}

// Expired reports whether the Decision is already expired — because it was
// denied, any of Argv, Env, Allow, Deny or Permits has been called, or
// KillSwitch has been activated — leaving its state-bearing methods unusable.
// Allowed, Action and Reason are informational and can each still be called once.
func (d *Decision) Expired() bool {
	if d == nil || !grantsEnabled.Load() {
		return true
	}
	return d.used.Load()&useState != 0
}

// Action returns the matched action name, if any.
func (d *Decision) Action() string {
	if !d.take(useAction) {
		return ""
	}
	return d.action
}

// Argv returns a copy of the requested command line.
func (d *Decision) Argv() []string {
	if !d.take(useArgv) {
		return nil
	}
	return slices.Clone(d.argv)
}

// Env returns a copy of the resolved environment for the command.
func (d *Decision) Env() []string {
	if !d.take(useEnv) {
		return nil
	}
	return slices.Clone(d.env)
}

// Reason returns the explanation or matched rule for the decision.
func (d *Decision) Reason() string {
	if !grantsEnabled.Load() {
		return reasonKillSwitch
	}
	if !d.take(useReason) {
		return ""
	}
	return d.reason
}

// Allow returns a copy of the granted allow permissions for the matched action.
// AllowOf consumes it.
func (d *Decision) Allow() []Permission {
	if !d.take(useAllow) {
		return nil
	}
	return slices.Clone(d.allow)
}

// Deny returns a copy of the deny permissions for the matched action. DenyOf
// consumes it.
func (d *Decision) Deny() []Permission {
	if !d.take(useDeny) {
		return nil
	}
	return slices.Clone(d.deny)
}

// Permits reports whether req is permitted by the deny and allow rules carried
// on d, returning the matching reason. As it may be called once, it answers
// for a single request.
func (d *Decision) Permits(ctx context.Context, req Request) (bool, string, error) {
	if !grantsEnabled.Load() {
		return false, reasonKillSwitch, nil
	}
	if d == nil {
		return false, "no matching allow rule", nil
	}
	if !d.take(usePermits) {
		return false, "decision already used", nil
	}
	return evaluatePermissionRules(ctx, d.deny, d.allow, req)
}

const reasonKillSwitch = "permissions disabled by kill switch"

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
	perms   *permissionSet
}

// Policy is a compiled configuration ready to evaluate actions, environments,
// and system-interaction permissions. The zero value, and a nil Policy, permit
// nothing, as does any Policy once KillSwitch has been called.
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
		resolved: make(map[string]*permissionSet),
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
	resolved map[string]*permissionSet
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
			return nil, fmt.Errorf("action[%d] (%s): deny actions cannot have permissions", i, spec.NameOrMatch())
		}
		matcher, err := compileActionMatch(spec.Match)
		if err != nil {
			return nil, fmt.Errorf("action[%d] (%s): %w", i, spec.NameOrMatch(), err)
		}
		var perms *permissionSet
		if withPerms {
			perms, err = comp.compileList(ctx, spec.Permissions)
			if err != nil {
				return nil, fmt.Errorf("action[%d] (%s): %w", i, spec.NameOrMatch(), err)
			}
		}
		out = append(out, compiledAction{
			name:    spec.NameOrMatch(),
			matcher: matcher,
			perms:   perms,
		})
	}
	return out, nil
}

func (comp *compiler) resolveNamed(ctx context.Context, name string) (*permissionSet, error) {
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

func (comp *compiler) compileList(ctx context.Context, exprs []string) (*permissionSet, error) {
	ps := &permissionSet{}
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
			ps.deny = append(ps.deny, perm)
		} else {
			ps.allow = append(ps.allow, perm)
		}
	}
	return ps, nil
}

// compileUse appends the rules of the named permissions referenced by expr to ps.
func (comp *compiler) compileUse(ctx context.Context, ps *permissionSet, expr parsedExpr, raw string) error {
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
		ps.deny = append(ps.deny, sub.deny...)
		ps.allow = append(ps.allow, sub.allow...)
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
		return nil, false, fmt.Errorf("%q: %s must report kind %q, not %q", raw, funcName, f.Kind, perm.Kind())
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
// allow actions, returning a Decision containing the requested argv, filtered
// environment, and granted/denied Permission instances. Denied decisions
// (including when KillSwitch is active) are returned already expired.
func (p *Policy) CheckAction(ctx context.Context, argv, environ []string) (*Decision, error) {
	if p == nil {
		p = &Policy{}
	}
	if !grantsEnabled.Load() {
		return newDeniedDecision("", reasonKillSwitch), nil
	}
	if act, ok := matchActions(p.deny, argv); ok {
		reason := "denied by a deny action"
		if act.name != "" {
			reason = fmt.Sprintf("denied by action %q", act.name)
		}
		return newDeniedDecision(act.name, reason), nil
	}
	if act, ok := matchActions(p.allow, argv); ok {
		env, err := act.perms.filterEnv(ctx, environ)
		if err != nil {
			return nil, err
		}
		return &Decision{
			allowed: true,
			action:  act.name,
			argv:    slices.Clone(argv),
			env:     env,
			allow:   slices.Clone(act.perms.allow),
			deny:    slices.Clone(act.perms.deny),
		}, nil
	}
	return newDeniedDecision("", "no matching allow action"), nil
}

func newDeniedDecision(action, reason string) *Decision {
	dec := &Decision{
		allowed: false,
		action:  action,
		reason:  reason,
	}
	dec.used.Store(useState)
	return dec
}

func matchActions(actions []compiledAction, argv []string) (compiledAction, bool) {
	for _, a := range actions {
		if a.matcher.match(argv) {
			return a, true
		}
	}
	return compiledAction{}, false
}
