// Copyright 2025 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

package netutil_test

import (
	"net/netip"
	"slices"
	"testing"

	"cloudeng.io/net/netutil"
)

func TestParseAddrOrPrefix(t *testing.T) {
	for _, tc := range []struct {
		input string
		want  string
	}{
		{"192.168.1.1", "192.168.1.1/32"},
		{"192.168.1.1/32", "192.168.1.1/32"},
		{"192.168.1.1/24", "192.168.1.1/24"},
		{"::1", "::1/128"},
		{"::1/128", "::1/128"},
	} {
		addr, err := netutil.ParseAddrOrPrefix(tc.input)
		if err != nil {
			t.Errorf("ParseAddrOrPrefix(%q): %v", tc.input, err)
			continue
		}
		if got := addr.String(); got != tc.want {
			t.Errorf("ParseAddrOrPrefix(%q): got %v, want %v", tc.input, got, tc.want)
		}
	}
}

func TestParseAddrIgnoringPort(t *testing.T) {
	for _, tc := range []struct {
		input string
		want  string
	}{
		{"192.168.1.1", "192.168.1.1"},
		{"192.168.1.1:80", "192.168.1.1"},
		{"[::1]:80", "::1"},
		{"::1", "::1"},
	} {
		addr, err := netutil.ParseAddrIgnoringPort(tc.input)
		if err != nil {
			t.Errorf("ParseAddrIgnoringPort(%q): %v", tc.input, err)
			continue
		}
		if got := addr.String(); got != tc.want {
			t.Errorf("ParseAddrIgnoringPort(%q): got %v, want %v", tc.input, got, tc.want)
		}
	}
}

func TestParseAddrDefaultPort(t *testing.T) {
	for _, tc := range []struct {
		input       string
		defaultPort string
		want        string
	}{
		{"192.168.1.1:80", "443", "192.168.1.1:80"},
		{"192.168.1.1", "80", "192.168.1.1:80"},
		{"192.168.1.1", "http", "192.168.1.1:80"},
		{"192.168.1.1", "https", "192.168.1.1:443"},
		{"::1", "80", "[::1]:80"},
		{"", "80", "[::]:80"},
		{"", "http", "[::]:80"},
		{"", "https", "[::]:443"},
		{":80", "443", "[::]:80"},
	} {
		addr, err := netutil.ParseAddrDefaultPort(tc.input, tc.defaultPort)
		if err != nil {
			t.Errorf("ParseAddrDefaultPort(%q, %q): %v", tc.input, tc.defaultPort, err)
			continue
		}
		if got := addr.String(); got != tc.want {
			t.Errorf("ParseAddrDefaultPort(%q, %q): got %v, want %v", tc.input, tc.defaultPort, got, tc.want)
		}
	}
}

func TestHTTPServerAddr(t *testing.T) {
	for _, tc := range []struct {
		addr netip.AddrPort
		want string
	}{
		{netip.AddrPortFrom(netip.MustParseAddr("0.0.0.0"), 80), ":http"},
		{netip.AddrPortFrom(netip.MustParseAddr("0.0.0.0"), 443), ":https"},
		{netip.AddrPortFrom(netip.MustParseAddr("1.1.1.1"), 80), "1.1.1.1:http"},
		{netip.AddrPortFrom(netip.MustParseAddr("1.1.1.1"), 443), "1.1.1.1:https"},
		{netip.AddrPortFrom(netip.MustParseAddr("1.1.1.1"), 8080), "1.1.1.1:8080"},
	} {
		if got := netutil.HTTPServerAddr(tc.addr); got != tc.want {
			t.Errorf("HTTPServerAddr(%v): got %v, want %v", tc.addr, got, tc.want)
		}
	}

}

func TestResolveInFunctions(t *testing.T) {
	testCases := []struct {
		name string
		run  func() (string, error)
		want []string
	}{
		{
			name: "ParseAddrOrPrefix",
			run: func() (string, error) {
				addr, err := netutil.ParseAddrOrPrefix("localhost")
				if err != nil {
					return "", err
				}
				return addr.String(), nil
			},
			want: []string{"127.0.0.1/32", "::1/128"},
		},
		{
			name: "ParseAddrIgnoringPort",
			run: func() (string, error) {
				addr, err := netutil.ParseAddrIgnoringPort("localhost:80")
				if err != nil {
					return "", err
				}
				return addr.String(), nil
			},
			want: []string{"127.0.0.1", "::1"},
		},
		{
			name: "ParseAddrDefaultPort",
			run: func() (string, error) {
				ap, err := netutil.ParseAddrDefaultPort("localhost", "80")
				if err != nil {
					return "", err
				}
				return ap.String(), nil
			},
			want: []string{"127.0.0.1:80", "[::1]:80"},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := tc.run()
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if !slices.Contains(tc.want, got) {
				t.Errorf("got %q, want one of %v", got, tc.want)
			}
		})
	}
}

