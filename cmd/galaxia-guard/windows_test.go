package main

import (
	"crypto/ed25519"
	"encoding/json"
	"github.com/DavidMasin/galaxia-fms/guard"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// TestOnThisComputer puts the guard on this very computer, with a pretend field, and tries to get in from a Windows
// container. For a machine that is thrown away: it changes the firewall.
func TestOnThisComputer(t *testing.T) {
	if os.Getenv("GALAXIA_GUARD_TEST") == "" {
		t.Skip("changes this computer; set GALAXIA_GUARD_TEST=1 on one that is thrown away")
	}
	do := func(name string, arguments ...string) string {
		output, err := exec.Command(name, arguments...).CombinedOutput()
		require.NoError(t, err, "%s %v: %s", name, arguments, output)
		return strings.TrimSpace(string(output))
	}
	_, key, err := ed25519.GenerateKey(nil)
	require.NoError(t, err)
	var mutex sync.Mutex
	var last guard.Report
	verdict := guard.Verdict{State: guard.Asking}
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	require.NoError(t, err)
	go http.Serve(listener, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var signed guard.Signed
		_ = json.NewDecoder(r.Body).Decode(&signed)
		report, err := guard.OpenReport(signed)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		mutex.Lock()
		defer mutex.Unlock()
		last = report
		_ = json.NewEncoder(w).Encode(guard.SignVerdict(key, report, verdict))
	}))

	// A service of this computer, which its firewall lets everybody open.
	service, err := net.Listen("tcp4", ":5005")
	require.NoError(t, err)
	go http.Serve(service, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte("in")) }))
	do("netsh", "advfirewall", "firewall", "add", "rule", "name=Test service", "dir=in", "action=allow", "protocol=TCP",
		"localport=5005", "profile=any")
	echo := filepath.Join(t.TempDir(), "echo.exe")
	do("go", "build", "-o", echo, "./testdata/echo")
	container := do("docker", "create", "mcr.microsoft.com/windows/nanoserver:ltsc2025", `C:\echo.exe`)
	container = container[strings.LastIndex(container, "\n")+1:]
	t.Cleanup(func() { _ = exec.Command("docker", "rm", "-f", container).Run() })
	do("docker", "cp", echo, container+`:C:\echo.exe`)
	do("docker", "start", container)
	inspect := func(format string) string { return do("docker", "inspect", "-f", format, container) }
	address := inspect("{{range .NetworkSettings.Networks}}{{.IPAddress}}{{end}}")
	host := inspect("{{range .NetworkSettings.Networks}}{{.Gateway}}{{end}}")
	_, network, err := net.ParseCIDR(address + "/20")
	require.NoError(t, err)
	t.Logf("The container is %s, this computer is %s", address, host)
	getsIn := func() bool {
		output, _ := exec.Command("docker", "exec", container, "curl.exe", "-s", "-m", "3", "http://"+host+":5005/").Output()
		return string(output) == "in"
	}
	// answers tells if the container's answer comes back on a connection that this computer opens.
	answers := func(network string) bool {
		connection, err := net.DialTimeout(network, net.JoinHostPort(address, "5006"), 3*time.Second)
		if err != nil {
			return false
		}
		defer connection.Close()
		_ = connection.SetDeadline(time.Now().Add(3 * time.Second))
		buffer := make([]byte, 5)
		if _, err = connection.Write([]byte("hello")); err == nil {
			_, err = io.ReadFull(connection, buffer)
		}
		return err == nil && string(buffer) == "hello"
	}
	require.Eventually(t, func() bool { return answers("tcp4") && answers("udp4") }, 20*time.Second, time.Second)
	require.True(t, getsIn(), "the container reaches this computer without the guard")

	program := filepath.Join(t.TempDir(), "galaxia-guard.exe")
	do("go", "build", "-o", program, ".")
	said := do(program, "install", "-field", listener.Addr().String())
	t.Log(said)
	mutex.Lock()
	code := guard.Code(last.Key, key.Public().(ed25519.PublicKey))
	// A field that nobody confirmed at this computer sends a list.
	verdict = guard.Verdict{State: guard.In, Policy: &guard.Policy{Rule: guard.Nobody, Networks: []string{network.String()}}}
	last = guard.Report{}
	mutex.Unlock()
	assert.Contains(t, said, code)
	reported := func() bool {
		mutex.Lock()
		defer mutex.Unlock()
		return last.Key != nil
	}
	for range 2 { // The second report comes after the first one's answer.
		mutex.Lock()
		last = guard.Report{}
		mutex.Unlock()
		require.Eventually(t, reported, 60*time.Second, 200*time.Millisecond)
	}
	mutex.Lock()
	assert.Empty(t, last.Applied)
	mutex.Unlock()
	assert.True(t, getsIn(), "a field that nobody confirmed changes nothing")
	wrong, err := exec.Command(program, "confirm", "AAAA-AAAA").CombinedOutput()
	assert.Error(t, err, "%s", wrong)
	do(program, "confirm", code)

	apply := func(policy guard.Policy) {
		t.Helper()
		mutex.Lock()
		verdict = guard.Verdict{State: guard.In, Policy: &policy, Viewers: []string{"10.0.100.5"}}
		mutex.Unlock()
		require.Eventually(t, func() bool {
			mutex.Lock()
			defer mutex.Unlock()
			return last.Applied == policy.Revision()
		}, 60*time.Second, 200*time.Millisecond, "the guard puts the list on")
	}
	networks := []string{network.String()}
	apply(guard.Policy{Rule: guard.Nobody, Networks: networks})
	assert.False(t, getsIn(), "a block wins over the rule that allows")
	assert.True(t, answers("tcp4"), "what this computer opens itself goes on")
	assert.True(t, answers("udp4"), "what this computer opens itself goes on")

	apply(guard.Policy{Rule: guard.Chosen, Networks: networks, Allow: []guard.Address{{Ip: address}}})
	assert.True(t, getsIn(), "a chosen one gets in")
	apply(guard.Policy{Rule: guard.Nobody, Networks: networks})
	assert.False(t, getsIn())

	// Somebody deletes the rules: they come back.
	do("powershell", "-NoProfile", "-Command", "Get-NetFirewallRule -DisplayName 'Galaxia guard *' | Remove-NetFirewallRule")
	require.Eventually(t, func() bool { return !getsIn() }, 40*time.Second, time.Second)

	// A firewall that is off is told.
	do("netsh", "advfirewall", "set", "publicprofile", "state", "off")
	require.Eventually(t, func() bool {
		mutex.Lock()
		defer mutex.Unlock()
		return last.Problem == guard.ErrOff.Error() && last.Applied == ""
	}, 40*time.Second, time.Second)
	assert.Contains(t, do(program, "status"), "does NOT hold")
	do("netsh", "advfirewall", "set", "publicprofile", "state", "on")

	// The camera program, which runs as whoever is signed in, can read who may look.
	assert.Equal(t, []string{"10.0.100.5"}, guard.ReadViewers(guard.ViewersPath()))
	assert.Contains(t, do("icacls", guard.ViewersPath()), "Users:(I)(RX)")

	// The guard's things are closed to other users.
	assert.NotContains(t, do("icacls", dataFolder()), "Users")

	do(program, "install", "-field", listener.Addr().String())
	assert.False(t, getsIn(), "putting it on again keeps the list")
	do(program, "confirm", code)
	apply(guard.Policy{Rule: guard.Chosen, Networks: networks, Allow: []guard.Address{{Ip: address}}})
	assert.True(t, getsIn(), "confirmed again, it follows the field again")
	apply(guard.Policy{Rule: guard.Nobody, Networks: networks})
	assert.False(t, getsIn())
	// A person at the computer can take it off without the field.
	listener.Close()
	do(program, "remove")
	assert.True(t, getsIn(), "without the guard this computer is as before")
	assert.NotContains(t, do("powershell", "-NoProfile", "-Command", "(Get-NetFirewallRule).DisplayName"), "Galaxia guard")
	assert.NoDirExists(t, dataFolder())
	assert.NoFileExists(t, guard.ViewersPath())
}
