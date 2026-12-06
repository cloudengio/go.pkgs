# Package [cloudeng.io/net/netutil](https://pkg.go.dev/cloudeng.io/net/netutil?tab=doc)

```go
import cloudeng.io/net/netutil
```

Package netutil provides utility functions for networking, including parsing
IP addresses and prefixes.

## Variables
### ErrPolicyDenied
```go
ErrPolicyDenied = errors.New("netutil: target denied by policy")

```
ErrPolicyDenied is returned by SSRFPolicy and PolicyDialer when a dialed
network, address, or resolved IP address is denied by policy.



## Functions
### Func EnsureHostPort
```go
func EnsureHostPort(addr, port string) string
```
EnsureHostPort returns addr that is guaranteed to have a port. If addr
already has a port, it is returned unchanged. If addr does not have a port,
the supplied port is appended. If addr is an IPv6 address, it will be
enclosed in brackets if it is not already.

### Func HTTPServerAddr
```go
func HTTPServerAddr(addrPort netip.AddrPort) string
```
HTTPServerAddr returns the address of an HTTP server based on the address
and port of the server in a form to be used with http.Server.Addr.
If the address is unspecified then it will be replaced with an empty string.
If the port is 80 then "http" will be appended to the address, if the port
is 443 then "https" will be appended to the address, otherwise the numeric
port will be used.

### Func IsPublicIP
```go
func IsPublicIP(addr netip.Addr) bool
```
IsPublicIP reports whether addr is a globally routable public IP address.
It returns false for invalid, unspecified, loopback, private (RFC 1918 and
RFC 4193), link-local, multicast and non-global-unicast addresses, and for
the special-purpose ranges in nonPublicPrefixes such as carrier-grade NAT
(100.64.0.0/10), documentation and reserved ranges. IPv4-mapped addresses,
and IPv6 addresses that embed an IPv4 address (NAT64 64:ff9b::/96 and 6to4
2002::/16), are public only if the embedded IPv4 address is.

### Func ParseAddrDefaultPort
```go
func ParseAddrDefaultPort(addr, defaultPort string) (netip.AddrPort, error)
```
ParseAddrDefaultPort parses an IP address string. If the address
string already contains a port, it is parsed and returned. Otherwise,
the supplied default port is used to construct and parse an address with
that port. If the address contains only a port an address of "::" is used.
ParseAddrDefaultPort calls ResolveFirst to resolve the address before
parsing it.

### Func ParseAddrIgnoringPort
```go
func ParseAddrIgnoringPort(addr string) (netip.Addr, error)
```
ParseAddrIgnoringPort parses an IP address string and returns the address.
If the string is an address with a port, it will be parsed as an
address with a port and the address will be returned, ignoring the port.
ParseAddrIgnoringPort calls ResolveFirst to resolve the address before
parsing it.

### Func ParseAddrOrPrefix
```go
func ParseAddrOrPrefix(addr string) (netip.Prefix, error)
```
ParseAddrOrPrefix parses an IP address or prefix string and returns a
netip.Prefix. If the string is an IP address without a prefix, it is treated
as a full-bit prefix (/32 for IPv4, /128 for IPv6). ParseAddrOrPrefix calls
ResolveFirst to resolve the address before parsing it.

### Func Resolve
```go
func Resolve(addr string) string
```
Resolve replaces the host component of addr with the first IP address
resolved for that host. If the host component of addr cannot be resolved,
addr is returned unchanged.

Deprecated: Use ResolveFirst instead, which returns an error if the host
cannot be resolved instead of returning the original address.

### Func ResolveAll
```go
func ResolveAll(addr string) ([]net.IP, error)
```
ResolveAll returns all IP addresses resolved for the host component of addr.

### Func ResolveFirst
```go
func ResolveFirst(addr string) (string, error)
```
ResolveFirst returns addr with the host component replaced by the first IP
address resolved for that host; any port is preserved unchanged. If the host
component is empty (e.g. "" or ":80") addr is returned unchanged since there
is nothing to resolve. If the host cannot be resolved, an error is returned.

### Func SplitHostPort
```go
func SplitHostPort(address string) (host string, port int, err error)
```
SplitHostPort splits address of the form "host:port" using net.SplitHostPort
and validates that port is in the range 1..65535, returning host without
resolving DNS names.

### Func SplitHostPortDefault
```go
func SplitHostPortDefault(hostport, defaultPort string) (host string, port int, err error)
```
SplitHostPortDefault splits hostport using net.SplitHostPort when an
explicit port is present, or uses defaultPort (supporting "http" and "https"
as well as numeric ports) when no port is given. Bracketed and bare IPv6
addresses without a port have brackets stripped via TrimIPv6; hostnames
are not resolved. An explicit but invalid port returns an error rather than
falling back to defaultPort.

### Func TrimIPv6
```go
func TrimIPv6(addr string) string
```
TrimIPv6 removes brackets from an IPv6 address if they are present.



