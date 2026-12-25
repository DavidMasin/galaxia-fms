package main

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestFirewallRules(t *testing.T) {
	const program = `C:\Users\Field\AppData\Local\Galaxia cameras\program\galaxia-camera.exe`
	start := "v2.32|Action=Allow|Active=TRUE|Dir=In|"
	end := `|RA4=LocalSubnet|RA6=LocalSubnet|App=` + program + `|Name=Galaxia cameras|`
	tcp, udp := start+"Protocol=6|LPort=8791|LPort=8796"+end, start+"Protocol=17|LPort=8791"+end
	assert.False(t, lets(nil, program, true))
	assert.False(t, lets([]string{tcp}, program, true), "the cameras could not find it")
	assert.True(t, lets([]string{"", tcp, udp}, `c:\users\field\appdata\local\galaxia cameras\program\GALAXIA-CAMERA.exe`, true))
	assert.False(t, lets([]string{tcp, udp}, `C:\other\galaxia-camera.exe`, true))
	assert.False(t, lets([]string{start + "Protocol=6|LPort=8791" + end, udp}, program, true), "no phones")

	block := `v2.32|Action=Block|Active=TRUE|Dir=In|Protocol=6|Profile=Public|App=` + program + `|Name=galaxia-camera.exe|`
	assert.False(t, lets([]string{tcp, udp, block}, program, true), "a question that nobody answered")
	assert.True(t, lets([]string{tcp, udp, `v2.32|Action=Block|Active=FALSE|Dir=In|App=` + program + `|`}, program, true))

	// As Windows writes them when somebody says yes to its question.
	yes := func(protocol string) string {
		return "v2.10|Action=Allow|Active=TRUE|Dir=In|Protocol=" + protocol + "|Profile=Public|App=" +
			strings.ToLower(program) + "|Name=galaxia-camera.exe|Desc=galaxia-camera.exe|Defer=User|"
	}
	assert.True(t, lets([]string{yes("6"), yes("17")}, program, false))
	assert.False(t, lets([]string{yes("6"), yes("17")}, program, true))
	ranged := "v2.33|Action=Allow|Active=TRUE|Dir=In|Protocol=6|LPort2_10=5000-5020|App=" + program + "|"
	assert.False(t, lets([]string{ranged, udp}, program, false))
}
