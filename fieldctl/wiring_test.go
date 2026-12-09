package fieldctl

import (
	"github.com/stretchr/testify/assert"
	"strings"
	"testing"
)

func TestWiringFollowsTheProfile(t *testing.T) {
	profile := DefaultProfile()
	profile.UseHP1700()
	profile.Internet.Router = "10.0.100.9"
	wiring := profile.Wiring()

	byPort := map[int]WiringRow{}
	for _, row := range wiring.Rows {
		byPort[row.Port] = row
	}
	assert.Equal(t, "Red 1 driver station computer", byPort[1].What)
	assert.Equal(t, "VLAN 10", byPort[1].Vlans["fms"])
	assert.Equal(t, "VLAN 1", byPort[1].Vlans["normal"])
	assert.Contains(t, byPort[7].What, "VH-109 field radio")
	assert.Equal(t, "VLAN 1, and 10, 20, 30, 40, 50, 60 tagged", byPort[7].Vlans["fms"])
	assert.Contains(t, byPort[8].What, "This computer")
	assert.Contains(t, byPort[9].What, "TP-Link Archer C54: one of its LAN ports")
	assert.Equal(t, "The venue's internet cable", byPort[23].What)
	assert.Contains(t, byPort[22].What, "WAN port")
	assert.Equal(t, "VLAN 900", byPort[22].Vlans["normal"])
	assert.Equal(t, "VLAN 900", byPort[23].Vlans["fms-ds"])
	assert.Len(t, wiring.Rows, 11)
	assert.Equal(t, []string{"fms", "fms-ds", "normal"}, []string{wiring.Modes[0].Id, wiring.Modes[1].Id,
		wiring.Modes[2].Id})
	assert.Contains(t, wiring.OtherPorts, "VLAN 1")
	notes := strings.Join(wiring.Notes, " ")
	assert.Contains(t, notes, "192.168.2.10) is in VLAN 1")
	assert.Contains(t, notes, "10.TE.AM.5")

	// Without the internet set up, ports 22 and 23 are not cabled.
	profile.Internet.Router = ""
	assert.Len(t, profile.Wiring().Rows, 9)
}
