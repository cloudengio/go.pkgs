// Copyright 2026 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

package netutil_test

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"strings"
	"sync/atomic"
	"testing"
	"time"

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
		{"0.1.2.3", false},
		{"192.0.0.192", false},
		{"192.0.2.1", false},
		{"198.18.0.1", false},
		{"240.0.0.1", false},
		{"100.100.100.200", false},
		{"2001:db8::1", false},
		{"2001:0:4136:e378:8000:63bf:3fff:fdd2", false},
		{"64:ff9b::7f00:1", false},
		{"64:ff9b::a9fe:a9fe", false},
		{"64:ff9b::5db8:d822", true},
		{"2002:7f00:1::", false},
		{"2002:5db8:d822::1", true},
		{"fe80::1%eth0", false},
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

func stubDialer(opts ...netutil.PolicyDialerOption) (*netutil.PolicyDialer, *[]string) {
	var dialed []string
	all := []netutil.PolicyDialerOption{
		netutil.WithLookupFunc(func(context.Context, string, string) ([]netip.Addr, error) {
			return []netip.Addr{netip.MustParseAddr("93.184.216.34")}, nil
		}),
		netutil.WithDialFunc(func(_ context.Context, _, addr string) (net.Conn, error) {
			dialed = append(dialed, addr)
			return nil, errors.New("stub")
		}),
	}
	return netutil.NewPolicyDialer(append(all, opts...)...), &dialed
}

func TestPolicySeesCanonicalHost(t *testing.T) {
	var seen []string
	d, _ := stubDialer(netutil.WithDialPolicy(&netutil.SSRFPolicy{
		CheckHost: func(_, host string, _ int) error {
			seen = append(seen, host)
			if host == "evil.com" {
				return errors.New("denied")
			}
			return nil
		},
	}))
	for _, addr := range []string{"evil.com:443", "EVIL.com:443", "evil.com.:443", " Evil.Com.:443"} {
		if _, err := d.DialContext(t.Context(), "tcp", addr); err == nil || err.Error() != "denied" {
			t.Errorf("%q: got %v, want denied", addr, err)
		}
	}
	if len(seen) != 4 {
		t.Errorf("policy saw %v", seen)
	}
}

type domainPolicy struct {
	netutil.SSRFPolicy
	domains []string
}

func (p *domainPolicy) CheckDomain(host string) error {
	p.domains = append(p.domains, host)
	if host == "evil.com" {
		return netutil.ErrPolicyDenied
	}
	return nil
}

func TestResolveAndCheck(t *testing.T) {
	d, _ := stubDialer()
	p := &domainPolicy{}
	if _, err := d.ResolveAndCheck(t.Context(), p, "tcp", "Evil.com."); !errors.Is(err, netutil.ErrPolicyDenied) {
		t.Errorf("got %v", err)
	}
	ips, err := d.ResolveAndCheck(t.Context(), p, "tcp", "ok.example")
	if err != nil || len(ips) != 1 {
		t.Errorf("got %v, %v", ips, err)
	}
	// IP literals bypass CheckDomain but not CheckIP.
	if _, err := d.ResolveAndCheck(t.Context(), p, "tcp", "[::1]"); !errors.Is(err, netutil.ErrPolicyDenied) {
		t.Errorf("got %v", err)
	}
	if _, err := d.ResolveAndCheck(t.Context(), p, "tcp", "bad host"); !errors.Is(err, netutil.ErrPolicyDenied) {
		t.Errorf("got %v", err)
	}
	if _, err := d.ResolveAndCheck(t.Context(), nil, "tcp", "x"); !errors.Is(err, netutil.ErrPolicyDenied) {
		t.Errorf("got %v", err)
	}
	if want := []string{"evil.com", "ok.example"}; strings.Join(p.domains, ",") != strings.Join(want, ",") {
		t.Errorf("CheckDomain saw %v, want %v", p.domains, want)
	}
}

func TestNilPolicyDenies(t *testing.T) {
	var typedNil atomic.Pointer[netutil.SSRFPolicy]
	d, dialed := stubDialer(netutil.WithDialPolicyFunc(func() netutil.DialPolicy { return typedNil.Load() }))
	if _, err := d.DialContext(t.Context(), "tcp", "example.com:443"); !errors.Is(err, netutil.ErrPolicyDenied) {
		t.Errorf("typed nil: got %v", err)
	}
	d, _ = stubDialer(netutil.WithDialPolicyFunc(func() netutil.DialPolicy { return nil }))
	if _, err := d.DialContext(t.Context(), "tcp", "example.com:443"); !errors.Is(err, netutil.ErrPolicyDenied) {
		t.Errorf("nil: got %v", err)
	}
	if len(*dialed) != 0 {
		t.Errorf("dialed %v", *dialed)
	}
}

