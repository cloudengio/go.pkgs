// Copyright 2026 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

package permissions_test

import (
	"errors"
	"strings"
	"testing"

	"cloudeng.io/cmdutil/permissions"
)

// TestParseNetTarget verifies what a target may say, and that it renders back
// into the form it was written in: the rendered form is what appears in the
// record of what a command was granted, so it has to be the same language.
func TestParseNetTarget(t *testing.T) {
	for _, tc := range []struct {
		in   string
		want permissions.NetTarget
		str  string
	}{
		{"127.0.0.1:8080",
			permissions.NetTarget{Host: "127.0.0.1", Port: 8080}, "127.0.0.1:8080"},
		{"tcp://10.0.0.1:443",
			permissions.NetTarget{Network: "tcp", Host: "10.0.0.1", Port: 443}, "tcp://10.0.0.1:443"},
		{"udp://*:53",
			permissions.NetTarget{Network: "udp", Host: "*", Port: 53}, "udp://*:53"},
		{"api.example.com:443",
			permissions.NetTarget{Host: "api.example.com", Port: 443}, "api.example.com:443"},
		{"[::1]:*",
			permissions.NetTarget{Host: "::1"}, "[::1]:*"},
		// Leading and trailing space is the usual accident of writing a list
		// in YAML, and says nothing about the target.
		{" localhost:8080 ",
			permissions.NetTarget{Host: "localhost", Port: 8080}, "localhost:8080"},
	} {
		got, err := permissions.ParseNetTarget(tc.in)
		if err != nil {
			t.Errorf("%v: %v", tc.in, err)
			continue
		}
		if got != tc.want {
			t.Errorf("%v: got %#v, want %#v", tc.in, got, tc.want)
		}
		if got.String() != tc.str {
			t.Errorf("%v: got %v, want %v", tc.in, got.String(), tc.str)
		}
	}
}

// TestParseNetTargetErrors verifies that a target which cannot be enforced as
// written is refused when the configuration is compiled. Each of these would
// otherwise have to be interpreted, and the interpretations worth having are
// all narrower or wider than what was written.
func TestParseNetTargetErrors(t *testing.T) {
	for _, tc := range []struct {
		in   string
		want string
	}{
		{"", "expected [network://]host:port"},
		{"127.0.0.1", "expected [network://]host:port"},
		{":8080", "no host"},
		{"127.0.0.1:0", "invalid port"},
		{"127.0.0.1:+80", "invalid port"},
		{"127.0.0.1:65536", "invalid port"},
		{"127.0.0.1:http", "invalid port"},
		{"::1:443", "expected [network://]host:port"},
		{"icmp://127.0.0.1:0", "unknown network"},
	} {
		_, err := permissions.ParseNetTarget(tc.in)
		if err == nil {
			t.Errorf("%q: want an error", tc.in)
			continue
		}
		if !errors.Is(err, permissions.ErrInvalidNetTarget) {
			t.Errorf("%q: got %v, want %v", tc.in, err, permissions.ErrInvalidNetTarget)
		}
		if got := err.Error(); !strings.Contains(got, tc.want) {
			t.Errorf("%q: got %v, want it to mention %v", tc.in, got, tc.want)
		}
	}
}

// TestNetTargetMatches verifies what a target does and does not cover. The
// cases that matter are the ones where a configuration could be read as
// meaning more than it enforces: an unqualified network, a wildcard, and a
// name against the address it would resolve to.
func TestNetTargetMatches(t *testing.T) {
	req := func(network, host string, port int) permissions.NetRequest {
		return permissions.NetRequest{Network: network, Host: host, Port: port}
	}
	for _, tc := range []struct {
		target string
		req    permissions.NetRequest
		want   bool
	}{
		{"127.0.0.1:8080", req("tcp", "127.0.0.1", 8080), true},
		{"127.0.0.1:8080", req("udp", "127.0.0.1", 8080), true}, // either protocol
		{"tcp://127.0.0.1:8080", req("udp", "127.0.0.1", 8080), false},
		{"tcp://127.0.0.1:8080", req("", "127.0.0.1", 8080), true}, // unknown protocol
		{"127.0.0.1:8080", req("tcp", "127.0.0.1", 8081), false},
		{"127.0.0.1:*", req("tcp", "127.0.0.1", 8081), true},
		{"*:443", req("tcp", "example.com", 443), true},
		{"*:443", req("tcp", "example.com", 80), false},
		// The same address written two ways is the same address.
		{"[::1]:8080", req("tcp", "0:0:0:0:0:0:0:1", 8080), true},
		{"[::ffff:127.0.0.1]:8080", req("tcp", "127.0.0.1", 8080), true},
		// A name is matched as a name. What it resolves to is not something a
		// policy can pin down, so a rule naming it does not cover an address.
		{"localhost:8080", req("tcp", "localhost", 8080), true},
		{"localhost:8080", req("tcp", "127.0.0.1", 8080), false},
		{"api.example.com:443", req("tcp", "93.184.216.34", 443), false},
	} {
		target, err := permissions.ParseNetTarget(tc.target)
		if err != nil {
			t.Fatal(err)
		}
		if got := target.Matches(tc.req); got != tc.want {
			t.Errorf("%v against %v: got %v, want %v", tc.target, tc.req, got, tc.want)
		}
	}
}

// TestNetTargetLoopback verifies the question an implementation that can only
// confine loopback egress has to ask, and that a target naming something it
// cannot enforce answers no rather than being quietly treated as loopback.
func TestNetTargetLoopback(t *testing.T) {
	for _, tc := range []struct {
		in       string
		loopback bool
		addr     bool
	}{
		{"127.0.0.1:8080", true, true},
		{"127.0.0.53:8080", true, true},
		{"[::1]:8080", true, true},
		{"localhost:8080", true, false},
		{"LocalHost:8080", true, false},
		{"10.0.0.1:8080", false, true},
		{"*:8080", false, false},
		{"api.example.com:443", false, false},
	} {
		target, err := permissions.ParseNetTarget(tc.in)
		if err != nil {
			t.Fatal(err)
		}
		if got := target.IsLoopback(); got != tc.loopback {
			t.Errorf("%v: IsLoopback got %v, want %v", tc.in, got, tc.loopback)
		}
		if _, got := target.Addr(); got != tc.addr {
			t.Errorf("%v: Addr got %v, want %v", tc.in, got, tc.addr)
		}
	}
}
