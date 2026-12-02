// Copyright 2026 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

package permissions

import (
	"errors"
	"fmt"
	"strings"
)

// KindSignal is the kind for sending a signal to a process.
const KindSignal = "signal"

// FuncSignal is the canonical name of the signal permission function. It takes
// exactly one of the targets below, and is part of the essential vocabulary: a
// platform implementation must register it, or refuse it with UnsupportedFuncs,
// so that a configuration is never accepted and its signal rules ignored. See
// EssentialFuncs.
const FuncSignal = "signal"

// ErrInvalidSignalTarget is returned by ParseSignalTarget for a target it
// cannot parse.
var ErrInvalidSignalTarget = errors.New("invalid signal target")

// SignalTarget names the processes a signal permission covers, relative to the
// confined process, which is the only frame of reference a configuration has.
// It is one of the Signal constants.
//
// There is one per permission rather than a list because the targets form a
// lattice - self within process-group, process-group and others together making
// up any - so that every combination is already another target. Several rules
// may still be written, and are combined as rules always are.
type SignalTarget string

const (
	// SignalNone permits signalling no process. It is the same as having no
	// signal permission, and is accepted so that a configuration can say so
	// explicitly.
	SignalNone SignalTarget = "none"
	// SignalAny permits signalling any process, including the confined process
	// itself.
	SignalAny SignalTarget = "any"
	// SignalSelf permits signalling the confined process itself.
	SignalSelf SignalTarget = "self"
	// SignalProcessGroup permits signalling the processes in the confined
	// process's process group, which includes the process itself.
	SignalProcessGroup SignalTarget = "process-group"
	// SignalOthers permits signalling any process other than the confined
	// process itself, whether or not it is in the same process group.
	SignalOthers SignalTarget = "others"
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

// ParseSignalTarget validates the argument of a signal expression, which must
// be one of the Signal constants. An implementation that cannot enforce the
// target it names, for example because its mechanism has no notion of a process
// group, rejects the configuration rather than enforcing less than was written.
func ParseSignalTarget(arg string) (SignalTarget, error) {
	switch t := SignalTarget(strings.TrimSpace(arg)); t {
	case SignalNone, SignalAny, SignalSelf, SignalProcessGroup, SignalOthers:
		return t, nil
	}
	return "", fmt.Errorf("%w %q: expected one of %v, %v, %v, %v or %v",
		ErrInvalidSignalTarget, arg, SignalNone, SignalAny, SignalSelf, SignalProcessGroup, SignalOthers)
}

// String returns the target as it is written in a configuration.
func (t SignalTarget) String() string { return string(t) }

// Matches reports whether req is a signal that the target permits.
func (t SignalTarget) Matches(req SignalRequest) bool {
	switch t {
	case SignalNone:
		return false
	case SignalAny:
		return true
	case SignalSelf:
		return req.Target == ToSelf
	case SignalProcessGroup:
		return req.Target == ToSelf || req.Target == ToGroupMember
	case SignalOthers:
		return req.Target == ToGroupMember || req.Target == ToOutsider
	}
	return false
}