## Types
### Type DialFunc
```go
type DialFunc func(ctx context.Context, network, addr string) (net.Conn, error)
```
DialFunc dials a concrete network address (already validated by
PolicyDialer).


### Type DialPolicy
```go
type DialPolicy interface {
	CheckTarget(network, host string, port int) error
	CheckIP(ip netip.Addr) error
}
```
DialPolicy authorizes a target before DNS resolution and validates every
resolved IP address prior to dialing. Returning a non-nil error aborts
resolution or dialing.


### Type Dialer
```go
type Dialer struct {
	net.Dialer

	// RecoverNoRouteToHost enables retrying a connection that failed with
	// EHOSTUNREACH by way of each local interface in turn, as described
	// above. It is off by default.
	RecoverNoRouteToHost bool
}
```
Dialer is a net.Dialer that recovers from a host which is unreachable over
the route the system chooses for it, but reachable over another, by retrying
the connection from each local interface in turn.

It exists for a host on a subnet that the system is attached to more than
once, such as a machine on the same LAN over both wired ethernet and wi-fi.
Each attachment contributes its own route to that subnet and a connection
goes out of whichever of them the kernel selects. When it selects one
whose neighbour discovery for the target has not succeeded, the connection
fails at once with EHOSTUNREACH, "no route to host", even though the
host is reachable over the other. Which route is selected is not stable,
so the same address can be reachable from one process, or at one moment,
and not from the next.

Dial and DialContext first dial exactly as the embedded net.Dialer does.
Only if that fails with EHOSTUNREACH do they try again, binding each attempt
to a different local address, which selects the route by source address. The
first connection to succeed is returned. If none does, the error from the
original attempt is returned rather than the last one, since it describes
the path the system was configured to use.

The recovery is opt-in: RecoverNoRouteToHost must be set for any of it to
happen. A host that cannot be reached is usually simply not reachable,
and trying every interface then only delays the error and obscures it;
the recovery is for a system attached to one subnet more than once,
which the caller knows about and this type cannot detect. The zero value is
a usable Dialer that dials exactly as its embedded net.Dialer does.

A Dialer with its LocalAddr set is left alone even when the recovery is
enabled: a caller that has chosen a source address has already said which
path to use, so there is nothing to recover from.

Timeout bounds the original attempt and then, separately, all of the retries
together, so a dial takes at most about twice it rather than it once per
local address. Deadline, being absolute, bounds everything as it would for
a net.Dialer. Note that a route which cannot reach the host fails at once,
without consuming either, which is why cycling through the interfaces of a
multihomed system is cheap.

Only EHOSTUNREACH is recovered from. It means the route that was used cannot
reach the host, which is what another route may fix. A refused connection or
a timeout says the route reached something, and trying from elsewhere would
only obscure that.

### Methods

```go
func (d *Dialer) Dial(network, address string) (net.Conn, error)
```
Dial connects to the address on the named network, as per net.Dialer.Dial,
recovering from EHOSTUNREACH as described for Dialer when
RecoverNoRouteToHost is set.


```go
func (d *Dialer) DialContext(ctx context.Context, network, address string) (net.Conn, error)
```
DialContext connects to the address on the named network, as per
net.Dialer.DialContext, recovering from EHOSTUNREACH as described for Dialer
when RecoverNoRouteToHost is set.




### Type DomainPolicy
```go
type DomainPolicy interface {
	CheckDomain(host string) error
}
```
DomainPolicy is an optional interface that a DialPolicy may implement to
also validate hostnames in ResolveAndCheck when no destination port is known
yet.


### Type LookupFunc
```go
type LookupFunc func(ctx context.Context, network, host string) ([]netip.Addr, error)
```
LookupFunc resolves host into IP addresses (defaults to
net.Resolver.LookupNetIP).


### Type PolicyDialer
```go
type PolicyDialer struct {
	// contains filtered or unexported fields
}
```
PolicyDialer resolves hostnames once, validates the target and every
resolved IP against a DialPolicy, and dials the validated IP addresses
directly to prevent DNS rebinding and SSRF.

### Functions

```go
func NewPolicyDialer(opts ...PolicyDialerOption) *PolicyDialer
```
NewPolicyDialer constructs a PolicyDialer configured with opts. If neither a
policy nor a policy function is supplied, it defaults to &SSRFPolicy{}.


```go
func NewSSRFDialer(opts ...PolicyDialerOption) *PolicyDialer
```
NewSSRFDialer returns a PolicyDialer using SSRFPolicy by default along
with any additional PolicyDialerOptions (such as WithPolicyDialer or
WithDialTimeout). A policy option in opts replaces the default.



### Methods

```go
func (d *PolicyDialer) DialContext(ctx context.Context, network, address string) (net.Conn, error)
```
DialContext validates network and address against the dialer's active policy
and dials a validated IP address directly.


