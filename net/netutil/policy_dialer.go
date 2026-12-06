// Copyright 2026 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

package netutil

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"slices"
	"strconv"
	"strings"
	"time"
)

// ErrPolicyDenied is returned by SSRFPolicy and PolicyDialer when a dialed
// network, address, or resolved IP address is denied by policy.
var ErrPolicyDenied = errors.New("netutil: target denied by policy")

var cgnatPrefix = netip.MustParsePrefix("100.64.0.0/10")

// DialFunc dials a concrete network address (already validated by PolicyDialer).
type DialFunc func(ctx context.Context, network, addr string) (net.Conn, error)

// LookupFunc resolves host into IP addresses (defaults to net.Resolver.LookupNetIP).
type LookupFunc func(ctx context.Context, network, host string) ([]netip.Addr, error)

// DialPolicy authorizes a target before DNS resolution and validates every
// resolved IP address prior to dialing. Returning a non-nil error aborts
// resolution or dialing.
type DialPolicy interface {
	CheckTarget(network, host string, port int) error
	CheckIP(ip netip.Addr) error
}

// DomainPolicy is an optional interface that a DialPolicy may implement to also
// validate hostnames in ResolveAndCheck when no destination port is known yet.
type DomainPolicy interface {
	CheckDomain(host string) error
}

// IsPublicIP reports whether addr is a globally routable public IP address.
// It returns false for invalid, unspecified, loopback, RFC 1918 / RFC 4193
// private, link-local unicast/multicast, multicast, carrier-grade NAT
// (100.64.0.0/10), and non-global-unicast addresses.
func IsPublicIP(addr netip.Addr) bool {
	if !addr.IsValid() {
		return false
	}
	addr = addr.Unmap()
	if addr.IsPrivate() ||
		addr.IsLoopback() ||
		addr.IsLinkLocalUnicast() ||
		addr.IsLinkLocalMulticast() ||
		addr.IsMulticast() ||
		addr.IsUnspecified() ||
		!addr.IsGlobalUnicast() {
		return false
	}
	return !cgnatPrefix.Contains(addr)
}

// SSRFPolicy is a zero-dependency DialPolicy that blocks non-public IP
// addresses and optionally restricts destination ports and hostnames.
type SSRFPolicy struct {
	// AllowPrivateIPs disables blocking of non-public IP addresses.
	AllowPrivateIPs bool
	// AllowPorts, if non-empty, permits only the listed destination ports.
	AllowPorts []int
	// DenyPorts rejects any listed destination port.
	DenyPorts []int
	// CheckHost, if set, is invoked for target validation before DNS lookup.
	CheckHost func(network, host string, port int) error
	// ErrDenied, if non-nil, is wrapped when returning policy denial errors
	// instead of ErrPolicyDenied.
	ErrDenied error
}

func (p *SSRFPolicy) deniedSentinel() error {
	if p.ErrDenied != nil {
		return p.ErrDenied
	}
	return ErrPolicyDenied
}

// CheckTarget verifies port bounds, port allow/deny lists, and any CheckHost
// hook before DNS resolution occurs.
func (p *SSRFPolicy) CheckTarget(network, host string, port int) error {
	if port <= 0 || port > 65535 {
		return fmt.Errorf("%w: invalid port %d", p.deniedSentinel(), port)
	}
	if slices.Contains(p.DenyPorts, port) {
		return fmt.Errorf("%w: port %d is denied", p.deniedSentinel(), port)
	}
	if len(p.AllowPorts) > 0 && !slices.Contains(p.AllowPorts, port) {
		return fmt.Errorf("%w: port %d is not in allowlist", p.deniedSentinel(), port)
	}
	if clean := TrimIPv6(strings.TrimSpace(host)); clean == "" {
		return fmt.Errorf("%w: empty host", p.deniedSentinel())
	} else if ip, err := netip.ParseAddr(clean); err == nil {
		if err := p.CheckIP(ip); err != nil {
			return err
		}
	}
	if p.CheckHost != nil {
		return p.CheckHost(network, host, port)
	}
	return nil
}

// CheckIP verifies that ip is public unless AllowPrivateIPs is true.
func (p *SSRFPolicy) CheckIP(ip netip.Addr) error {
	if !ip.IsValid() {
		return fmt.Errorf("%w: invalid IP address", p.deniedSentinel())
	}
	u := ip.Unmap()
	if !p.AllowPrivateIPs && !IsPublicIP(u) {
		return fmt.Errorf("%w: non-public IP %s blocked", p.deniedSentinel(), u)
	}
	return nil
}

// PolicyDialerOption configures a PolicyDialer.
type PolicyDialerOption func(*policyDialerOptions)

type policyDialerOptions struct {
	policy           DialPolicy
	policyFunc       func() DialPolicy
	lookup           LookupFunc
	dial             DialFunc
	timeout          time.Duration
	canonicalizeHost func(string) (string, error)
	allowedNetworks  []string
}

