// Copyright 2026 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

package permissions

import (
	"errors"
	"fmt"
	"net/netip"
	"net/url"
	"regexp"
	"slices"
	"strings"
)

// FuncNetACL is the built-in reserved function that attaches named network
// ACLs from Config.Network to a permission set or action.
const FuncNetACL = "netacl"

// The ACL types below share these semantics: an entry in a Deny list always
// wins; otherwise a target is permitted if it matches an Allow entry or if
// AllowAll is set. With neither, nothing is permitted. AllowAll overrides any
// Allow entries. Several ACLs attached to one action are combined as a union
// by MergeNetworkACLs. Entries are matched after trimming whitespace and,
// for domains, lowercasing and removing a trailing dot; consumers must apply
// the same normalization.

// IPACLConfig defines allow and deny lists of IP addresses or CIDR prefixes,
// together with policy flags for private/loopback and literal IP targets.
type IPACLConfig struct {
	Allow []string `yaml:"allow,omitempty" json:"allow,omitempty"`
	Deny  []string `yaml:"deny,omitempty" json:"deny,omitempty"`
	// AllowPrivate disables default blocking of loopback, private (RFC 1918 /
	// RFC 4193), link-local (including 169.254.0.0/16), multicast, and
	// unspecified IP addresses.
	AllowPrivate bool `yaml:"allow_private,omitempty" json:"allow_private,omitempty"`
	// AllowRaw permits literal IP targets when domain allow rules are also
	// configured and the IP is not explicitly matched by Allow.
	AllowRaw bool `yaml:"allow_raw,omitempty" json:"allow_raw,omitempty"`
	// AllowAll permits any address (subject to Deny and AllowPrivate).
	AllowAll bool `yaml:"allow_all,omitempty" json:"allow_all,omitempty"`
}

// Clone returns a deep copy of c.
func (c IPACLConfig) Clone() IPACLConfig {
	c.Allow = slices.Clone(c.Allow)
	c.Deny = slices.Clone(c.Deny)
	return c
}

// Validate checks that every entry in Allow and Deny is a valid IP address or
// CIDR prefix.
func (c IPACLConfig) Validate() error {
	if err := validateEach("allow", c.Allow, validateIPOrPrefix); err != nil {
		return err
	}
	return validateEach("deny", c.Deny, validateIPOrPrefix)
}

func validateEach[T any](kind string, entries []T, fn func(kind string, entry T) error) error {
	for _, e := range entries {
		if err := fn(kind, e); err != nil {
			return err
		}
	}
	return nil
}

func validateIPOrPrefix(kind, raw string) error {
	s := strings.TrimSpace(raw)
	if s == "" {
		return fmt.Errorf("ip acl %s: empty address or prefix", kind)
	}
	if _, err := netip.ParsePrefix(s); err == nil {
		return nil
	}
	if _, err := netip.ParseAddr(s); err == nil {
		return nil
	}
	return fmt.Errorf("ip acl %s: invalid IP address or CIDR prefix %q", kind, raw)
}

// DomainACLConfig defines allow and deny lists of domain rules. Entries accept
// exact hostnames ("api.example.com"), subdomain wildcards ("*.example.com",
// matching subdomains only), or suffix rules (".example.com", matching both
// apex and subdomains).
type DomainACLConfig struct {
	Allow []string `yaml:"allow,omitempty" json:"allow,omitempty"`
	Deny  []string `yaml:"deny,omitempty" json:"deny,omitempty"`
	// AllowAll permits any domain (subject to Deny).
	AllowAll bool `yaml:"allow_all,omitempty" json:"allow_all,omitempty"`
}

// Clone returns a deep copy of c.
func (c DomainACLConfig) Clone() DomainACLConfig {
	c.Allow = slices.Clone(c.Allow)
	c.Deny = slices.Clone(c.Deny)
	return c
}

// Validate checks that every entry in Allow and Deny is a well-formed domain
// rule.
func (c DomainACLConfig) Validate() error {
	if err := validateEach("allow", c.Allow, validateDomainRule); err != nil {
		return err
	}
	return validateEach("deny", c.Deny, validateDomainRule)
}

