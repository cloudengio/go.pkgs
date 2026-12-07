// Copyright 2026 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

package permissions

import (
	"fmt"
	"net/netip"
	"regexp"
	"slices"
	"strings"
)

// FuncNetACL is the built-in reserved function that attaches named network
// ACLs from Config.Network to a permission set or action.
const FuncNetACL = "netacl"

// IPACLConfig defines allow and deny lists of IP addresses or CIDR prefixes,
// together with policy flags for private/loopback, literal IP, and default
// allow behavior.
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
	// AllowAll permits connections when Allow is empty (subject to Deny and
	// AllowPrivate).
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
	for _, entry := range c.Allow {
		if err := validateIPOrPrefix("allow", entry); err != nil {
			return err
		}
	}
	for _, entry := range c.Deny {
		if err := validateIPOrPrefix("deny", entry); err != nil {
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
	// AllowAll permits connections when Allow is empty (subject to Deny).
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
	for _, entry := range c.Allow {
		if err := validateDomainRule("allow", entry); err != nil {
			return err
		}
	}
	for _, entry := range c.Deny {
		if err := validateDomainRule("deny", entry); err != nil {
			return err
		}
	}
	return nil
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
// expressions.
type URLACLConfig struct {
	AllowPrefixes []string `yaml:"allow_prefixes,omitempty" json:"allow_prefixes,omitempty"`
	DenyPrefixes  []string `yaml:"deny_prefixes,omitempty" json:"deny_prefixes,omitempty"`
	AllowRegexps  []string `yaml:"allow_regexps,omitempty" json:"allow_regexps,omitempty"`
	DenyRegexps   []string `yaml:"deny_regexps,omitempty" json:"deny_regexps,omitempty"`
}

// Clone returns a deep copy of c.
func (c URLACLConfig) Clone() URLACLConfig {
	c.AllowPrefixes = slices.Clone(c.AllowPrefixes)
	c.DenyPrefixes = slices.Clone(c.DenyPrefixes)
	c.AllowRegexps = slices.Clone(c.AllowRegexps)
	c.DenyRegexps = slices.Clone(c.DenyRegexps)
	return c
}

// Validate checks that every prefix is non-empty and every regexp compiles.
func (c URLACLConfig) Validate() error {
	for _, p := range c.AllowPrefixes {
		if strings.TrimSpace(p) == "" {
			return fmt.Errorf("url acl allow_prefixes: empty prefix")
		}
	}
	for _, p := range c.DenyPrefixes {
		if strings.TrimSpace(p) == "" {
			return fmt.Errorf("url acl deny_prefixes: empty prefix")
		}
	}
	for _, pat := range c.AllowRegexps {
		if err := validateURLRegexp("allow_regexps", pat); err != nil {
			return err
		}
	}
	for _, pat := range c.DenyRegexps {
		if err := validateURLRegexp("deny_regexps", pat); err != nil {
			return err
		}
	}
	return nil
}

func validateURLRegexp(kind, pat string) error {
	if pat == "" {
		return fmt.Errorf("url acl %s: empty regexp", kind)
	}
	if _, err := regexp.Compile(pat); err != nil {
		return fmt.Errorf("url acl %s: invalid regexp %q: %w", kind, pat, err)
	}
	return nil
}

// NetworkACLConfig combines domain, IP, and URL access control list
// configurations.
type NetworkACLConfig struct {
	Domains DomainACLConfig `yaml:"domains,omitempty" json:"domains,omitempty"`
	IPs     IPACLConfig     `yaml:"ips,omitempty" json:"ips,omitempty"`
	URLs    URLACLConfig    `yaml:"urls,omitempty" json:"urls,omitempty"`
}

// Clone returns a deep copy of c.
func (c NetworkACLConfig) Clone() NetworkACLConfig {
	c.Domains = c.Domains.Clone()
	c.IPs = c.IPs.Clone()
	c.URLs = c.URLs.Clone()
	return c
}

// Validate validates Domains, IPs, and URLs.
func (c NetworkACLConfig) Validate() error {
	if err := c.Domains.Validate(); err != nil {
		return err
	}
	if err := c.IPs.Validate(); err != nil {
		return err
	}
	return c.URLs.Validate()
}