// WithDialPolicy sets a static DialPolicy on PolicyDialer.
func WithDialPolicy(p DialPolicy) PolicyDialerOption {
	return func(o *policyDialerOptions) {
		o.policy = p
	}
}

// WithDialPolicyFunc supplies a function invoked on each DialContext call to
// fetch the active DialPolicy snapshot (e.g. an atomic.Pointer-backed store).
func WithDialPolicyFunc(fn func() DialPolicy) PolicyDialerOption {
	return func(o *policyDialerOptions) {
		o.policyFunc = fn
	}
}

// WithPolicyResolver sets the *net.Resolver used for DNS lookups.
func WithPolicyResolver(r *net.Resolver) PolicyDialerOption {
	return func(o *policyDialerOptions) {
		if r != nil {
			o.lookup = r.LookupNetIP
		}
	}
}

// WithLookupFunc overrides the DNS lookup function used by PolicyDialer.
func WithLookupFunc(fn LookupFunc) PolicyDialerOption {
	return func(o *policyDialerOptions) {
		o.lookup = fn
	}
}

// WithDialFunc overrides the concrete dial function invoked on validated IP
// addresses.
func WithDialFunc(fn DialFunc) PolicyDialerOption {
	return func(o *policyDialerOptions) {
		o.dial = fn
	}
}

// WithPolicyDialer configures PolicyDialer to use d (including any custom
// net.Dialer settings or RecoverNoRouteToHost behavior) when dialing validated
// IPs.
func WithPolicyDialer(d *Dialer) PolicyDialerOption {
	return func(o *policyDialerOptions) {
		if d != nil {
			o.dial = d.DialContext
		}
	}
}

// WithDialTimeout sets the timeout applied to DNS lookups and each individual IP
// dial attempt. Defaults to 10s when <= 0.
func WithDialTimeout(d time.Duration) PolicyDialerOption {
	return func(o *policyDialerOptions) {
		o.timeout = d
	}
}

// WithCanonicalizeHost overrides host normalization prior to DNS lookup. By
// default hosts have brackets trimmed, are lowercased, and any trailing dot is
// removed.
func WithCanonicalizeHost(fn func(string) (string, error)) PolicyDialerOption {
	return func(o *policyDialerOptions) {
		o.canonicalizeHost = fn
	}
}

// WithAllowedNetworks restricts which network names DialContext accepts
// (defaults to "tcp", "tcp4", "tcp6").
func WithAllowedNetworks(networks ...string) PolicyDialerOption {
	return func(o *policyDialerOptions) {
		o.allowedNetworks = append([]string(nil), networks...)
	}
}

// PolicyDialer resolves hostnames once, validates the target and every resolved
// IP against a DialPolicy, and dials the validated IP addresses directly to
// prevent DNS rebinding and SSRF.
type PolicyDialer struct {
	policyFunc       func() DialPolicy
	lookup           LookupFunc
	dial             DialFunc
	timeout          time.Duration
	canonicalizeHost func(string) (string, error)
	allowedNetworks  map[string]struct{}
}

// NewPolicyDialer constructs a PolicyDialer configured with opts. If neither a
// policy nor a policy function is supplied, it defaults to &SSRFPolicy{}.
func NewPolicyDialer(opts ...PolicyDialerOption) *PolicyDialer {
	o := policyDialerOptions{
		timeout:         10 * time.Second,
		allowedNetworks: []string{"tcp", "tcp4", "tcp6"},
	}
	for _, fn := range opts {
		if fn != nil {
			fn(&o)
		}
	}
	if o.timeout <= 0 {
		o.timeout = 10 * time.Second
	}
	policyFunc := o.policyFunc
	if policyFunc == nil {
		staticPolicy := o.policy
		if staticPolicy == nil {
			staticPolicy = &SSRFPolicy{}
		}
		policyFunc = func() DialPolicy { return staticPolicy }
	}
	lookup := o.lookup
	if lookup == nil {
		lookup = net.DefaultResolver.LookupNetIP
	}
	dial := o.dial
	if dial == nil {
		d := &Dialer{
			Dialer: net.Dialer{
				Timeout:   o.timeout,
				KeepAlive: 30 * time.Second,
			},
		}
		dial = d.DialContext
	}
	canon := o.canonicalizeHost
	if canon == nil {
		canon = defaultCanonicalizeHost
	}
	nets := make(map[string]struct{}, len(o.allowedNetworks))
	for _, n := range o.allowedNetworks {
		nets[n] = struct{}{}
	}
	return &PolicyDialer{
		policyFunc:       policyFunc,
		lookup:           lookup,
		dial:             dial,
		timeout:          o.timeout,
		canonicalizeHost: canon,
		allowedNetworks:  nets,
	}
}

// NewSSRFDialer returns a PolicyDialer using SSRFPolicy by default along with
// any additional PolicyDialerOptions (such as WithPolicyDialer or WithDialTimeout).
func NewSSRFDialer(opts ...PolicyDialerOption) *PolicyDialer {
	all := make([]PolicyDialerOption, 0, len(opts)+1)
	all = append(all, WithDialPolicy(&SSRFPolicy{}))
	all = append(all, opts...)
	return NewPolicyDialer(all...)
}

