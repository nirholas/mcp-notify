// Package netguard keeps outbound notification traffic away from the server's
// own network.
//
// Several features make the daemon send an HTTP request to an address a
// subscriber chose: webhook, Slack, Discord and Teams channels, and the
// webhook test endpoint. Without a guard any subscriber could aim those at
// loopback services, private ranges or a cloud metadata endpoint. The guard
// has two layers. ValidateURL rejects obviously unsafe URLs early so the caller
// gets a clear message. The HTTP client built by New is the layer that cannot
// be bypassed: it checks the IP address it is actually about to connect to,
// after DNS resolution, so a hostname that resolves to a private address (or
// changes its answer between a check and the dial) is refused, and it checks
// every redirect hop.
package netguard

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"syscall"
	"time"
)

// ErrBlockedTarget is wrapped by every error this package returns for a
// destination that is not allowed.
var ErrBlockedTarget = errors.New("target address is not allowed")

// maxRedirects is the number of redirects a guarded client follows.
const maxRedirects = 3

var blockedPrefixes = mustPrefixes(
	"0.0.0.0/8",       // "this" network
	"100.64.0.0/10",   // carrier-grade NAT
	"192.0.0.0/24",    // IETF protocol assignments
	"192.0.2.0/24",    // documentation
	"198.18.0.0/15",   // benchmarking
	"198.51.100.0/24", // documentation
	"203.0.113.0/24",  // documentation
	"240.0.0.0/4",     // reserved, includes the broadcast address
	"2001::/32",       // Teredo tunnelling
	"2001:db8::/32",   // documentation
)

func mustPrefixes(cidrs ...string) []netip.Prefix {
	out := make([]netip.Prefix, len(cidrs))
	for i, c := range cidrs {
		out[i] = netip.MustParsePrefix(c)
	}
	return out
}

// BlockedIP reports whether an address is one the daemon must never connect
// to: loopback, private, link-local (which includes the 169.254.169.254 cloud
// metadata address), unspecified, multicast, carrier-grade NAT and other
// reserved ranges. IPv4-mapped, NAT64 and 6to4 addresses are judged by the
// IPv4 address they carry.
func BlockedIP(ip net.IP) bool {
	addr, ok := netip.AddrFromSlice(ip)
	if !ok {
		return true
	}
	return blockedAddr(addr)
}

func blockedAddr(addr netip.Addr) bool {
	addr = addr.Unmap()
	if embedded, ok := embeddedIPv4(addr); ok {
		return blockedAddr(embedded)
	}
	if addr.IsLoopback() || addr.IsPrivate() || addr.IsLinkLocalUnicast() ||
		addr.IsLinkLocalMulticast() || addr.IsInterfaceLocalMulticast() ||
		addr.IsMulticast() || addr.IsUnspecified() {
		return true
	}
	for _, p := range blockedPrefixes {
		if p.Contains(addr) {
			return true
		}
	}
	return false
}

// embeddedIPv4 extracts the IPv4 address carried by a NAT64 (64:ff9b::/96) or
// 6to4 (2002::/16) address.
func embeddedIPv4(addr netip.Addr) (netip.Addr, bool) {
	if !addr.Is6() {
		return netip.Addr{}, false
	}
	b := addr.As16()
	if netip.MustParsePrefix("64:ff9b::/96").Contains(addr) {
		return netip.AddrFrom4([4]byte{b[12], b[13], b[14], b[15]}), true
	}
	if b[0] == 0x20 && b[1] == 0x02 {
		return netip.AddrFrom4([4]byte{b[2], b[3], b[4], b[5]}), true
	}
	return netip.Addr{}, false
}

// ValidateURL checks a user-supplied URL without touching the network. It
// requires http or https and a host that is not an internal name or a blocked
// IP literal. It is a convenience for early, readable errors; the client from
// New is what enforces the policy at connect time.
func ValidateURL(raw string) error {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return fmt.Errorf("%w: invalid URL", ErrBlockedTarget)
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return fmt.Errorf("%w: only http and https URLs can be used", ErrBlockedTarget)
	}
	host := strings.ToLower(strings.TrimSuffix(u.Hostname(), "."))
	if host == "" {
		return fmt.Errorf("%w: the URL has no host", ErrBlockedTarget)
	}
	if addr, err := netip.ParseAddr(host); err == nil {
		if blockedAddr(addr) {
			return fmt.Errorf("%w: %s is a private, loopback or link-local address", ErrBlockedTarget, host)
		}
		return nil
	}
	if internalName(host) {
		return fmt.Errorf("%w: %s is an internal host name", ErrBlockedTarget, host)
	}
	return nil
}

// internalName reports host names that only make sense inside a network, and
// numeric forms of IPv4 addresses (2130706433, 0x7f000001) that URL parsers
// and resolvers accept but net/netip does not.
func internalName(host string) bool {
	if !strings.Contains(host, ".") {
		return true
	}
	for _, suffix := range []string{".localhost", ".local", ".internal", ".localdomain", ".home.arpa"} {
		if strings.HasSuffix(host, suffix) {
			return true
		}
	}
	last := host[strings.LastIndex(host, ".")+1:]
	if strings.HasPrefix(last, "0x") {
		return true
	}
	allDigits := last != ""
	for _, r := range last {
		if r < '0' || r > '9' {
			allDigits = false
			break
		}
	}
	return allDigits
}

// control runs after DNS resolution, for each address the dialer is about to
// connect to, and refuses the ones BlockedIP rejects.
func control(network, address string, _ syscall.RawConn) error {
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		return fmt.Errorf("%w: cannot parse dial address %q", ErrBlockedTarget, address)
	}
	ip := net.ParseIP(host)
	if ip == nil || BlockedIP(ip) {
		return fmt.Errorf("%w: %s resolves to a private, loopback or link-local address", ErrBlockedTarget, host)
	}
	return nil
}

// New returns an HTTP client for sending to user-supplied URLs. Unless
// allowPrivate is set it refuses to connect to blocked addresses, follows at
// most three redirects and re-validates each hop. It never uses an environment
// proxy, because dialling a proxy would hide the real target from the check.
//
// allowPrivate exists for deployments that deliberately notify services on
// their own network (an internal chat server, for example). It is off by
// default.
func New(timeout time.Duration, allowPrivate bool) *http.Client {
	dialer := &net.Dialer{Timeout: 10 * time.Second, KeepAlive: 30 * time.Second}
	if !allowPrivate {
		dialer.Control = control
	}
	transport := &http.Transport{
		Proxy:                 nil,
		DialContext:           func(ctx context.Context, network, addr string) (net.Conn, error) { return dialer.DialContext(ctx, network, addr) },
		TLSHandshakeTimeout:   10 * time.Second,
		ResponseHeaderTimeout: timeout,
		MaxIdleConns:          10,
		IdleConnTimeout:       30 * time.Second,
	}
	return &http.Client{
		Timeout:   timeout,
		Transport: transport,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= maxRedirects {
				return fmt.Errorf("stopped after %d redirects", maxRedirects)
			}
			if req.URL.Scheme != "http" && req.URL.Scheme != "https" {
				return fmt.Errorf("%w: redirect to a %q URL", ErrBlockedTarget, req.URL.Scheme)
			}
			if !allowPrivate {
				return ValidateURL(req.URL.String())
			}
			return nil
		},
	}
}