func TestEnsureHostPort(t *testing.T) {
	for _, tc := range []struct {
		addr, port, want string
	}{
		{"192.168.1.1:80", "443", "192.168.1.1:80"},
		{"[::1]:80", "443", "[::1]:80"},
		{":80", "443", ":80"},
		{"192.168.1.1", "53", "192.168.1.1:53"},
		{"example.com", "80", "example.com:80"},
		{"::1", "53", "[::1]:53"},
		{"[::1]", "53", "[::1]:53"},
		{"", "80", ":80"},
	} {
		if got := netutil.EnsureHostPort(tc.addr, tc.port); got != tc.want {
			t.Errorf("EnsureHostPort(%q, %q): got %q, want %q", tc.addr, tc.port, got, tc.want)
		}
	}
}

func TestResolve(t *testing.T) {
	for _, tc := range []struct {
		input string
		want  []string
	}{
		{"localhost:80", []string{"127.0.0.1:80", "[::1]:80"}},
		{"localhost", []string{"127.0.0.1", "::1"}},
		{"localhost:http", []string{"127.0.0.1:http", "[::1]:http"}},
		{"localhost:https", []string{"127.0.0.1:https", "[::1]:https"}},
		{"127.0.0.1:80", []string{"127.0.0.1:80"}},
		{"[::1]:80", []string{"[::1]:80"}},
		{"host.invalid:80", []string{"host.invalid:80"}},
		{"host.invalid", []string{"host.invalid"}},
		{"", []string{""}},
		{":80", []string{":80"}},
	} {
		got := netutil.Resolve(tc.input)
		found := slices.Contains(tc.want, got)
		if !found {
			t.Errorf("Resolve(%q): got %v, want one of %v", tc.input, got, tc.want)
		}
	}
}

func TestSplitHostPort(t *testing.T) {
	for _, tc := range []struct {
		input    string
		wantHost string
		wantPort int
		wantErr  bool
	}{
		{"example.com:80", "example.com", 80, false},
		{"127.0.0.1:443", "127.0.0.1", 443, false},
		{"[::1]:8080", "::1", 8080, false},
		{":1", "", 1, false},
		{"example.com:65535", "example.com", 65535, false},
		{"example.com", "", 0, true},
		{"example.com:0", "", 0, true},
		{"example.com:65536", "", 0, true},
		{"example.com:http", "", 0, true},
		{"example.com:+80", "", 0, true},
		{"example.com:080", "", 0, true},
		{"example.com:", "", 0, true},
		{"::1", "", 0, true},
		{"", "", 0, true},
	} {
		host, port, err := netutil.SplitHostPort(tc.input)
		if (err != nil) != tc.wantErr {
			t.Errorf("SplitHostPort(%q) err=%v, wantErr=%v", tc.input, err, tc.wantErr)
			continue
		}
		if err == nil && (host != tc.wantHost || port != tc.wantPort) {
			t.Errorf("SplitHostPort(%q) = (%q, %d), want (%q, %d)",
				tc.input, host, port, tc.wantHost, tc.wantPort)
		}
	}
}

func TestSplitHostPortDefault(t *testing.T) {
	for _, tc := range []struct {
		hostport    string
		defaultPort string
		wantHost    string
		wantPort    int
		wantErr     bool
	}{
		{"example.com:8443", "443", "example.com", 8443, false},
		{"example.com", "443", "example.com", 443, false},
		{"example.com", "http", "example.com", 80, false},
		{"example.com", "https", "example.com", 443, false},
		{"127.0.0.1", "80", "127.0.0.1", 80, false},
		{"[::1]:8080", "443", "::1", 8080, false},
		{"[::1]", "443", "::1", 443, false},
		{" [2001:db8::1] ", "443", "2001:db8::1", 443, false},
		{"2001:db8::1", "443", "2001:db8::1", 443, false},
		{"", "443", "", 443, false},
		{"example.com:0", "443", "", 0, true},
		{"example.com:70000", "443", "", 0, true},
		{"example.com:bad", "443", "", 0, true},
		{"example.com", "0", "", 0, true},
		{"example.com", "notaport", "", 0, true},
		{"[::1", "443", "", 0, true},
		{"example.com:", "443", "", 0, true},
		{"[::1]:", "443", "", 0, true},
		{"fe80::1%eth0", "443", "fe80::1%eth0", 443, false},
		{"a:b:c", "443", "", 0, true},
	} {
		host, port, err := netutil.SplitHostPortDefault(tc.hostport, tc.defaultPort)
		if (err != nil) != tc.wantErr {
			t.Errorf("SplitHostPortDefault(%q, %q) err=%v, wantErr=%v",
				tc.hostport, tc.defaultPort, err, tc.wantErr)
			continue
		}
		if err == nil && (host != tc.wantHost || port != tc.wantPort) {
			t.Errorf("SplitHostPortDefault(%q, %q) = (%q, %d), want (%q, %d)",
				tc.hostport, tc.defaultPort, host, port, tc.wantHost, tc.wantPort)
		}
	}
}