func validateDomainRule(kind, raw string) error {
	s := strings.TrimSpace(strings.ToLower(raw))
	s = strings.TrimSuffix(s, ".")
	if s == "" {
		return fmt.Errorf("domain acl %s: empty domain rule", kind)
	}
	base := s
	switch {
	case strings.HasPrefix(s, "*."):
		base = s[2:]
	case strings.HasPrefix(s, "."):
		base = s[1:]
	}
	if base == "" || strings.ContainsAny(base, " \t\r\n/*:") || strings.Contains(base, "..") {
		return fmt.Errorf("domain acl %s: invalid domain rule %q", kind, raw)
	}
	if _, err := netip.ParseAddr(base); err == nil {
		return fmt.Errorf("domain acl %s: IP literal %q is not a domain rule", kind, raw)
	}
	return nil
}

// URLACLConfig defines allow and deny lists of URL prefixes and regular
// expressions. A URL is allowed if it matches any allow prefix or regexp.
// Prefixes must be absolute URLs with a host and either a path or a trailing
// slash, so that "https://example.com/" cannot match "https://example.com.evil.net/".
type URLACLConfig struct {
	AllowPrefixes []string `yaml:"allow_prefixes,omitempty" json:"allow_prefixes,omitempty"`
	DenyPrefixes  []string `yaml:"deny_prefixes,omitempty" json:"deny_prefixes,omitempty"`
	AllowRegexps  []string `yaml:"allow_regexps,omitempty" json:"allow_regexps,omitempty"`
	DenyRegexps   []string `yaml:"deny_regexps,omitempty" json:"deny_regexps,omitempty"`
	// AllowAll permits any URL (subject to the deny rules).
	AllowAll bool `yaml:"allow_all,omitempty" json:"allow_all,omitempty"`
}

// Clone returns a deep copy of c.
func (c URLACLConfig) Clone() URLACLConfig {
	c.AllowPrefixes = slices.Clone(c.AllowPrefixes)
	c.DenyPrefixes = slices.Clone(c.DenyPrefixes)
	c.AllowRegexps = slices.Clone(c.AllowRegexps)
	c.DenyRegexps = slices.Clone(c.DenyRegexps)
	return c
}

// Validate checks that every prefix is a well-formed absolute URL prefix and
// every regexp compiles.
func (c URLACLConfig) Validate() error {
	if err := validateEach("allow_prefixes", c.AllowPrefixes, validateURLPrefix); err != nil {
		return err
	}
	if err := validateEach("deny_prefixes", c.DenyPrefixes, validateURLPrefix); err != nil {
		return err
	}
	if err := validateEach("allow_regexps", c.AllowRegexps, validateURLRegexp); err != nil {
		return err
	}
	return validateEach("deny_regexps", c.DenyRegexps, validateURLRegexp)
}

func validateURLPrefix(kind, raw string) error {
	p := strings.TrimSpace(raw)
	if p == "" {
		return fmt.Errorf("url acl %s: empty prefix", kind)
	}
	u, err := url.Parse(p)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil ||
		(u.Path == "" && !strings.HasSuffix(p, "/")) {
		return fmt.Errorf("url acl %s: prefix %q must be an absolute http(s) URL with a host and a path or trailing slash", kind, raw)
	}
	return nil
}

func validateURLRegexp(kind, pat string) error {
	if pat == "" {
		return errors.New("url acl " + kind + ": empty regexp")
	}
	if _, err := regexp.Compile(pat); err != nil {
		return fmt.Errorf("url acl %s: invalid regexp %q: %w", kind, pat, err)
	}
	return nil
}

// PortACLConfig defines allow and deny lists of TCP/UDP destination ports.
type PortACLConfig struct {
	Allow []int `yaml:"allow,omitempty" json:"allow,omitempty"`
	Deny  []int `yaml:"deny,omitempty" json:"deny,omitempty"`
	// AllowAll permits any port (subject to Deny).
	AllowAll bool `yaml:"allow_all,omitempty" json:"allow_all,omitempty"`
}

// Clone returns a deep copy of c.
func (c PortACLConfig) Clone() PortACLConfig {
	c.Allow = slices.Clone(c.Allow)
	c.Deny = slices.Clone(c.Deny)
	return c
}

// Validate checks that every entry in Allow and Deny is a valid port number
// in 1..65535.
func (c PortACLConfig) Validate() error {
	if err := validateEach("allow", c.Allow, validatePort); err != nil {
		return err
	}
	return validateEach("deny", c.Deny, validatePort)
}

