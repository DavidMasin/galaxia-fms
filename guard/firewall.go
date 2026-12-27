package guard

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"net/netip"
)

// Firewall is the computer's own firewall.
type Firewall interface {
	// Apply puts a policy on in place of the one before. This computer's addresses are own.
	Apply(ctx context.Context, policy Policy, own []netip.Prefix) error
	// Check says whether a policy is on, whole, and works.
	Check(ctx context.Context, policy Policy, own []netip.Prefix) error
	// Clear takes everything of the guard away.
	Clear(ctx context.Context) error
}

// ErrOff is a firewall that is switched off, which no rule helps against.
var ErrOff = errors.New("Windows' firewall is switched off on this computer, so nobody is kept out: switch it on in " +
	"Windows Security, Firewall")

// tag tells the rules of one policy, on a computer with these addresses, from others.
func tag(policy Policy, own []netip.Prefix) string {
	sum := sha256.Sum256(fmt.Append(nil, policy.Revision(), own))
	return hex.EncodeToString(sum[:4])
}

var errMissing = errors.New("the firewall does not have the rules")

// ownAddresses are this computer's addresses, with their networks and adapters.
func ownAddresses() ([]Address, []netip.Prefix) {
	addresses, prefixes := []Address{}, []netip.Prefix{}
	interfaces, _ := net.Interfaces()
	for _, adapter := range interfaces {
		if adapter.Flags&net.FlagUp == 0 || adapter.Flags&net.FlagLoopback != 0 {
			continue
		}
		list, _ := adapter.Addrs()
		for _, entry := range list {
			prefix, err := netip.ParsePrefix(entry.String())
			if err != nil || !prefix.Addr().Is4() || prefix.Addr().IsLinkLocalUnicast() {
				continue
			}
			addresses = append(addresses, Address{Ip: prefix.Addr().String(), Mac: adapter.HardwareAddr.String()})
			prefixes = append(prefixes, prefix)
		}
	}
	return addresses, prefixes
}

func hosts(prefixes []netip.Prefix) []netip.Addr {
	var list []netip.Addr
	for _, prefix := range prefixes {
		list = append(list, prefix.Addr())
	}
	return list
}
