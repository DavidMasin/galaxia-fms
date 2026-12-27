package dsctl

import (
	"fmt"
	"github.com/stretchr/testify/assert"
	"net"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

// Windows takes the commands: tried for real, but only on GitHub's own machine, which is thrown away afterwards. The
// address goes on the loopback adapter, so that the machine keeps its network.
func TestWindowsTakesTheCommands(t *testing.T) {
	if os.Getenv("GITHUB_ACTIONS") == "" {
		t.Skip("changes this computer's network settings")
	}
	adapters, err := Adapters()
	assert.Nil(t, err)
	assert.NotEmpty(t, adapters)
	for _, adapter := range adapters {
		if !adapter.Plugged || len(adapter.Addresses) == 0 {
			continue
		}
		commands, err := addAddressCommands(adapter.Index, "10.59.87.77/24", false)
		assert.Nil(t, err)
		output, err := exec.Command("netsh", strings.Fields(commands[0])...).CombinedOutput()
		assert.Nil(t, err, "%s: %s", commands[0], output)
		break
	}

	loopback := 0
	interfaces, _ := net.Interfaces()
	for _, iface := range interfaces {
		if iface.Flags&net.FlagLoopback != 0 {
			loopback = iface.Index
		}
	}
	has := func(ip string) bool {
		addresses, _ := net.InterfaceAddrs()
		for _, address := range addresses {
			if strings.HasPrefix(address.String(), ip+"/") {
				return true
			}
		}
		return false
	}
	assert.Nil(t, AddAddress(Adapter{Index: loopback, Fixed: true}, "10.59.87.77/24"))
	for i := 0; i < 40 && !has("10.59.87.77"); i++ {
		time.Sleep(500 * time.Millisecond)
	}
	assert.True(t, has("10.59.87.77"))
	_ = exec.Command("netsh", "interface", "ipv4", "delete", "address", fmt.Sprintf("name=%d", loopback),
		"address=10.59.87.77").Run()
}