```go
func (d *PolicyDialer) DialContextWithPolicy(ctx context.Context, p DialPolicy, network, address string) (net.Conn, error)
```
DialContextWithPolicy validates network and address against p and dials a
validated IP address directly.


```go
func (d *PolicyDialer) DialValidatedAddrs(ctx context.Context, network string, addrs []netip.Addr, port int) (net.Conn, error)
```
DialValidatedAddrs attempts to dial each previously validated address with
port on network using the dialer's DialFunc and returns the first successful
connection. The dial timeout bounds the whole sequence of attempts.


```go
func (d *PolicyDialer) ResolveAndCheck(ctx context.Context, p DialPolicy, network, host string) ([]netip.Addr, error)
```
ResolveAndCheck validates host against p (invoking p.CheckDomain when
p implements DomainPolicy) and returns all resolved IP addresses after
confirming every one passes p.CheckIP.


```go
func (d *PolicyDialer) ResolveCheckedIPs(ctx context.Context, p DialPolicy, network, host string) ([]netip.Addr, error)
```
ResolveCheckedIPs resolves host (or parses it directly if an IP literal) and
validates every resulting IP address against p.CheckIP. Callers are expected
to have checked target/domain rules first when appropriate.




### Type PolicyDialerOption
```go
type PolicyDialerOption func(*policyDialerOptions)
```
PolicyDialerOption configures a PolicyDialer.

### Functions

```go
func WithAllowedNetworks(networks ...string) PolicyDialerOption
```
WithAllowedNetworks restricts which network names DialContext accepts
(defaults to "tcp", "tcp4", "tcp6").


```go
func WithCanonicalizeHost(fn func(string) (string, error)) PolicyDialerOption
```
WithCanonicalizeHost overrides host normalization prior to DNS lookup.
By default hosts have brackets trimmed, are lowercased, and any trailing
dot is removed; no IDNA conversion is performed. The result is passed to
the DialPolicy and the resolver, and fn may be called more than once for the
same host so should be idempotent.


```go
func WithDialFunc(fn DialFunc) PolicyDialerOption
```
WithDialFunc overrides the concrete dial function invoked on validated IP
addresses. The last of WithDialFunc and WithPolicyDialer wins.


```go
func WithDialPolicy(p DialPolicy) PolicyDialerOption
```
WithDialPolicy sets a static DialPolicy on PolicyDialer, replacing any
earlier WithDialPolicy or WithDialPolicyFunc.


```go
func WithDialPolicyFunc(fn func() DialPolicy) PolicyDialerOption
```
WithDialPolicyFunc supplies a function invoked on each DialContext call to
fetch the active DialPolicy snapshot (e.g. an atomic.Pointer-backed store),
replacing any earlier WithDialPolicy or WithDialPolicyFunc. A nil result,
or a nil *SSRFPolicy, denies the dial.


```go
func WithDialTimeout(d time.Duration) PolicyDialerOption
```
WithDialTimeout sets the timeout applied to the DNS lookup, and separately
to the whole sequence of connection attempts to the resolved addresses.
Defaults to 10s when <= 0.


```go
func WithLookupFunc(fn LookupFunc) PolicyDialerOption
```
WithLookupFunc overrides the DNS lookup function used by PolicyDialer.


```go
func WithPolicyDialer(d *Dialer) PolicyDialerOption
```
WithPolicyDialer configures PolicyDialer to use d (including any custom
net.Dialer settings or RecoverNoRouteToHost behavior) when dialing validated
IPs.


```go
func WithPolicyResolver(r *net.Resolver) PolicyDialerOption
```
WithPolicyResolver sets the *net.Resolver used for DNS lookups.




### Type SSRFPolicy
```go
type SSRFPolicy struct {
	// AllowPrivateIPs disables blocking of non-public IP addresses.
	AllowPrivateIPs bool
	// AllowPorts, if non-empty, permits only the listed destination ports.
	AllowPorts []int
	// DenyPorts rejects any listed destination port.
	DenyPorts []int
	// CheckHost, if set, is invoked for target validation before DNS lookup.
	CheckHost func(network, host string, port int) error
	// ErrDenied, if non-nil, is wrapped when returning this policy's denial
	// errors instead of ErrPolicyDenied. Denials made by PolicyDialer itself
	// (unsupported network, malformed address, invalid host, nil policy) always
	// wrap ErrPolicyDenied.
	ErrDenied error
}
```
SSRFPolicy is a zero-dependency DialPolicy that blocks non-public IP
addresses and optionally restricts destination ports and hostnames.

### Methods

```go
func (p *SSRFPolicy) CheckIP(ip netip.Addr) error
```
CheckIP verifies that ip is public unless AllowPrivateIPs is true. A nil
policy denies everything.


```go
func (p *SSRFPolicy) CheckTarget(network, host string, port int) error
```
CheckTarget verifies port bounds, port allow/deny lists, and any CheckHost
hook before DNS resolution occurs. A nil policy denies everything.







