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
// The _fs forms name a directory and everything below it; the _file forms name
// exactly one path. Both take one or more absolute paths, and an
// implementation is expected to reject a relative one when the configuration
// is compiled rather than when a command is run.
const (
	FuncReadFS    = "read_fs"
	FuncReadFile  = "read_file"
	FuncWriteFS   = "write_fs"
	FuncWriteFile = "write_file"
	FuncExecFS    = "exec_fs"
	FuncExecFile  = "exec_file"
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
