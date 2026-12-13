// Copyright 2026 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

package permissions

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
)

// ErrAccessDenied is wrapped by the errors that Access returns for a request
// that the configuration does not allow.
var ErrAccessDenied = errors.New("access denied")

// FileMatcher is implemented by file permissions that can be evaluated by the
// program itself, such as those provided by AccessFuncs.
type FileMatcher interface {
	Permission
	// MatchesFile reports whether the permission's patterns match req.Path.
	MatchesFile(req FileRequest) bool
}

// NetMatcher is implemented by network permissions that can be evaluated by
// the program itself, such as those provided by AccessFuncs.
type NetMatcher interface {
	Permission
	// MatchesNet reports whether the permission's targets match req.
	MatchesNet(req NetRequest) bool
}

// fileRule is the permission behind read_regex, write_regex and exec_regex.
type fileRule struct {
	kind string
	fn   string
	pats []FileRegex
}

func (r *fileRule) Kind() string { return r.kind }

func (r *fileRule) Args(args ...string) error {
	if len(args) == 0 {
		return fmt.Errorf("%v: requires at least one pattern", r.fn)
	}
	r.pats = make([]FileRegex, 0, len(args))
	for _, a := range args {
		p, err := ParseFileRegex(a)
		if err != nil {
			return fmt.Errorf("%v: %w", r.fn, err)
		}
		r.pats = append(r.pats, p)
	}
	return nil
}

func (r *fileRule) MatchesFile(req FileRequest) bool {
	return req.Op == r.kind && slices.ContainsFunc(r.pats, func(p FileRegex) bool { return p.Matches(req.Path) })
}

// netRule is the permission behind net_connect.
type netRule struct {
	targets []NetTarget
}

func (*netRule) Kind() string { return KindNetConnect }

func (r *netRule) Args(args ...string) error {
	if len(args) == 0 {
		return fmt.Errorf("%v: requires at least one target", FuncNetConnect)
	}
	r.targets = make([]NetTarget, 0, len(args))
	for _, a := range args {
		t, err := ParseNetTarget(a)
		if err != nil {
			return fmt.Errorf("%v: %w", FuncNetConnect, err)
		}
		r.targets = append(r.targets, t)
	}
	return nil
}

func (r *netRule) MatchesNet(req NetRequest) bool {
	return slices.ContainsFunc(r.targets, func(t NetTarget) bool { return t.Matches(req) })
}

// AccessFuncs returns a registry providing the file and network functions of
// the essential vocabulary as permissions that Access can evaluate, for a
// program that enforces them itself rather than by confining a process. It is
// passed to Config.Compile along with DefaultRegistry and, for the groups it
// does not enforce, UnsupportedFuncs:
//
//	cfg.Compile(ctx, permissions.DefaultRegistry(), permissions.AccessFuncs(),
//		permissions.UnsupportedFuncs(permissions.GroupAction, permissions.GroupSignal))
func AccessFuncs() *Registry {
	reg := &Registry{}
	for _, f := range FileFuncs() {
		Register(reg, f.Name, func(context.Context, ...any) (*fileRule, error) {
			return &fileRule{kind: f.Kind, fn: f.Name}, nil
		})
	}
	Register(reg, FuncNetConnect, func(context.Context, ...any) (*netRule, error) {
		return &netRule{}, nil
	})
	return reg
}

// Access evaluates file and network requests against the allow and deny
// permissions of one decision. A request is allowed if some allow permission
// matches it and no deny permission does, so what is not granted is denied.
// It is safe for concurrent use.
//
// Access answers a question; it does not stop a path being replaced by a link
// between the answer and the access that follows it. Confining a process that
// is hostile needs an operating system sandbox as well.
type Access struct {
	allow, deny []Permission
}

// NewAccess returns an Access for the permissions of a decision, as returned
// by Decision.Allow and Decision.Deny.
func NewAccess(allow, deny []Permission) *Access {
	return &Access{allow: slices.Clone(allow), deny: slices.Clone(deny)}
}

// CheckFile returns nil if req is allowed, or an error wrapping
// ErrAccessDenied and fs.ErrPermission.
//
// A request is evaluated against its cleaned path, made absolute, and against
// that path with symbolic links resolved, since a link to a path and the path
// are the same request. A deny rule matching either denies, but an allow
// rule must match the resolved path, so a link cannot be used to reach a
// location that is not granted. Patterns should therefore name resolved
// paths. A path that does not exist yet is resolved through its parent.
// Patterns are matched against slash separated paths, so C:\x is matched as
// C:/x on Windows.
func (a *Access) CheckFile(req FileRequest) error {
	paths, err := requestPaths(req.Path)
	if err != nil {
		return denied(req.Op, req.Path, err.Error())
	}
	return a.checkPaths(req, paths)
}

