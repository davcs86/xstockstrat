package outbound

import (
	"errors"
	"net/netip"
	"slices"
	"syscall"
)

var errNotPublic = errors.New("address not allowed")

// The IANA special-purpose ranges, multicast included, and the tunnels that carry an IPv4 address in an
// IPv6 one: netip's IsPrivate and IsGlobalUnicast let several of these through.
var notPublic = prefixes(
	"0.0.0.0/8", "10.0.0.0/8", "100.64.0.0/10", "127.0.0.0/8", "169.254.0.0/16", "172.16.0.0/12", "192.0.0.0/24",
	"192.0.2.0/24", "192.88.99.0/24", "192.168.0.0/16", "198.18.0.0/15", "198.51.100.0/24", "203.0.113.0/24", "224.0.0.0/3",
	"2001::/23", "2001:db8::/32", "2002::/16", "3fff::/20",
)

// The only IPv6 space allocated for global unicast.
var globalIPv6 = netip.MustParsePrefix("2000::/3")

func prefixes(cidrs ...string) (out []netip.Prefix) {
	for _, cidr := range cidrs {
		out = append(out, netip.MustParsePrefix(cidr))
	}
	return out
}

func isPublic(addr netip.Addr) bool {
	addr = addr.Unmap().WithZone("")
	if !addr.Is4() && !globalIPv6.Contains(addr) {
		return false
	}
	return !slices.ContainsFunc(notPublic, func(p netip.Prefix) bool { return p.Contains(addr) })
}

// refuseNonPublic is a net.Dialer.Control hook: it sees the resolved address right before the connect,
// so a name cannot resolve to one address for a check and to another for the connection.
func refuseNonPublic(_, address string, _ syscall.RawConn) error {
	addr, err := netip.ParseAddrPort(address)
	if err != nil || !isPublic(addr.Addr()) {
		return errNotPublic
	}
	return nil
}
