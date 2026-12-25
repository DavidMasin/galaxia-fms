package main

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestFirewallRules(t *testing.T) {
	const program = `C:\Users\Field\AppData\Local\Galaxia cameras\program\galaxia-camera.exe`
	start := "v2.32|Action=Allow|Active=TRUE|Dir=In|"
	end := `|RA4=LocalSubnet|RA6=LocalSubnet|App=` + program + `|Name=Galaxia cameras|`
	tcp, udp := start+"Protocol=6|LPort=8791|LPort=8796"+end, start+"Protocol=17|LPort=8791"+end
	assert.False(t, lets(nil, program))
	assert.False(t, lets([]string{tcp}, program), "the cameras could not find it")
	assert.True(t, lets([]string{"", tcp, udp}, `c:\users\field\appdata\local\galaxia cameras\program\GALAXIA-CAMERA.exe`))
	assert.False(t, lets([]string{tcp, udp}, `C:\other\galaxia-camera.exe`))
	assert.False(t, lets([]string{start + "Protocol=6|LPort=8791" + end, udp}, program), "no phones")

	block := `v2.32|Action=Block|Active=TRUE|Dir=In|Protocol=6|Profile=Public|App=` + program + `|Name=galaxia-camera.exe|`
	assert.False(t, lets([]string{tcp, udp, block}, program), "a question that nobody answered")
	assert.True(t, lets([]string{tcp, udp, `v2.32|Action=Block|Active=FALSE|Dir=In|App=` + program + `|`}, program))
}
