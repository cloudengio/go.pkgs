// Copyright 2026 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

package permissions

import (
	"context"
	"errors"
	"fmt"
	"slices"
)

var (
	// ErrMissingEssentialFuncs is returned by Config.Compile when the
	// registries it was given do not provide every function in EssentialFuncs.
	// See EssentialFuncs for why they are required rather than optional, and
	// UnsupportedFuncs for a program that has no way to enforce some of them.
	ErrMissingEssentialFuncs = errors.New("essential permission functions are not implemented")

	// ErrFuncUnsupported is returned when a configuration uses a permission
	// function that the program registered as unsupported, which is to say one
	// it has no means of enforcing. See UnsupportedFuncs.
	ErrFuncUnsupported = errors.New("permission function is not supported by this program")
)

// The groups of essential permission functions. A group is a dimension of a
// command's access to the system, and is the unit a program implements or
// declines as a whole: an implementation that enforced read_regex but not
// write_regex would accept configurations whose writes it was never going to
// confine.
//
// GroupEnv is implemented by this package, and is listed among the essentials
// so that a program which compiles a configuration without DefaultRegistry is
// told so rather than reporting the standard functions as unknown.
const (
	// GroupAction is the function by which one action invokes another.
	GroupAction = "action"
	// GroupEnv is the functions governing an action's environment.
	GroupEnv = "env"
	// GroupFile is the functions governing filesystem access.
	GroupFile = "file"
	// GroupNet is the functions governing outbound network access.
	GroupNet = "net"
	// GroupSignal is the function governing the sending of signals.
	GroupSignal = "signal"
)

// EssentialFunc describes one function of the essential vocabulary: a
// permission function that every program compiling a configuration must
// provide, whether by enforcing it or by refusing it explicitly.
type EssentialFunc struct {
	// Name is the function name as it is written in a configuration.
	Name string
	// Kind is the kind of request the permissions it compiles must report, and
	// so the only kind of request they will ever be asked about.
	Kind string
	// Group is the dimension the function belongs to, one of the Group
	// constants.
	Group string
	// Builtin reports whether this package provides the function itself, via
	// DefaultRegistry, rather than leaving it to a platform implementation.
	Builtin bool
	// Reserved reports whether this function is reserved by this package and
	// cannot be overridden by an external registry.
	Reserved bool
	// Regex reports whether each argument is a regular expression (parsed via
	// ParseFileRegex).
	Regex bool
}

// EssentialFuncs is the vocabulary a configuration may rely on existing: the
// functions every program that compiles a configuration must provide.
//
// Config.Compile requires all of them, so a program either provides the whole
// vocabulary or says plainly which parts of it are unimplemented by
// registering UnsupportedFuncs for those groups. Requiring them is the
// difference between a contract and a convention: a configuration is portable
// only if a function it names is either enforced as written or refused
// wherever it is compiled, and the outcome worth ruling out is a program that
// accepts a configuration whose rules it was never going to apply.
//
// What belongs here is deliberately narrow. A function is essential when a
// configuration cannot describe a useful confinement without it, and when
// every mechanism worth targeting can either enforce it or be seen not to.
// A dimension only one platform can express belongs in that platform's own
// registry, where a configuration using it names the platform it needs; put
// here, it would be silently ignored everywhere else. That is why the
// filesystem has three operations rather than the dozen a given mechanism
// distinguishes, why the network has outbound connections and not inbound
// ones, why signals are described by the relationship of their target to the
// confined process rather than by process or signal number, and why the rest of
// process control - which no two mechanisms describe alike - is left to the
// implementations.
//
// Registering from this table rather than from a list of literals is what
// makes "must provide" checkable in an implementation's own tests; see
// VerifyEssentialFuncs.
var EssentialFuncs = []EssentialFunc{
	{Name: FuncAction, Kind: KindAction, Group: GroupAction},

	{Name: FuncEnvAllow, Kind: KindEnv, Group: GroupEnv, Builtin: true, Reserved: true},
	{Name: FuncEnvRemove, Kind: KindEnv, Group: GroupEnv, Builtin: true, Reserved: true},
	{Name: FuncEnvSet, Kind: KindEnv, Group: GroupEnv, Builtin: true, Reserved: true},
	{Name: FuncEnvFile, Kind: KindEnv, Group: GroupEnv, Builtin: true},

	{Name: FuncReadRegex, Kind: KindFileRead, Group: GroupFile, Regex: true},
	{Name: FuncWriteRegex, Kind: KindFileWrite, Group: GroupFile, Regex: true},
	{Name: FuncExecRegex, Kind: KindFileExec, Group: GroupFile, Regex: true},

	{Name: FuncNetConnect, Kind: KindNetConnect, Group: GroupNet},

	{Name: FuncSignal, Kind: KindSignal, Group: GroupSignal},
}