// CheckPath is like CheckFile for a path that is not on the local file system,
// such as an object store key. The path is cleaned but not made absolute or
// resolved, and is matched as the slash separated, rooted name it is.
func (a *Access) CheckPath(req FileRequest) error {
	return a.checkPaths(req, []string{path.Clean("/" + req.Path)})
}

// checkPaths evaluates req against paths, which are the forms of req.Path to
// match: a deny rule matching any of them denies, and an allow rule must match
// the last.
func (a *Access) checkPaths(req FileRequest, paths []string) error {
	match := func(perms []Permission, p string) bool {
		r := FileRequest{Op: req.Op, Path: filepath.ToSlash(p)}
		return slices.ContainsFunc(perms, func(perm Permission) bool {
			m, ok := perm.(FileMatcher)
			return ok && m.MatchesFile(r)
		})
	}
	for _, p := range paths {
		if match(a.deny, p) {
			return denied(req.Op, req.Path, "denied by a deny rule")
		}
	}
	if !match(a.allow, paths[len(paths)-1]) {
		return denied(req.Op, req.Path, "no matching allow rule")
	}
	return nil
}

// CheckNet returns nil if req is allowed, or an error wrapping
// ErrAccessDenied and fs.ErrPermission.
func (a *Access) CheckNet(req NetRequest) error {
	match := func(perms []Permission) bool {
		return slices.ContainsFunc(perms, func(perm Permission) bool {
			m, ok := perm.(NetMatcher)
			return ok && m.MatchesNet(req)
		})
	}
	target := fmt.Sprintf("%v:%v", req.Host, req.Port)
	switch {
	case match(a.deny):
		return denied(KindNetConnect, target, "denied by a deny rule")
	case !match(a.allow):
		return denied(KindNetConnect, target, "no matching allow rule")
	}
	return nil
}

func denied(op, path, reason string) error {
	return &fs.PathError{Op: op, Path: path, Err: fmt.Errorf("%w: %w: %v", ErrAccessDenied, fs.ErrPermission, reason)}
}

// requestPaths returns the absolute cleaned form of p and then, if it
// differs, the form with symbolic links resolved.
func requestPaths(p string) ([]string, error) {
	abs, err := filepath.Abs(p)
	if err != nil {
		return nil, err
	}
	resolved, err := resolveExisting(abs)
	if err != nil {
		return nil, err
	}
	if resolved == abs {
		return []string{abs}, nil
	}
	return []string{abs, resolved}, nil
}

// maxLinks bounds the symbolic links followed in resolving one path.
const maxLinks = 255

// resolveExisting resolves symbolic links in the longest existing prefix of p
// and appends the remainder, so that a path to be created is resolved through
// its parent. A dangling link is followed to where it points, since creating
// the path creates its target.
func resolveExisting(p string) (string, error) {
	r := resolver{}
	return r.resolve(p)
}

type resolver struct {
	links int
}

func (r *resolver) resolve(p string) (string, error) {
	var rest []string
	for cur := p; ; {
		resolved, err := filepath.EvalSymlinks(cur)
		if err == nil {
			return joinRest(resolved, rest), nil
		}
		if !errors.Is(err, fs.ErrNotExist) {
			return "", err
		}
		if target, ok, err := r.danglingTarget(cur); err != nil {
			return "", err
		} else if ok {
			resolved, err := r.resolve(target)
			if err != nil {
				return "", err
			}
			return joinRest(resolved, rest), nil
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			return p, nil
		}
		rest = append(rest, filepath.Base(cur))
		cur = parent
	}
}

// danglingTarget returns where cur points to if it is a symbolic link.
func (r *resolver) danglingTarget(cur string) (string, bool, error) {
	fi, err := os.Lstat(cur)
	if err != nil || fi.Mode()&fs.ModeSymlink == 0 {
		return "", false, nil
	}
	if r.links++; r.links > maxLinks {
		return "", false, errors.New("too many levels of symbolic links")
	}
	target, err := os.Readlink(cur)
	if err != nil {
		return "", false, err
	}
	if !filepath.IsAbs(target) {
		target = filepath.Join(filepath.Dir(cur), target)
	}
	return target, true, nil
}

// joinRest appends the path elements in rest, which are in reverse order.
func joinRest(p string, rest []string) string {
	for _, r := range slices.Backward(rest) {
		p = filepath.Join(p, r)
	}
	return p
}
