package linkpreview

import (
	"fmt"
	"net"
	"net/netip"
	"slices"
	"syscall"
)

// global6 are the IPv6 addresses given out to be reached from anywhere; everything else is local, or stands for an IPv4
// address some gateway would reach (NAT64, IPv4-mapped).
var global6 = netip.MustParsePrefix("2000::/3")

// special are the ranges that look public and aren't (IANA's special-purpose registries): shared, for tests and
// documentation, reserved, or standing for another address (6to4, Teredo).
var special = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"),
	netip.MustParsePrefix("100.64.0.0/10"),
	netip.MustParsePrefix("192.0.0.0/24"),
	netip.MustParsePrefix("192.0.2.0/24"),
	netip.MustParsePrefix("192.88.99.0/24"),
	netip.MustParsePrefix("198.18.0.0/15"),
	netip.MustParsePrefix("198.51.100.0/24"),
	netip.MustParsePrefix("203.0.113.0/24"),
	netip.MustParsePrefix("240.0.0.0/4"),
	netip.MustParsePrefix("2001::/23"),
	netip.MustParsePrefix("2001:db8::/32"),
	netip.MustParsePrefix("2002::/16"),
	netip.MustParsePrefix("3fff::/20"),
}

// public says whether a is an address of the internet's, not of a network of someone's.
func public(a netip.Addr) bool {
	return a.IsGlobalUnicast() && !a.IsPrivate() && (a.Is4() || a.Zone() == "" && global6.Contains(a)) &&
		!slices.ContainsFunc(special, func(p netip.Prefix) bool { return p.Contains(a) })
}

// guard is a net.Dialer's Control: it runs on the address a socket is about to connect to, after the name was looked up,
// so no name, redirect nor later answer of a DNS server gets around it.
type guard struct {
	// own are addresses of this server not on its interfaces: a container's host.
	own []netip.Addr
	// test is let through whatever it is, for tests; the zero value is none.
	test netip.AddrPort
}

func (g guard) control(_, address string, _ syscall.RawConn) error {
	ap, err := netip.ParseAddrPort(address)
	if err != nil {
		return err
	}
	a := ap.Addr().Unmap()
	if g.test.IsValid() && a == g.test.Addr() && ap.Port() == g.test.Port() {
		return nil
	}
	if !public(a) || ap.Port() != 80 && ap.Port() != 443 {
		return fmt.Errorf("linkpreview: %s isn't a public web address", ap)
	}
	// This server's own: what listens there may trust it, firewall or not.
	local, err := net.InterfaceAddrs()
	if err != nil {
		return err
	}
	for _, l := range local {
		if p, err := netip.ParsePrefix(l.String()); err == nil && p.Addr().Unmap() == a {
			return fmt.Errorf("linkpreview: %s is this server", a)
		}
	}
	if slices.Contains(g.own, a) {
		return fmt.Errorf("linkpreview: %s is this server", a)
	}
	return nil
}
