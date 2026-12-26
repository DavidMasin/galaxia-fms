package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"golang.org/x/sys/windows"
)

// It changes the firewall, so it runs only on the automatic tests' computers, which are thrown away.
func TestOpenFirewall(t *testing.T) {
	if os.Getenv("CI") != "true" || !windows.GetCurrentProcessToken().IsElevated() {
		t.Skip("only for the automatic tests")
	}
	program := filepath.Join(t.TempDir(), "with a space", "galaxia-camera.exe")
	assert.Nil(t, os.Mkdir(filepath.Dir(program), 0o755))
	assert.Nil(t, os.WriteFile(program, nil, 0o755)) // Windows makes no rule for a program that is not there.
	netsh := func(arguments ...string) {
		said, err := exec.Command("netsh", append([]string{"advfirewall", "firewall"}, arguments...)...).CombinedOutput()
		assert.Nil(t, err, string(said))
	}
	assert.False(t, firewallIsOpen(program, false))
	// What Windows leaves behind when its question was closed.
	for _, protocol := range []string{"TCP", "UDP"} {
		netsh("add", "rule", "name=galaxia-camera.exe", "program="+program, "dir=in", "action=block", "protocol="+protocol)
	}
	assert.False(t, firewallIsOpen(program, false))
	assert.Nil(t, openFirewall(program))
	assert.True(t, firewallIsOpen(program, false))
	assert.True(t, firewallIsOpen(program, true))
	assert.False(t, firewallIsOpen(program+"x", false), "only for this program")
	netsh("delete", "rule", "name=all", "program="+program)
	assert.False(t, firewallIsOpen(program, false))
}
