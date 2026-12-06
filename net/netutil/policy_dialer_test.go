// Copyright 2026 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

package netutil_test

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"sync/atomic"
	"testing"

	"cloudeng.io/net/netutil"
)

func TestIsPublicIP(t *testing.T) {
	for _, tc := range []struct {
		addr string
		want bool
	}{
		{"93.184.216.34", true},
		{"2606:2800:220:1:248:1893:25c8:1946", true},
		{"127.0.0.1", false},
		{"10.0.0.1", false},
		{"172.16.0.1", false},
		{"192.168.1.1", false},
		{"169.254.169.254", false},
		{"100.64.0.1", false},
		{"0.0.0.0", false},
		{"224.0.0.1", false},
		{"::1", false},
		{"fe80::1", false},
		{"fc00::1", false},
		{"::ffff:127.0.0.1", false},
		{"::ffff:93.184.216.34", true},
	} {
		ip := netip.MustParseAddr(tc.addr)
		if got := netutil.IsPublicIP(ip); got != tc.want {
			t.Errorf("IsPublicIP(%s) = %v, want %v", tc.addr, got, tc.want)
		}
	}
	if netutil.IsPublicIP(netip.Addr{}) {
		t.Error("IsPublicIP(zero) = true, want false")
	}
}

func TestSSRFDialerAndRebindProtection(t *testing.T) {
	var dialed []string
	var lookups atomic.Int32
	d := netutil.NewSSRFDialer(
		netutil.WithDialPolicy(&netutil.SSRFPolicy{
			AllowPorts: []int{443},
		}),
		netutil.WithLookupFunc(func(_ context.Context, _, host string) ([]netip.Addr, error) {
			lookups.Add(1)
			switch host {
			case "public.example":
				return []netip.Addr{netip.MustParseAddr("93.184.216.34")}, nil
			case "rebind.example":
				return []netip.Addr{
					netip.MustParseAddr("93.184.216.34"),
					netip.MustParseAddr("169.254.169.254"),
				}, nil
			default:
				return nil, errors.New("no such host")
			}
		}),
		netutil.WithDialFunc(func(_ context.Context, _, addr string) (net.Conn, error) {
			dialed = append(dialed, addr)
			c1, c2 := net.Pipe()
			_ = c2.Close()
			return c1, nil
		}),
	)

	// Denied port fails before DNS lookup.
	if _, err := d.DialContext(t.Context(), "tcp", "public.example:80"); !errors.Is(err, netutil.ErrPolicyDenied) {
		t.Fatalf("expected ErrPolicyDenied for port 80, got %v", err)
	}
	if lookups.Load() != 0 {
		t.Fatalf("denied port triggered %d DNS lookups", lookups.Load())
	}

	// Unsupported network fails.
	if _, err := d.DialContext(t.Context(), "udp", "public.example:443"); !errors.Is(err, netutil.ErrPolicyDenied) {
		t.Fatalf("expected ErrPolicyDenied for udp, got %v", err)
	}

	// Literal private/metadata IP fails without dialing.
	for _, ipTarget := range []string{"127.0.0.1:443", "[::1]:443", "169.254.169.254:443", "[::ffff:127.0.0.1]:443"} {
		if _, err := d.DialContext(t.Context(), "tcp", ipTarget); !errors.Is(err, netutil.ErrPolicyDenied) {
			t.Errorf("DialContext(%s) = %v, want ErrPolicyDenied", ipTarget, err)
		}
	}

	// Mixed public + metadata DNS response fails cleanly without dialing.
	if _, err := d.DialContext(t.Context(), "tcp", "rebind.example:443"); !errors.Is(err, netutil.ErrPolicyDenied) {
		t.Fatalf("expected ErrPolicyDenied for rebind.example, got %v", err)
	}
	if len(dialed) != 0 {
		t.Fatalf("blocked targets triggered unexpected dials: %v", dialed)
	}

	// Public target dials the resolved IP directly.
	conn, err := d.DialContext(t.Context(), "tcp", "public.example:443")
	if err != nil {
		t.Fatalf("DialContext public.example: %v", err)
	}
	_ = conn.Close()
	if len(dialed) != 1 || dialed[0] != "93.184.216.34:443" {
		t.Fatalf("dialed = %v, want [93.184.216.34:443]", dialed)
	}
}

func TestPolicyDialerDynamicPolicy(t *testing.T) {
	var current atomic.Pointer[netutil.SSRFPolicy]
	current.Store(&netutil.SSRFPolicy{AllowPorts: []int{443}})

	d := netutil.NewPolicyDialer(
		netutil.WithDialPolicyFunc(func() netutil.DialPolicy { return current.Load() }),
		netutil.WithDialFunc(func(_ context.Context, _, _ string) (net.Conn, error) {
			c1, c2 := net.Pipe()
			_ = c2.Close()
			return c1, nil
		}),
	)

	if _, err := d.DialContext(t.Context(), "tcp", "127.0.0.1:443"); !errors.Is(err, netutil.ErrPolicyDenied) {
		t.Fatalf("expected private IP denial before reload, got %v", err)
	}

	current.Store(&netutil.SSRFPolicy{AllowPrivateIPs: true, AllowPorts: []int{443}})
	conn, err := d.DialContext(t.Context(), "tcp", "127.0.0.1:443")
	if err != nil {
		t.Fatalf("DialContext after policy update: %v", err)
	}
	_ = conn.Close()
}
