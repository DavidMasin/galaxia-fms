package dsctl

import (
	"github.com/stretchr/testify/assert"
	"testing"
)

func TestAdaptersReads(t *testing.T) {
	adapters, err := Adapters()
	assert.Nil(t, err)
	for _, adapter := range adapters {
		t.Logf("%+v", adapter)
		assert.NotEmpty(t, adapter.Name)
		assert.Positive(t, adapter.Index)
		for _, address := range adapter.Addresses {
			_, _, err = splitAddress(address)
			assert.Nil(t, err)
		}
	}
}

func TestNetshCommands(t *testing.T) {
	assert.Equal(t, []string{
		"interface ipv4 set interface interface=12 dhcpstaticipcoexistence=disabled",
		"interface ipv4 set address name=12 source=dhcp",
		"interface ipv4 set dnsservers name=12 source=dhcp",
	}, automaticAddressCommands(12))

	commands, err := fixedAddressCommands(12, FixedAddress{Addresses: []string{"10.0.100.20/24", "10.59.87.20/24"},
		Gateway: "10.0.100.9", Dns: []string{"10.0.100.5", "nonsense", "1.1.1.1"}})
	assert.Nil(t, err)
	assert.Equal(t, []string{
		"interface ipv4 set address name=12 source=static address=10.0.100.20 mask=255.255.255.0 gateway=10.0.100.9",
		"interface ipv4 add address name=12 address=10.59.87.20 mask=255.255.255.0",
		"interface ipv4 set dnsservers name=12 source=static address=10.0.100.5 validate=no",
		"interface ipv4 add dnsservers name=12 address=1.1.1.1 validate=no",
	}, commands)

	commands, err = addAddressCommands(12, "10.59.87.20/24", false)
	assert.Nil(t, err)
	assert.Equal(t, []string{
		"interface ipv4 set interface interface=12 dhcpstaticipcoexistence=enabled",
		"interface ipv4 add address name=12 address=10.59.87.20 mask=255.255.255.0",
	}, commands)
}

// What is typed into a settings file never becomes part of a command.
func TestNetshCommandsTakeOnlyAddresses(t *testing.T) {
	for _, address := range []string{"", "10.0.0.1", "10.0.0.1/24 & calc", "& calc", "fe80::1/64"} {
		_, err := addAddressCommands(3, address, true)
		assert.NotNil(t, err, address)
		_, err = fixedAddressCommands(3, FixedAddress{Addresses: []string{address}})
		assert.NotNil(t, err, address)
	}
	commands, err := fixedAddressCommands(3, FixedAddress{Addresses: []string{"10.0.0.1/24"}, Gateway: "& calc"})
	assert.Nil(t, err)
	assert.Contains(t, commands[0], "gateway=none")
	_, err = fixedAddressCommands(3, FixedAddress{})
	assert.Equal(t, errNoAddresses, err)
}

func TestCableDescription(t *testing.T) {
	assert.True(t, cableDescription("Realtek USB GbE Family Controller"))
	assert.False(t, cableDescription("Hyper-V Virtual Ethernet Adapter"))
	assert.False(t, cableDescription("Remote NDIS Compatible Device"))
}
