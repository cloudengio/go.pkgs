// Copyright 2026 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

package objstore

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"iter"
)

// Version is an opaque identifier for the current contents of an object.
// Versions may only be compared for equality. Implementations that derive
// the version from an object's contents (see ContentVersion) return the same
// version for identical contents.
type Version string

var (
	// ErrNotExist is returned when an object does not exist.
	ErrNotExist = fs.ErrNotExist
	// ErrConflict is returned when a conditional operation's precondition
	// is not met.
	ErrConflict = errors.New("objstore: precondition failed")
	// ErrInvalidKey is returned for keys that do not satisfy ValidateKey.
	ErrInvalidKey = errors.New("objstore: invalid key")
	// ErrInvalidOptions is returned for inconsistent PutOptions.
	ErrInvalidOptions = errors.New("objstore: invalid options")
)

// Scope describes the set of clients across which a Store's atomicity
// guarantees hold.
type Scope int

const (
	// ScopeProcess guarantees hold only within a single process.
	ScopeProcess Scope = iota
	// ScopeHost guarantees hold across all processes on a single host.
	ScopeHost
	// ScopeGlobal guarantees hold across all clients of the store.
	ScopeGlobal
)

func (s Scope) String() string {
	switch s {
	case ScopeProcess:
		return "process"
	case ScopeHost:
		return "host"
	case ScopeGlobal:
		return "global"
	}
	return fmt.Sprintf("Scope(%d)", int(s))
}

// DefaultPerm is the permission used for objects written by Put when
// PutOptions.Perm is zero, for implementations that support permissions.
const DefaultPerm fs.FileMode = 0600

// PutOptions specifies the preconditions and permissions for Put. IfMatch
// and IfAbsent are mutually exclusive; if neither is set, Put is
// unconditional.
type PutOptions struct {
	// IfMatch, if non-empty, requires that the object exists and that its
	// current version is IfMatch.
	IfMatch Version
	// IfAbsent requires that the object does not exist.
	IfAbsent bool
	// Perm is the permission used for the object where supported;
	// DefaultPerm is used if it is zero.
	Perm fs.FileMode
}

// FileMode returns o.Perm, or DefaultPerm if it is zero.
func (o PutOptions) FileMode() fs.FileMode {
	if o.Perm == 0 {
		return DefaultPerm
	}
	return o.Perm
}

// Check returns ErrInvalidOptions if o is inconsistent and ErrConflict if
// o's preconditions are not met by an object whose existence and current
// version are given by exists and current. It is intended for use by
// Store implementations.
func (o PutOptions) Check(exists bool, current Version) error {
	if o.IfAbsent && o.IfMatch != "" {
		return fmt.Errorf("%w: IfMatch and IfAbsent are mutually exclusive", ErrInvalidOptions)
	}
	if o.IfAbsent && exists {
		return fmt.Errorf("%w: object exists", ErrConflict)
	}
	if o.IfMatch != "" && (!exists || current != o.IfMatch) {
		return fmt.Errorf("%w: version mismatch", ErrConflict)
	}
	return nil
}

// Store is a store of small objects that supports atomic, conditional
// operations. All methods return ErrInvalidKey for keys that do not satisfy
// ValidateKey, and ctx.Err() for a context that is already done when they are
// called, in preference to attempting the operation. The data passed to Put
// is copied, and the data returned by Get and Take is owned by the caller.
type Store interface {
	// Get returns the contents and current version of key, or ErrNotExist.
	Get(ctx context.Context, key string) ([]byte, Version, error)
	// Put atomically writes data to key subject to opts and returns its
	// new version. ErrConflict is returned if a precondition is not met.
	Put(ctx context.Context, key string, data []byte, opts PutOptions) (Version, error)
	// Delete removes key. If ifMatch is non-empty the object is only
	// removed if its current version is ifMatch, otherwise ErrConflict is
	// returned. ErrNotExist is returned if key does not exist.
	Delete(ctx context.Context, key string, ifMatch Version) error
	// Take atomically reads and removes key. Of any number of concurrent
	// calls for the same key, at most one succeeds and the others return
	// ErrNotExist.
	Take(ctx context.Context, key string) ([]byte, error)
	// Scope returns the scope over which the Store's guarantees hold.
	Scope() Scope
}

// Lister is implemented by Stores that can list their keys.
type Lister interface {
	// List returns the keys that start with prefix. The order of the
	// keys is unspecified, and keys created or deleted concurrently may
	// or may not be returned.
	List(ctx context.Context, prefix string) iter.Seq2[string, error]
}

// NotExistError returns an error wrapping ErrNotExist that identifies key. It
// is intended for use by Store implementations, so that the errors they
// return are worded alike.
func NotExistError(key string) error {
	return fmt.Errorf("%q: %w", key, ErrNotExist)
}

// ConflictError returns an error wrapping ErrConflict that identifies key and
// why the precondition was not met. It is intended for use by Store
// implementations, so that the errors they return are worded alike.
func ConflictError(key, reason string) error {
	return fmt.Errorf("%q: %w: %s", key, ErrConflict, reason)
}

// ContentVersion returns a Version derived from the contents of data. It is
// intended for implementations that do not maintain versions natively.
func ContentVersion(data []byte) Version {
	sum := sha256.Sum256(data)
	return Version(hex.EncodeToString(sum[:16]))
}
