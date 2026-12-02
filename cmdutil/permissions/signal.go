// Copyright 2026 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

package permissions

import (
	"errors"
	"fmt"
	"slices"
	"strings"
)

// KindSignal is the kind for sending a signal to a process.
const KindSignal = "signal"

// FuncSignal is the canonical name of the signal permission function. It takes
// one or more of the targets below, and is part of the essential vocabulary: a
// platform implementation must register it, or refuse it with UnsupportedFuncs,
// so that a configuration is never accepted and its signal rules ignored. See
// EssentialFuncs.
const FuncSignal = "signal"

// ErrInvalidSignalTarget is returned by ParseSignalTargets for a target it
// cannot parse.
var ErrInvalidSignalTarget = errors.New("invalid signal target")

// The processes a signal permission may name, as they are written in a
// configuration. They are relative to the confined process, which is the
// only frame of reference a configuration has.
const (
	// SignalNone permits signalling no process. It is the same as having no
	// signal permission, and is accepted so that a configuration can say so
	// explicitly. It cannot be combined with other targets.
	SignalNone = "none"
	// SignalAny permits signalling any process, including the confined process
	// itself.
	SignalAny = "any"
	// SignalSelf permits signalling the confined process itself.
	SignalSelf = "self"
	// SignalProcessGroup permits signalling the processes in the confined
	// process's process group, which includes the process itself.
	SignalProcessGroup = "process-group"
	// SignalOthers permits signalling any process other than the confined
	// process itself, whether or not it is in the same process group.
	SignalOthers = "others"
)

// The relationships a signalled process can have to the confined process, as
// they are reported in a SignalRequest. Unlike the targets of a permission
// they are mutually exclusive, so that every process is described by exactly
// one of them.
const (
	// ToSelf is the confined process itself.
	ToSelf = "self"
	// ToGroupMember is a process other than the confined process that is in its
	// process group.
	ToGroupMember = "group-member"
	// ToOutsider is a process that is not in the confined process's process
	// group.
	ToOutsider = "outsider"
)

// SignalRequest asks whether a signal may be sent to a process that has the
// relationship Target, one of ToSelf, ToGroupMember or ToOutsider, to the
// confined process.
type SignalRequest struct {
	Target string
}

// Kind returns KindSignal.
func (SignalRequest) Kind() string { return KindSignal }

// SignalTargets is the set of processes that one signal expression permits:
// the validated, canonical targets of its arguments, in the order written and
// without duplicates. It is empty for SignalNone.
//
// It is shared so that the targets mean the same thing wherever they are
// enforced. An implementation that cannot enforce one of them, for example
// because its mechanism has no notion of a process group, rejects the
// configuration rather than enforcing less than was written.
type SignalTargets []string

// ParseSignalTargets validates the arguments of a signal expression, each of
// which must be one of SignalNone, SignalAny, SignalSelf, SignalProcessGroup
// or SignalOthers.
func ParseSignalTargets(args ...string) (SignalTargets, error) {
	if len(args) == 0 {
		return nil, fmt.Errorf("%w: at least one target is required", ErrInvalidSignalTarget)
	}
	targets := SignalTargets{}
	none := false
	for _, a := range args {
		t := strings.TrimSpace(a)
		switch t {
		case SignalNone:
			none = true
		case SignalAny, SignalSelf, SignalProcessGroup, SignalOthers:
			if !slices.Contains(targets, t) {
				targets = append(targets, t)
			}
		default:
			return nil, fmt.Errorf("%w %q: expected one of %v, %v, %v, %v or %v",
				ErrInvalidSignalTarget, a, SignalNone, SignalAny, SignalSelf, SignalProcessGroup, SignalOthers)
		}
	}
	if none && len(targets) > 0 {
		return nil, fmt.Errorf("%w: %v cannot be combined with other targets", ErrInvalidSignalTarget, SignalNone)
	}
	return targets, nil
}

// Includes reports whether the target, one of the Signal constants other than
// SignalNone, was named.
func (t SignalTargets) Includes(target string) bool {
	return slices.Contains(t, target)
}

// Matches reports whether req is a signal that the targets permit.
func (t SignalTargets) Matches(req SignalRequest) bool {
	for _, target := range t {
		switch target {
		case SignalAny:
			return true
		case SignalSelf:
			if req.Target == ToSelf {
				return true
			}
		case SignalProcessGroup:
			if req.Target == ToSelf || req.Target == ToGroupMember {
				return true
			}
		case SignalOthers:
			if req.Target == ToGroupMember || req.Target == ToOutsider {
				return true
			}
		}
	}
	return false
}

// String renders the targets as they are written in a configuration.
func (t SignalTargets) String() string {
	if len(t) == 0 {
		return SignalNone
	}
	return strings.Join(t, ", ")
}
