package guard

import (
	"net/netip"
	"slices"
	"strconv"
	"strings"
)

// Range is a run of addresses.
type Range struct{ From, To netip.Addr }

func (r Range) String() string {
	if r.From == r.To {
		return r.From.String()
	}
	return r.From.String() + "-" + r.To.String()
}

func rangeOf(prefix netip.Prefix) Range {
	prefix = prefix.Masked()
	last := prefix.Addr().AsSlice()
	for bit := prefix.Bits(); bit < len(last)*8; bit++ {
		last[bit/8] |= 1 << (7 - bit%8)
	}
	to, _ := netip.AddrFromSlice(last)
	return Range{prefix.Addr(), to}
}

// without takes addresses out of ranges.
func without(ranges []Range, taken []Range) []Range {
	for _, hole := range taken {
		var left []Range
		for _, r := range ranges {
			if r.From.Is4() != hole.From.Is4() || hole.To.Less(r.From) || r.To.Less(hole.From) {
				left = append(left, r)
				continue
			}
			if r.From.Less(hole.From) {
				left = append(left, Range{r.From, hole.From.Prev()})
			}
			if hole.To.Less(r.To) {
				left = append(left, Range{hole.To.Next(), r.To})
			}
		}
		ranges = left
	}
	return ranges
}

// blocked6 is what a neighbour can come from over IPv6, which computers on one network speak without being set up for
// it: a rule about IPv4 alone would leave that door open. Tailscale's own addresses are not a neighbour's.
func blocked6() []Range {
	return without([]Range{rangeOf(netip.MustParsePrefix("2000::/3")), rangeOf(netip.MustParsePrefix("fc00::/7")),
		rangeOf(netip.MustParsePrefix("fe80::/10"))}, []Range{rangeOf(netip.MustParsePrefix("fd7a:115c:a1e0::/48"))})
}

// open are the ports that stay open to everybody, because what listens there asks for a key of its own (the field
// cameras' collector and its page for phones), or because an address would be lost without them (DHCP).
var openTcp, openUdp = []int{8791, 8796}, []int{68, 546, 8791}

// otherPorts is every port but some, as "0-67,69-65535".
func otherPorts(open []int) string {
	var parts []string
	next := 0
	for _, port := range append(slices.Sorted(slices.Values(open)), 65536) {
		if port > next {
			part := strconv.Itoa(next)
			if port-1 > next {
				part += "-" + strconv.Itoa(port-1)
			}
			parts = append(parts, part)
		}
		next = port + 1
	}
	return strings.Join(parts, ",")
}

// blocked4 is every address of the policy's networks that may not open this computer.
func (policy Policy) blocked4(own []netip.Prefix) []Range {
	var ranges, allowed []Range
	for _, network := range policy.Networks {
		if prefix, err := netip.ParsePrefix(network); err == nil && mayBlock(prefix, own) {
			// Networks that overlap would give the same addresses twice.
			ranges = append(without(ranges, []Range{rangeOf(prefix)}), rangeOf(prefix))
		}
	}
	for _, peer := range policy.Allow {
		if address, err := netip.ParseAddr(peer.Ip); err == nil && address.Is4() {
			allowed = append(allowed, Range{address, address})
		}
	}
	for _, address := range own {
		allowed = append(allowed, Range{address.Addr(), address.Addr()})
	}
	return without(ranges, allowed)
}

// mayBlock keeps a list to what a field's network is: private, and no wider than usual or than this computer's own.
func mayBlock(network netip.Prefix, own []netip.Prefix) bool {
	return network.Addr().Is4() && network.Addr().IsPrivate() && (network.Bits() >= 24 ||
		slices.ContainsFunc(own, func(mine netip.Prefix) bool {
			return mine.Masked().Contains(network.Addr()) && mine.Bits() <= network.Bits()
		}))
}

// blockedRanges6 is blocked6 while this computer is on one of the policy's networks. Elsewhere, such as at home, IPv6
// is as the computer has it.
func (policy Policy) blockedRanges6(own []netip.Prefix) []Range {
	for _, network := range policy.Networks {
		prefix, err := netip.ParsePrefix(network)
		if err == nil && slices.ContainsFunc(own, func(mine netip.Prefix) bool { return prefix.Contains(mine.Addr()) }) {
			return blocked6()
		}
	}
	return nil
}

// withFloor adds who no list can keep out, whatever the field sent: the field computer, the field radio, and on the
// robot's network its radio, the robot and the gateway. Without them a computer could lose its robot or the FMS.
func (policy Policy) withFloor(field string) Policy {
	usual, _ := netip.ParseAddrPort(DefaultField)
	always := []netip.Addr{usual.Addr()}
	if now, err := netip.ParseAddrPort(field); err == nil {
		always = append(always, now.Addr())
	}
	for _, network := range policy.Networks {
		prefix, err := netip.ParsePrefix(network)
		if err != nil || !prefix.Addr().Is4() {
			continue
		}
		hosts := []byte{1, 2, 4}
		if slices.ContainsFunc(always, prefix.Contains) {
			hosts = []byte{2}
		}
		address := prefix.Masked().Addr().As4()
		for _, host := range hosts {
			address[3] = host
			always = append(always, netip.AddrFrom4(address))
		}
	}
	policy.Allow = slices.Clone(policy.Allow)
	for _, address := range always {
		// Without an adapter, so that one the field named wrongly does not count against it either.
		policy.Allow = slices.DeleteFunc(policy.Allow, func(peer Address) bool { return peer.Ip == address.String() })
		policy.Allow = append(policy.Allow, Address{Ip: address.String()})
	}
	return policy
}
