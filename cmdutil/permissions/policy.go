// Copyright 2026 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

package permissions

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"os/exec"
	"path/filepath"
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
// process. Once called, Decision.Allowed returns false, and Decision.Allow and
// Decision.Env return nil.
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

type permissionSet struct {
	deny    []Permission
	allow   []Permission
	envOps  []envOp
	netACLs []NetworkACLConfig
}

// Bits recording which of the state-bearing methods of a Decision have been
// called; each may be called once.
const (
	useArgv uint32 = 1 << iota
	useEnv
	useAllow
	useDeny
	useNetACLs
)

// Decision describes the outcome of Policy.CheckAction. It is opaque and
// non-copyable. The methods essential to running an action (Argv, Env, Allow
// and Deny) may each be called once only; later calls return the zero value.
// The other methods (Allowed, Action, Reason and Expired) are informational and
// may be called any number of times. This prevents a Decision from being used
// more than once, and so allows KillSwitch to disable all future actions
// without concern for cached decisions.
//
// A Decision is also disabled by KillSwitch, which is process-wide and cannot
// be undone. Decisions created once it is active are already expired.
type Decision struct {
	_noCopy noCopy //nolint:unused // enforces non-copyability via go vet copylocks

	used    atomic.Uint32 // bitmap of the state-bearing methods already called.
	allowed bool
	action  string
	argv    []string
	env     []string
	reason  string
	allow   []Permission
	deny    []Permission
	netACLs []NetworkACLConfig
}

// take reports whether d may still be used and, if so, marks method m as used.
func (d *Decision) take(m uint32) bool {
	if d == nil || !grantsEnabled.Load() {
		return false
	}
	return d.used.Or(m)&m == 0
}

// Allowed reports whether the requested action is permitted. It is false once
// KillSwitch has been activated.
func (d *Decision) Allowed() bool {
	return d != nil && grantsEnabled.Load() && d.allowed
}

// Expired reports whether the state-bearing methods are no longer usable:
// the Decision was denied, KillSwitch has been activated, or any of Argv, Env,
// Allow or Deny has been called. Each of those methods remains independently
// single-use. Expired does not use the Decision.
func (d *Decision) Expired() bool {
	if d == nil || !grantsEnabled.Load() {
		return true
	}
	return d.used.Load() != 0
}

