// Copyright 2026 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

package permissions

import (
	"context"
	"fmt"

	"cloudeng.io/cmdutil/registry"
)

// Request represents a system interaction or environment check evaluated
// against compiled permissions.
type Request interface {
	Kind() string
}

// Permission is a compiled permission rule created by a PermissionFactory
// from a function expression in a Config. Polarity (allow vs. deny) is tracked
// by the evaluator so implementations only report whether they match req.
type Permission interface {
	Kind() string
	Match(ctx context.Context, req Request) (matched bool, reason string, err error)
}

// Registry maps permission function names (such as "read_glob" or "env_rm")
// to factories that compile them from parsed string arguments.
type Registry = registry.T[Permission]

// PermissionFactory constructs a Permission from parsed string arguments.
type PermissionFactory = registry.New[Permission]

var defaultRegistry = &Registry{}

// DefaultRegistry returns a clone of the built-in registry pre-populated with
// the permission functions implemented by this package (env_allow, env_rm,
// env_set, env_file). The action, file, net and signal functions must be
// provided by the program.
func DefaultRegistry() *Registry {
	return defaultRegistry.Clone()
}

// Register adapts a factory returning concrete type T (constrained to
// implement Permission) and registers it into r under key. It panics if key
// is a reserved function (see ReservedFuncs).
func Register[T Permission](r *Registry, key string, factory registry.New[T]) {
	if isReserved(key) {
		panic(fmt.Sprintf("permissions: cannot register reserved function %q", key))
	}
	registerBuiltin(r, key, factory)
}

func registerBuiltin[T Permission](r *Registry, key string, factory registry.New[T]) {
	r.Register(key, func(ctx context.Context, args ...any) (Permission, error) {
		return factory(ctx, args...)
	})
}

// RegistryOf adapts a typed *registry.T[T] (where T implements Permission)
// into a *Registry so it can be passed to Config.Compile alongside other
// registries. It panics if r contains a reserved function (see Register).
func RegistryOf[T Permission](r *registry.T[T]) *Registry {
	out := &Registry{}
	for _, k := range r.Keys() {
		f := r.Get(k)
		Register(out, k, f)
	}
	return out
}

// Of returns every Permission in perms that implements or has concrete type T.
func Of[T any](perms []Permission) []T {
	var out []T
	for _, p := range perms {
		if v, ok := p.(T); ok {
			out = append(out, v)
		}
	}
	return out
}

// AllowOf returns all allow permissions on d matching type T. It uses d.Allow,
// and so can be called once for a Decision: to extract several types, call
// Of on the result of Allow.
func AllowOf[T any](d *Decision) []T {
	return Of[T](d.Allow())
}

// DenyOf returns all deny permissions on d matching type T. It uses d.Deny, and
// so can be called once for a Decision.
func DenyOf[T any](d *Decision) []T {
	return Of[T](d.Deny())
}

// lookupFactory returns the factory for key from the first registry that
// provides it. Reserved functions always resolve to the built-in, whether or
// not a registry provides them.
func lookupFactory(key string, regs []*Registry) PermissionFactory {
	if isReserved(key) {
		return defaultRegistry.Get(key)
	}
	for _, r := range regs {
		if r == nil {
			continue
		}
		if f := r.Get(key); f != nil {
			return f
		}
	}
	return nil
}