func TestErrDeniedAndOptions(t *testing.T) {
	sentinel := errors.New("mine")
	d, dialed := stubDialer(
		netutil.WithDialPolicy(&netutil.SSRFPolicy{ErrDenied: sentinel}),
		netutil.WithAllowedNetworks("tcp4"),
	)
	if _, err := d.DialContext(t.Context(), "tcp", "example.com:443"); !errors.Is(err, netutil.ErrPolicyDenied) {
		t.Errorf("unsupported network: got %v", err)
	}
	if _, err := d.DialContext(t.Context(), "tcp4", "127.0.0.1:443"); !errors.Is(err, sentinel) {
		t.Errorf("policy denial: got %v", err)
	}
	// A later policy option replaces an earlier one of either kind.
	d, _ = stubDialer(
		netutil.WithDialPolicyFunc(func() netutil.DialPolicy { return &netutil.SSRFPolicy{ErrDenied: sentinel} }),
		netutil.WithDialPolicy(&netutil.SSRFPolicy{AllowPrivateIPs: true}),
	)
	if _, err := d.DialContext(t.Context(), "tcp", "127.0.0.1:443"); err == nil || errors.Is(err, sentinel) {
		t.Errorf("WithDialPolicy should replace the func: %v", err)
	}
	if len(*dialed) != 0 {
		t.Errorf("dialed %v", *dialed)
	}
}

func TestCanonicalizeHostOption(t *testing.T) {
	var got string
	d := netutil.NewPolicyDialer(
		netutil.WithCanonicalizeHost(func(h string) (string, error) {
			if h == "bad" {
				return "", errors.New("rejected")
			}
			return "canon." + h, nil
		}),
		netutil.WithLookupFunc(func(_ context.Context, _, host string) ([]netip.Addr, error) {
			got = host
			return []netip.Addr{netip.MustParseAddr("93.184.216.34")}, nil
		}),
		netutil.WithDialFunc(func(context.Context, string, string) (net.Conn, error) { return nil, errors.New("stub") }),
	)
	if _, err := d.DialContext(t.Context(), "tcp", "bad:443"); err == nil || err.Error() != "rejected" {
		t.Errorf("got %v", err)
	}
	_, _ = d.DialContext(t.Context(), "tcp", "x:443")
	if !strings.HasPrefix(got, "canon.") {
		t.Errorf("lookup saw %q", got)
	}
}

func TestWithPolicyDialer(t *testing.T) {
	d := netutil.NewPolicyDialer(
		netutil.WithDialPolicy(&netutil.SSRFPolicy{AllowPrivateIPs: true}),
		netutil.WithPolicyDialer(&netutil.Dialer{Dialer: net.Dialer{Timeout: time.Second}}),
	)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Skip(err)
	}
	defer ln.Close()
	conn, err := d.DialContext(t.Context(), "tcp", ln.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	conn.Close()
}

func TestDialTimeoutBoundsAllAddresses(t *testing.T) {
	var calls int
	d := netutil.NewPolicyDialer(
		netutil.WithDialTimeout(50*time.Millisecond),
		netutil.WithLookupFunc(func(context.Context, string, string) ([]netip.Addr, error) {
			return []netip.Addr{netip.MustParseAddr("93.184.216.34"), netip.MustParseAddr("93.184.216.35"), netip.MustParseAddr("93.184.216.36")}, nil
		}),
		netutil.WithDialFunc(func(ctx context.Context, _, _ string) (net.Conn, error) {
			calls++
			<-ctx.Done()
			return nil, ctx.Err()
		}),
	)
	start := time.Now()
	if _, err := d.DialContext(t.Context(), "tcp", "example.com:443"); err == nil {
		t.Fatal("expected an error")
	}
	if calls != 1 || time.Since(start) > 500*time.Millisecond {
		t.Errorf("calls=%d after %v: the timeout should bound all attempts", calls, time.Since(start))
	}
}