func validatePort(kind string, port int) error {
	if port <= 0 || port > 65535 {
		return fmt.Errorf("port acl %s: invalid port %d", kind, port)
	}
	return nil
}

// NetworkACLConfig combines domain, IP, port, and URL access control list
// configurations.
type NetworkACLConfig struct {
	Domains DomainACLConfig `yaml:"domains,omitempty" json:"domains,omitempty"`
	IPs     IPACLConfig     `yaml:"ips,omitempty" json:"ips,omitempty"`
	Ports   PortACLConfig   `yaml:"ports,omitempty" json:"ports,omitempty"`
	URLs    URLACLConfig    `yaml:"urls,omitempty" json:"urls,omitempty"`
}

// Clone returns a deep copy of c.
func (c NetworkACLConfig) Clone() NetworkACLConfig {
	c.Domains = c.Domains.Clone()
	c.IPs = c.IPs.Clone()
	c.Ports = c.Ports.Clone()
	c.URLs = c.URLs.Clone()
	return c
}

// Validate validates Domains, IPs, Ports, and URLs.
func (c NetworkACLConfig) Validate() error {
	if err := c.Domains.Validate(); err != nil {
		return err
	}
	if err := c.IPs.Validate(); err != nil {
		return err
	}
	if err := c.Ports.Validate(); err != nil {
		return err
	}
	return c.URLs.Validate()
}

// MergeNetworkACLs combines multiple NetworkACLConfigs (for example, those
// returned by Config.NetworkACLs or Decision.NetACLs) into a single
// NetworkACLConfig that permits the union of what the inputs allow, and denies
// the union of what they deny. Slices are combined preserving first-seen order
// without duplicates, and boolean flags are ORed. Because AllowAll overrides
// Allow entries, the merged allow lists of Domains, IPs, Ports and URLs are
// cleared whenever any input sets the corresponding AllowAll. This also applies
// to a single input, so MergeNetworkACLs(x) is x with those lists normalized.
func MergeNetworkACLs(acls ...NetworkACLConfig) NetworkACLConfig {
	var out NetworkACLConfig
	for _, acl := range acls {
		out.Domains.Allow = appendUnique(out.Domains.Allow, acl.Domains.Allow)
		out.Domains.Deny = appendUnique(out.Domains.Deny, acl.Domains.Deny)
		out.Domains.AllowAll = out.Domains.AllowAll || acl.Domains.AllowAll

		out.IPs.Allow = appendUnique(out.IPs.Allow, acl.IPs.Allow)
		out.IPs.Deny = appendUnique(out.IPs.Deny, acl.IPs.Deny)
		out.IPs.AllowPrivate = out.IPs.AllowPrivate || acl.IPs.AllowPrivate
		out.IPs.AllowRaw = out.IPs.AllowRaw || acl.IPs.AllowRaw
		out.IPs.AllowAll = out.IPs.AllowAll || acl.IPs.AllowAll

		out.Ports.Allow = appendUnique(out.Ports.Allow, acl.Ports.Allow)
		out.Ports.Deny = appendUnique(out.Ports.Deny, acl.Ports.Deny)
		out.Ports.AllowAll = out.Ports.AllowAll || acl.Ports.AllowAll

		out.URLs.AllowPrefixes = appendUnique(out.URLs.AllowPrefixes, acl.URLs.AllowPrefixes)
		out.URLs.DenyPrefixes = appendUnique(out.URLs.DenyPrefixes, acl.URLs.DenyPrefixes)
		out.URLs.AllowRegexps = appendUnique(out.URLs.AllowRegexps, acl.URLs.AllowRegexps)
		out.URLs.DenyRegexps = appendUnique(out.URLs.DenyRegexps, acl.URLs.DenyRegexps)
		out.URLs.AllowAll = out.URLs.AllowAll || acl.URLs.AllowAll
	}
	if out.Domains.AllowAll {
		out.Domains.Allow = nil
	}
	if out.IPs.AllowAll {
		out.IPs.Allow = nil
	}
	if out.Ports.AllowAll {
		out.Ports.Allow = nil
	}
	if out.URLs.AllowAll {
		out.URLs.AllowPrefixes, out.URLs.AllowRegexps = nil, nil
	}
	return out
}

func appendUnique[T comparable](dst, src []T) []T {
	for _, v := range src {
		if !slices.Contains(dst, v) {
			dst = append(dst, v)
		}
	}
	return dst
}
