// Copyright 2026 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

package permissions

import (
	"errors"
	"fmt"
	"net"
	"net/netip"
	"strconv"
	"strings"
)

// KindNetConnect is the kind for making an outbound network connection.
//
// Outbound only. Inbound access is not part of the essential vocabulary
// because the programs this is for - confining a command that was asked to do
// something - have no business listening, and because a function that only one
// mechanism can enforce would be ignored everywhere else. An implementation
// that can confine inbound access registers its own function for it.
const KindNetConnect = "net-connect"

// FuncNetConnect is the canonical name of the outbound network permission
// function. It takes one or more targets in the form accepted by
// ParseNetTarget. See EssentialFuncs.
const FuncNetConnect = "net_connect"

// ErrInvalidNetTarget is returned by ParseNetTarget for a target it cannot
// parse.
var ErrInvalidNetTarget = errors.New("invalid network target")

// The transport protocols a target may name. A target that names neither
// matches both, which is what a configuration usually means.
const (
	NetTCP = "tcp"
	NetUDP = "udp"
)

// NetRequest asks whether an outbound connection to Host on Port may be made.
//
// Host is the host as the caller has it, which is whatever the confined
// program asked for: an address, or a name if the mechanism sees names.
// Network is NetTCP or NetUDP, or empty where the mechanism does not
// distinguish them.
type NetRequest struct {
	Network string
	Host    string
	Port    int
}

// Kind returns KindNetConnect.
func (NetRequest) Kind() string { return KindNetConnect }

// NetTarget is one parsed argument of net_connect: the set of connections one
// expression permits.
//
// It is shared so that a target means the same thing wherever it is enforced.
// Matching is by host as written, compared as an address where both sides are
// addresses, and never by resolving a name: a rule written against a name and
// a connection made to an address it resolves to do not match, because what a
// name resolves to is not something a policy can pin down. A policy that must
// hold is written against addresses, which is also the form most mechanisms
// enforce in.
type NetTarget struct {
	// Network is NetTCP, NetUDP, or empty for either.
	Network string
	// Host is the host the target names, or "*" for any host.
	Host string
	// Port is the port the target names, or 0 for any port.
	Port int
}

// ParseNetTarget parses a target of the form [network://]host:port, where
// network is tcp or udp and may be omitted to mean either, host may be "*" to
// mean any host, and port may be "*" to mean any port. An IPv6 address is
// written in brackets, as elsewhere in the standard library.
//
//	127.0.0.1:8080        the proxy on the loopback interface
//	tcp://10.0.0.0:443    one address, over TCP only
//	api.example.com:443   one name, as the caller would write it
//	[::1]:*               any port on the IPv6 loopback address
//	*:53                  one port anywhere
func ParseNetTarget(s string) (NetTarget, error) {
	rest := strings.TrimSpace(s)
	var network string
	if scheme, after, ok := strings.Cut(rest, "://"); ok {
		switch scheme {
		case NetTCP, NetUDP:
			network, rest = scheme, after
		default:
			return NetTarget{}, fmt.Errorf("%w %q: unknown network %q: expected %v or %v",
				ErrInvalidNetTarget, s, scheme, NetTCP, NetUDP)
		}
	}
	host, port, err := net.SplitHostPort(rest)
	if err != nil {
		return NetTarget{}, fmt.Errorf("%w %q: expected [network://]host:port", ErrInvalidNetTarget, s)
	}
	if host == "" {
		return NetTarget{}, fmt.Errorf("%w %q: no host: use * for any host", ErrInvalidNetTarget, s)
	}
	t := NetTarget{Network: network, Host: host}
	if port != "*" {
		n, err := strconv.ParseUint(port, 10, 16)
		if err != nil || n < 1 {
			return NetTarget{}, fmt.Errorf("%w %q: invalid port %q: expected 1-65535 or *",
				ErrInvalidNetTarget, s, port)
		}
		t.Port = int(n)
	}
	return t, nil
}

// String renders the target in the form ParseNetTarget accepts, which is how
// it is reported in diagnostics and in the record of what a command was
// granted.
func (t NetTarget) String() string {
	host := t.Host
	if strings.Contains(host, ":") {
		host = "[" + host + "]"
	}
	port := "*"
	if t.Port != 0 {
		port = strconv.Itoa(t.Port)
	}
	if t.Network == "" {
		return host + ":" + port
	}
	return t.Network + "://" + host + ":" + port
}

// AnyHost reports whether the target names every host.
func (t NetTarget) AnyHost() bool { return t.Host == "*" }

// AnyPort reports whether the target names every port.
func (t NetTarget) AnyPort() bool { return t.Port == 0 }

// Addr returns the address the target names, and whether it names one at all
// rather than a host name or any host. An implementation that can only enforce
// addresses uses it to reject a target it would otherwise have to ignore.
func (t NetTarget) Addr() (netip.Addr, bool) {
	addr, err := netip.ParseAddr(t.Host)
	if err != nil {
		return netip.Addr{}, false
	}
	return addr.Unmap(), true
}

// IsLoopback reports whether the target names the loopback interface, by
// address or by the name reserved for it. It is here because confining a
// process to a proxy on the loopback interface is the case every mechanism can
// express and several can express only.
func (t NetTarget) IsLoopback() bool {
	if strings.EqualFold(t.Host, "localhost") {
		return true
	}
	addr, ok := t.Addr()
	return ok && addr.IsLoopback()
}

// Matches reports whether req is one of the connections the target permits.
// A request that does not name a network matches a target for either, and
// hosts are compared as written (addresses in canonical notation), so a deny
// rule only stops connections whose caller has normalised the host.
func (t NetTarget) Matches(req NetRequest) bool {
	if t.Network != "" && req.Network != "" && t.Network != req.Network {
		return false
	}
	if !t.AnyPort() && t.Port != req.Port {
		return false
	}
	return t.matchesHost(req.Host)
}

func (t NetTarget) matchesHost(host string) bool {
	if t.AnyHost() {
		return true
	}
	if strings.EqualFold(t.Host, host) {
		return true
	}
	// Addresses are compared as addresses, so that a rule and a request which
	// name the same address in different notations are the same address.
	want, ok := t.Addr()
	if !ok {
		return false
	}
	got, err := netip.ParseAddr(host)
	return err == nil && want == got.Unmap()
}