// Action returns the name of the matched action, or its match expression if it
// has no name. It is empty once KillSwitch has been activated.
func (d *Decision) Action() string {
	if d == nil || !grantsEnabled.Load() {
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
	if d == nil {
		return ""
	}
	if !grantsEnabled.Load() {
		return reasonKillSwitch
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

// NetACLs returns a copy of the NetworkACLConfigs for the matched action, or
// nil when no netacl(...) rules were configured (meaning networking is
// disabled). The ACLs are alternatives that are combined as a union; see
// MergeNetworkACLs.
func (d *Decision) NetACLs() []NetworkACLConfig {
	if !d.take(useNetACLs) || len(d.netACLs) == 0 {
		return nil
	}
	return cloneNetworkACLs(d.netACLs)
}

func cloneNetworkACLs(acls []NetworkACLConfig) []NetworkACLConfig {
	if len(acls) == 0 {
		return nil
	}
	out := make([]NetworkACLConfig, len(acls))
	for i, a := range acls {
		out[i] = a.Clone()
	}
	return out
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
// a program that enforces only the environment functions.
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
	c, err := c.withVariables()
	if err != nil {
		return nil, err
	}
	if len(regs) == 0 {
		regs = []*Registry{DefaultRegistry(), UnsupportedFuncs()}
	}
	if err := VerifyEssentialFuncs(regs...); err != nil {
		return nil, err
	}
	if err := c.validateNetworks(); err != nil {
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
	deny := make([]compiledAction, 0, len(c.Deny))
	for i, spec := range c.Deny {
		if err := checkActionName(spec.Name, seenNames); err != nil {
			return nil, fmt.Errorf("deny[%d] (%s): %w", i, spec.NameOrMatch(), err)
		}
		matcher, err := compileActionMatch(spec.Match)
		if err != nil {
			return nil, fmt.Errorf("deny[%d] (%s): %w", i, spec.NameOrMatch(), err)
		}
		deny = append(deny, compiledAction{name: spec.NameOrMatch(), matcher: matcher})
	}
	allowNames := make(map[string]bool, len(c.Allow))
	for _, spec := range c.Allow {
		if spec.Name != "" {
			allowNames[spec.Name] = true
		}
	}
	if err := c.checkApplyPermissions(allowNames, seenNames); err != nil {
		return nil, err
	}
	allow, err := comp.compileAllow(ctx, c.Allow, seenNames)
	if err != nil {
		return nil, err
	}
	return &Policy{deny: deny, allow: allow}, nil
}

func (c *Config) validateNetworks() error {
	for _, name := range slices.Sorted(maps.Keys(c.Network)) {
		if err := c.Network[name].Validate(); err != nil {
			return fmt.Errorf("network %q: %w", name, err)
		}
	}
	return nil
}

// checkApplyPermissions verifies that ApplyPermissions refers only to defined
// permission sets and to the named allow actions or AllActions.
func (c *Config) checkApplyPermissions(allowNames, denyNames map[string]bool) error {
	for _, perm := range slices.Sorted(maps.Keys(c.ApplyPermissions)) {
		if _, ok := c.Permissions[perm]; !ok {
			return fmt.Errorf("apply_permissions: unknown named permission %q", perm)
		}
		for _, target := range c.ApplyPermissions[perm] {
			switch {
			case target == AllActions || allowNames[target]:
			case denyNames[target]:
				return fmt.Errorf("apply_permissions: %q: %q is a deny action, which has no permissions", perm, target)
			default:
				return fmt.Errorf("apply_permissions: %q: unknown allow action %q", perm, target)
			}
		}
	}
	return nil
}

// applied returns the use(...) expressions for the permission sets that
// apply to the allow action called name.
func (c *Config) applied(name string) []string {
	var exprs []string
	for _, perm := range slices.Sorted(maps.Keys(c.ApplyPermissions)) {
		targets := c.ApplyPermissions[perm]
		if slices.Contains(targets, AllActions) || (name != "" && slices.Contains(targets, name)) {
			exprs = append(exprs, Expr("use", perm))
		}
	}
	return exprs
}

type compiler struct {
	cfg      *Config
	regs     []*Registry
	resolved map[string]*permissionSet
	visiting map[string]bool
}

// checkActionName rejects reserved and duplicate action names.
func checkActionName(name string, seen map[string]bool) error {
	if name == "" {
		return nil
	}
	if name == AllActions {
		return fmt.Errorf("action name %q is reserved", name)
	}
	if seen[name] {
		return fmt.Errorf("duplicate action name %q", name)
	}
	seen[name] = true
	return nil
}

func (comp *compiler) compileAllow(ctx context.Context, specs []ActionSpec, seenNames map[string]bool) ([]compiledAction, error) {
	out := make([]compiledAction, 0, len(specs))
	for i, spec := range specs {
		if err := checkActionName(spec.Name, seenNames); err != nil {
			return nil, fmt.Errorf("action[%d] (%s): %w", i, spec.NameOrMatch(), err)
		}
		matcher, err := compileActionMatch(spec.Match)
		if err != nil {
			return nil, fmt.Errorf("action[%d] (%s): %w", i, spec.NameOrMatch(), err)
		}
		exprs := append(comp.cfg.applied(spec.Name), spec.Permissions...)
		perms, err := comp.compileList(ctx, exprs)
		if err != nil {
			return nil, fmt.Errorf("action[%d] (%s): %w", i, spec.NameOrMatch(), err)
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
		if expr.name == FuncNetACL {
			acls, err := comp.cfg.resolveNetACLCall(expr, raw)
			if err != nil {
				return nil, err
			}
			ps.netACLs = append(ps.netACLs, acls...)
			continue
		}
		if isEnvFunc(expr.name) {
			op, err := compileEnvOp(ctx, expr, raw)
			if err != nil {
				return nil, err
			}
			ps.envOps = append(ps.envOps, op)
			continue
		}
		for _, e := range expandShorthand(expr) {
			perm, isDeny, err := comp.compilePermission(ctx, e, raw)
			if err != nil {
				return nil, err
			}
			if isDeny {
				ps.deny = append(ps.deny, perm)
			} else {
				ps.allow = append(ps.allow, perm)
			}
		}
	}
	return ps, nil
}

// shorthands maps the names that Config.Compile expands to the functions
// they stand for: the glob functions without the _glob suffix, and the
// read_write forms that stand for both a read and a write function.
var shorthands = map[string][]string{
	"read":             {FuncReadGlob},
	"write":            {FuncWriteGlob},
	"exec":             {FuncExecGlob},
	"read_write":       {FuncReadGlob, FuncWriteGlob},
	FuncReadWriteGlob:  {FuncReadGlob, FuncWriteGlob},
	FuncReadWriteRegex: {FuncReadRegex, FuncWriteRegex},
}

// expandShorthand expands a shorthand into the functions it stands for, with
// the same arguments and negation, and returns any other expression as it is.
func expandShorthand(expr parsedExpr) []parsedExpr {
	names, ok := shorthands[expr.name]
	if !ok {
		return []parsedExpr{expr}
	}
	out := make([]parsedExpr, len(names))
	for i, n := range names {
		out[i] = expr
		out[i].name = n
	}
	return out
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
		ps.envOps = append(ps.envOps, sub.envOps...)
		ps.netACLs = append(ps.netACLs, sub.netACLs...)
	}
	return nil
}

// compilePermission creates the Permission for expr and reports whether it is
// a deny rule.
func (comp *compiler) compilePermission(ctx context.Context, expr parsedExpr, raw string) (Permission, bool, error) {
	funcName, funcArgs, isDeny, err := resolveFuncCall(expr, raw)
	if err != nil {
		return nil, false, fmt.Errorf("%q: %w", raw, err)
	}
	factory := lookupFactory(funcName, comp.regs)
	if factory == nil {
		return nil, false, fmt.Errorf("unknown permission function %q in %q", funcName, raw)
	}
	perm, err := factory(ctx)
	if err != nil {
		return nil, false, fmt.Errorf("%q: %w", raw, err)
	}
	if f, ok := essentialFunc(funcName); ok && perm.Kind() != f.Kind {
		return nil, false, fmt.Errorf("%q: %s must report kind %q, not %q", raw, funcName, f.Kind, perm.Kind())
	}
	if err := perm.Args(funcArgs...); err != nil {
		return nil, false, fmt.Errorf("%q: %w", raw, err)
	}
	return perm, isDeny, nil
}

func resolveFuncCall(expr parsedExpr, raw string) (string, []string, bool, error) {
	switch expr.name {
	case "allow", "deny":
		if len(expr.args) == 0 {
			return "", nil, false, fmt.Errorf("%s requires at least one regex argument", expr.name)
		}
		if expr.name == "deny" && expr.deny {
			return "", nil, false, fmt.Errorf("cannot negate deny in %q", raw)
		}
		return FuncAction, expr.args, expr.deny || expr.name == "deny", nil
	}
	target, regexArgs, err := resolveGlobCall(expr.name, expr.args)
	if err != nil {
		return "", nil, false, err
	}
	return target, regexArgs, expr.deny, nil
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

// ParseCommandLine resolves args[0] using exec.LookPath, ensures the resulting
// path is absolute, and returns a copy of args with args[0] replaced by the
// resolved path.
func ParseCommandLine(args []string) ([]string, error) {
	if len(args) == 0 || args[0] == "" {
		return nil, errors.New("command line must not be empty")
	}
	exe, err := exec.LookPath(args[0])
	if err != nil {
		return nil, err
	}
	abs, err := filepath.Abs(exe)
	if err != nil {
		return nil, err
	}
	out := slices.Clone(args)
	out[0] = abs
	return out, nil
}

// CheckAction evaluates argv against the policy's deny actions and then its
// allow actions, returning a Decision containing the requested argv, filtered
// environment, and granted/denied Permission instances. Denied decisions
// (including when KillSwitch is active) are returned already expired.
func (p *Policy) CheckAction(ctx context.Context, argv, environ []string) (*Decision, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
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
		return &Decision{
			allowed: true,
			action:  act.name,
			argv:    slices.Clone(argv),
			env:     applyEnvOps(act.perms.envOps, environ),
			allow:   slices.Clone(act.perms.allow),
			deny:    slices.Clone(act.perms.deny),
			netACLs: cloneNetworkACLs(act.perms.netACLs),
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
	dec.used.Store(useArgv | useEnv | useAllow | useDeny | useNetACLs)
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
