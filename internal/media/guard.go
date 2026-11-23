package media

import (
	"errors"
	"fmt"
	"net/netip"
	"syscall"
)

// ErrForbiddenAddress is returned when an image URL leads to an address
// heraut must not contact (loopback, private network, cloud metadata...).
var ErrForbiddenAddress = errors.New("forbidden address")

// Ranges that are not on the public Internet, beyond what netip's Is*
// methods cover. Addresses that embed an IPv4 one (NAT64, 6to4, Teredo)
// are refused too: they could lead to a private IPv4 host.
var blocked = mustPrefixes(
	"0.0.0.0/8",       // "this network"
	"100.64.0.0/10",   // carrier-grade NAT (also Tailscale)
	"192.0.0.0/24",    // IETF protocol assignments
	"192.0.2.0/24",    // documentation
	"198.18.0.0/15",   // benchmarks
	"198.51.100.0/24", // documentation
	"203.0.113.0/24",  // documentation
	"240.0.0.0/4",     // reserved, and broadcast
	"64:ff9b::/96",    // NAT64
	"64:ff9b:1::/48",  // local NAT64
	"2001::/32",       // Teredo
	"2001:db8::/32",   // documentation
	"2002::/16",       // 6to4
)

func mustPrefixes(ss ...string) []netip.Prefix {
	out := make([]netip.Prefix, len(ss))
	for i, s := range ss {
		out[i] = netip.MustParsePrefix(s)
	}
	return out
}

// Guard decides which addresses may be contacted. Allowed networks (from
// HERAUT_IMAGE_ALLOWED_NETS, e.g. a LAN with internal services) bypass the
// checks.
type Guard struct {
	Allowed []netip.Prefix
}

// Check returns ErrForbiddenAddress for an address that is not public.
func (g Guard) Check(ip netip.Addr) error {
	ip = ip.Unmap() // ::ffff:127.0.0.1 is 127.0.0.1
	for _, p := range g.Allowed {
		if p.Contains(ip) {
			return nil
		}
	}
	if !ip.IsValid() || ip.IsLoopback() || ip.IsPrivate() || ip.IsUnspecified() || ip.IsMulticast() ||
		ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsInterfaceLocalMulticast() || !ip.IsGlobalUnicast() {
		return fmt.Errorf("%w: %s", ErrForbiddenAddress, ip)
	}
	for _, p := range blocked {
		if p.Contains(ip) {
			return fmt.Errorf("%w: %s", ErrForbiddenAddress, ip)
		}
	}
	return nil
}

// Control is a net.Dialer Control function: it runs for every connection,
// after DNS resolution and for each redirect, on the address actually
// dialed. Checking here (and not the URL's host) also defeats DNS
// rebinding.
func (g Guard) Control(_, address string, _ syscall.RawConn) error {
	ap, err := netip.ParseAddrPort(address)
	if err != nil {
		return fmt.Errorf("%w: %q", ErrForbiddenAddress, address)
	}
	return g.Check(ap.Addr())
}