func defaultCanonicalizeHost(host string) (string, error) {
	h := strings.TrimSuffix(strings.ToLower(TrimIPv6(strings.TrimSpace(host))), ".")
	if h == "" || strings.ContainsAny(h, "/\\ \t\r\n:*") {
		return "", fmt.Errorf("%w: invalid host %q", ErrPolicyDenied, host)
	}
	return h, nil
}

// DialContext validates network and address against the dialer's active policy
// and dials a validated IP address directly.
func (d *PolicyDialer) DialContext(ctx context.Context, network, address string) (net.Conn, error) {
	return d.DialContextWithPolicy(ctx, d.policyFunc(), network, address)
}

// DialContextWithPolicy validates network and address against p and dials a
// validated IP address directly.
func (d *PolicyDialer) DialContextWithPolicy(ctx context.Context, p DialPolicy, network, address string) (net.Conn, error) {
	if _, ok := d.allowedNetworks[network]; !ok {
		return nil, fmt.Errorf("%w: unsupported network %q", ErrPolicyDenied, network)
	}
	host, port, err := SplitHostPort(address)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrPolicyDenied, err)
	}
	if p == nil {
		return nil, fmt.Errorf("%w: nil policy", ErrPolicyDenied)
	}
	if err := p.CheckTarget(network, host, port); err != nil {
		return nil, err
	}
	addrs, err := d.ResolveCheckedIPs(ctx, p, network, host)
	if err != nil {
		return nil, err
	}
	return d.DialValidatedAddrs(ctx, network, addrs, port)
}

// ResolveAndCheck validates host against p (invoking p.CheckDomain when p
// implements DomainPolicy) and returns all resolved IP addresses after
// confirming every one passes p.CheckIP.
func (d *PolicyDialer) ResolveAndCheck(ctx context.Context, p DialPolicy, network, host string) ([]netip.Addr, error) {
	if p == nil {
		return nil, fmt.Errorf("%w: nil policy", ErrPolicyDenied)
	}
	if dp, ok := p.(DomainPolicy); ok {
		clean := TrimIPv6(strings.TrimSpace(host))
		if _, err := netip.ParseAddr(clean); err != nil {
			if err := dp.CheckDomain(host); err != nil {
				return nil, err
			}
		}
	}
	return d.ResolveCheckedIPs(ctx, p, network, host)
}

// ResolveCheckedIPs resolves host (or parses it directly if an IP literal)
// and validates every resulting IP address against p.CheckIP. Callers are
// expected to have checked target/domain rules first when appropriate.
func (d *PolicyDialer) ResolveCheckedIPs(ctx context.Context, p DialPolicy, network, host string) ([]netip.Addr, error) {
	if p == nil {
		return nil, fmt.Errorf("%w: nil policy", ErrPolicyDenied)
	}
	clean := TrimIPv6(strings.TrimSpace(host))
	if ip, err := netip.ParseAddr(clean); err == nil {
		u := ip.Unmap()
		if err := p.CheckIP(u); err != nil {
			return nil, err
		}
		return []netip.Addr{u}, nil
	}

	ascii, err := d.canonicalizeHost(host)
	if err != nil {
		return nil, err
	}

	lookupNet := "ip"
	switch network {
	case "tcp4", "udp4":
		lookupNet = "ip4"
	case "tcp6", "udp6":
		lookupNet = "ip6"
	}

	lookupCtx, cancel := context.WithTimeout(ctx, d.timeout)
	defer cancel()
	addrs, err := d.lookup(lookupCtx, lookupNet, ascii)
	if err != nil {
		return nil, fmt.Errorf("resolve %q: %w", ascii, err)
	}
	if len(addrs) == 0 {
		return nil, fmt.Errorf("resolve %q: no addresses returned", ascii)
	}

	validated := make([]netip.Addr, 0, len(addrs))
	for _, a := range addrs {
		u := a.Unmap()
		if err := p.CheckIP(u); err != nil {
			return nil, err
		}
		validated = append(validated, u)
	}
	return validated, nil
}

// DialValidatedAddrs attempts to dial each previously validated address with
// port on network using the dialer's DialFunc and returns the first successful
// connection.
func (d *PolicyDialer) DialValidatedAddrs(ctx context.Context, network string, addrs []netip.Addr, port int) (net.Conn, error) {
	portStr := strconv.Itoa(port)
	var errs []error
	for _, addr := range addrs {
		target := net.JoinHostPort(addr.String(), portStr)
		dialCtx, cancel := context.WithTimeout(ctx, d.timeout)
		conn, err := d.dial(dialCtx, network, target)
		cancel()
		if err == nil {
			return conn, nil
		}
		errs = append(errs, err)
	}
	return nil, errors.Join(errs...)
}
