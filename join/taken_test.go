package join

import (
	"github.com/stretchr/testify/assert"
	"net/netip"
	"testing"
)

func TestWhoHasAnAddress(t *testing.T) {
	const router, computer = "02:00:00:00:00:01", "02:00:00:00:00:02"
	robots := netip.MustParsePrefix("10.59.87.0/24")
	for name, test := range map[string]struct {
		has              map[string]bool // The computer's addresses.
		answersFor       func(netip.Addr) bool
		taken, everybody bool
	}{
		"nobody":                           {},
		"a computer":                       {has: map[string]bool{"10.59.87.220": true}, taken: true},
		"with two":                         {has: map[string]bool{"10.59.87.220": true, "10.59.87.227": true}, taken: true},
		"another one":                      {has: map[string]bool{"10.59.87.221": true}},
		"a router for everything":          {answersFor: func(netip.Addr) bool { return true }, everybody: true},
		"a router for the robot's network": {answersFor: robots.Contains, everybody: true},
		"a router, but not for the computers it hears": {
			answersFor: func(a netip.Addr) bool { return robots.Contains(a) && a.String() != "10.59.87.227" }, everybody: true},
		"a computer behind such a router": {has: map[string]bool{"10.59.87.220": true}, answersFor: robots.Contains,
			taken: true, everybody: true},
	} {
		for _, address := range []string{"10.59.87.220"} {
			taken, everybody := isTaken(netip.MustParseAddr(address), func(asked netip.Addr) (macs []string) {
				if test.has[asked.String()] {
					macs = append(macs, computer)
				}
				if test.answersFor != nil && test.answersFor(asked) {
					macs = append(macs, router)
				}
				return macs
			})
			assert.Equal(t, test.taken, taken, name)
			assert.Equal(t, test.everybody, everybody, name)
		}
	}
	// Whichever number is given, four others are asked for, all of them among those that the field gives out.
	for host := FirstHost; host <= LastHost; host++ {
		address := netip.AddrFrom4([4]byte{10, 59, 87, byte(host)})
		asked := make(chan netip.Addr, 10)
		isTaken(address, func(a netip.Addr) []string { asked <- a; return []string{router} })
		close(asked)
		different := map[netip.Addr]bool{}
		for a := range asked {
			different[a] = true
			assert.True(t, a == nobody || GivenAddress(a.String(), 5987), "%v for %v", a, address)
		}
		assert.Len(t, different, 6, "%v", address)
	}
}