// essentialFunc returns the entry of EssentialFuncs named name, if any.
func essentialFunc(name string) (EssentialFunc, bool) {
	for _, f := range EssentialFuncs {
		if f.Name == name {
			return f, true
		}
	}
	return EssentialFunc{}, false
}

// ReservedFuncs returns the subset of EssentialFuncs that are reserved by
// this package and cannot be overridden by external registries.
func ReservedFuncs() []EssentialFunc {
	var out []EssentialFunc
	for _, f := range EssentialFuncs {
		if f.Reserved {
			out = append(out, f)
		}
	}
	return out
}

func isReserved(name string) bool {
	f, ok := essentialFunc(name)
	return ok && f.Reserved
}

// EssentialGroups returns the groups of EssentialFuncs, in the order they
// first appear.
func EssentialGroups() []string {
	var groups []string
	for _, f := range EssentialFuncs {
		if !slices.Contains(groups, f.Group) {
			groups = append(groups, f.Group)
		}
	}
	return groups
}

// EssentialFuncsIn returns the functions of EssentialFuncs belonging to any of
// groups, in the order they appear in the table, or all of them if no group is
// named. It panics for a group that does not exist, which is a mistake in the
// program rather than in a configuration.
func EssentialFuncsIn(groups ...string) []EssentialFunc {
	if len(groups) == 0 {
		return slices.Clone(EssentialFuncs)
	}
	known := EssentialGroups()
	for _, g := range groups {
		if !slices.Contains(known, g) {
			panic(fmt.Sprintf("permissions: unknown function group %q: expected one of %v", g, known))
		}
	}
	var out []EssentialFunc
	for _, f := range EssentialFuncs {
		if slices.Contains(groups, f.Group) {
			out = append(out, f)
		}
	}
	return out
}

// FileFuncs returns the essential filesystem permission functions. See
// EssentialFuncs for the contract they are part of, and FileRequest for what
// the permissions they compile are asked.
func FileFuncs() []EssentialFunc { return EssentialFuncsIn(GroupFile) }

// VerifyEssentialFuncs reports whether regs, searched in order as
// Config.Compile searches them, provides every function in EssentialFuncs,
// returning an error wrapping ErrMissingEssentialFuncs and naming the ones it
// does not.
//
// Config.Compile calls it, so a program that compiles a configuration at all
// has already been checked. It is exported for an implementation's own tests,
// where it names what is missing without needing a configuration that happens
// to use it.
func VerifyEssentialFuncs(regs ...*Registry) error {
	var missing []string
	for _, f := range EssentialFuncs {
		if lookupFactory(f.Name, regs) == nil {
			missing = append(missing, f.Name)
		}
	}
	if len(missing) > 0 {
		return fmt.Errorf("%w: %v", ErrMissingEssentialFuncs, missing)
	}
	return nil
}

// UnsupportedFuncs returns a registry providing the essential functions of
// each named group as a refusal, for a program that has no way to enforce
// them: a tool that filters environments, or one that only decides whether a
// command may run at all. With no group named it refuses every group this
// package does not implement itself, which is what a program enforcing nothing
// should register. It panics for a group that does not exist.
//
// It satisfies Config.Compile's requirement without pretending to enforce
// anything. A configuration that uses one of the functions is then rejected
// with ErrFuncUnsupported, which says that this program cannot carry out the
// rule, rather than with the unknown-function error, which would suggest the
// rule was misspelled.
//
// Registries are searched in order, so a program that implements one group and
// not another passes its own registry first and names only the groups it is
// declining:
//
//	cfg.Compile(ctx, permissions.DefaultRegistry(), myFileFuncs(),
//		permissions.UnsupportedFuncs(permissions.GroupNet))
func UnsupportedFuncs(groups ...string) *Registry {
	if len(groups) == 0 {
		for _, f := range EssentialFuncs {
			if !f.Builtin && !slices.Contains(groups, f.Group) {
				groups = append(groups, f.Group)
			}
		}
	}
	reg := &Registry{}
	for _, f := range EssentialFuncsIn(groups...) {
		name := f.Name
		reg.Register(name, func(context.Context, ...any) (Permission, error) {
			return nil, fmt.Errorf("%v: %w", name, ErrFuncUnsupported)
		})
	}
	return reg
}
