// Copyright 2026 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

package permissions

import "slices"

// The kinds of filesystem access a configuration can describe. They are part
// of the contract between a config and whatever enforces it: a platform
// implementation registers the functions returned by FileFuncs under these
// kinds, so that the same configuration describes the same intent wherever it
// is enforced, and a config can be reviewed without knowing which mechanism
// will carry it out.
//
// Three operations rather than more, because they are the three every
// mechanism worth targeting can express, and a kind that only one platform can
// enforce would be silently ignored on the others.
const (
	// KindFileRead is the kind for reading a path, including any access needed
	// to load it as code.
	KindFileRead = "file-read"
	// KindFileWrite is the kind for creating, modifying or removing a path.
	KindFileWrite = "file-write"
	// KindFileExec is the kind for executing a path.
	KindFileExec = "file-exec"
)

// The canonical names of the filesystem permission functions. They are part of
// the essential vocabulary, so a platform implementation must register all of
// them and a configuration naming one is either enforced as written or
// refused, never accepted and ignored. See EssentialFuncs.
//
// The canonical names of the filesystem permission functions. The _glob forms
// translate each pattern via ParseFileGlob to a regular expression and invoke
// the corresponding _regex function; the _regex forms are part of the essential
// vocabulary (see EssentialFuncs) and match cleaned paths against regular
// expressions.
const (
	FuncReadGlob   = "read_glob"
	FuncReadRegex  = "read_regex"
	FuncWriteGlob  = "write_glob"
	FuncWriteRegex = "write_regex"
	FuncExecGlob   = "exec_glob"
	FuncExecRegex  = "exec_regex"
)

// Config.Compile expands these shorthands, which, like the env functions,
// cannot be registered or overridden: read, write and exec are read_glob,
// write_glob and exec_glob; read_write and read_write_glob are read_glob and
// write_glob, and read_write_regex is read_regex and write_regex, with the
// same arguments. Negated, they deny both. They are not part of the essential
// vocabulary since an implementation only ever sees the functions they expand to.
const (
	FuncReadWriteGlob  = "read_write_glob"
	FuncReadWriteRegex = "read_write_regex"
)

// FileRequest asks whether Path may be accessed in the manner named by Op,
// which must be one of KindFileRead, KindFileWrite or KindFileExec.
//
// Path is the path as the caller has it. An implementation that matches
// resolved paths is expected to resolve it, since a request about a path and a
// request about a link to that path are the same request.
type FileRequest struct {
	Op   string
	Path string
}

// Kind returns Op, so that a request is only ever evaluated against
// permissions governing the same kind of access.
func (r FileRequest) Kind() string { return r.Op }

// FileOps returns the distinct kinds of filesystem access, in the order the
// functions governing them appear in EssentialFuncs.
func FileOps() []string {
	var ops []string
	for _, f := range FileFuncs() {
		if !slices.Contains(ops, f.Kind) {
			ops = append(ops, f.Kind)
		}
	}
	return ops
}
