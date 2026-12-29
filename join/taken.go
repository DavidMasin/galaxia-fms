package join

import (
	"errors"
	"net/netip"
	"slices"
	"sync"
)

// ErrTaken says that another computer has an address already.
var ErrTaken = errors.New("another computer has it already")

// An address for examples (RFC 5737), which no computer has.
var nobody = netip.MustParseAddr("192.0.2.1")

// isTaken says whether another computer has an address, from the hardware addresses that answer when ask asks the network
// for one. Some routers answer for every address there is (proxy ARP), which says nothing about this one; everybody is
// true then. Such a router may answer only for the networks it has a way to, so it is told by the others it answers for:
// four other numbers on the robot's network, which no single computer has.
func isTaken(address netip.Addr, ask func(netip.Addr) []string) (taken, everybody bool) {
	owners := ask(address)
	if len(owners) == 0 {
		return false, false
	}
	others := []netip.Addr{nobody}
	numbers := address.As4()
	const count = LastHost - FirstHost + 1
	for i := 1; i <= 4; i++ {
		other := numbers
		// Spread out, so that computers next to each other in the list are not all of them.
		other[3] = byte(FirstHost + (int(numbers[3])+i*7)%count)
		others = append(others, netip.AddrFrom4(other))
	}
	answers := make([][]string, len(others))
	var asked sync.WaitGroup
	for i, other := range others {
		asked.Go(func() { answers[i] = ask(other) })
	}
	asked.Wait()
	for _, owner := range owners {
		times := 0
		for _, macs := range answers[1:] {
			if slices.Contains(macs, owner) {
				times++
			}
		}
		if slices.Contains(answers[0], owner) || times >= 3 {
			everybody = true
		} else {
			taken = true
		}
	}
	return taken, everybody
}
