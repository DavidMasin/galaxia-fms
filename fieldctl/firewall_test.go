package fieldctl

import (
	"github.com/stretchr/testify/assert"
	"testing"
)

func TestFirewallRuleHasPorts(t *testing.T) {
	ports := "8080,8083,1883,8770,1750"
	asMade := "Rule Name:  Galaxia FMS (web, devices)\r\nLocalPort:  8080,8083,1883,8770,1750\r\n"
	sorted := "Rule Name:  Galaxia FMS (web, devices)\r\nLocalPort:  1750,1883,8080,8083,8770\r\n"
	ranged := "Regelname:  Galaxia FMS (web, devices)\r\nLokaler Port:  1750,1883,8080-8083,8770\r\n"
	assert.True(t, firewallRuleHasPorts(asMade, ports))
	assert.True(t, firewallRuleHasPorts(sorted, ports), "Windows listing the ports in its own order")
	assert.True(t, firewallRuleHasPorts(ranged, ports))
	assert.False(t, firewallRuleHasPorts("LocalPort:  8080,8083,1883,1750\r\n", ports), "8770 is missing")
	assert.False(t, firewallRuleHasPorts("No rules match the specified criteria.", ports))
}
