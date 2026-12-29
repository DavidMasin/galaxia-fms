package main

import (
	"encoding/json"
	"fmt"
	"github.com/DavidMasin/galaxia-fms/fieldctl"
	"github.com/DavidMasin/galaxia-fms/join"
	"github.com/stretchr/testify/require"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

// TestJoinOnANetwork brings a laptop to the robot on a played field: network namespaces on one bridge, as the field's
// network is in normal mode, with the real field app and the real program. It needs root, and runs by hand or in the checks
// on GitHub:
//
//	go test -c -o /tmp/join.test ./cmd/galaxia-join && sudo GALAXIA_NETWORK_TEST=1 PROGRAMS=/folder/with/galaxia-field+galaxia-join /tmp/join.test -test.run OnANetwork -test.v
func TestJoinOnANetwork(t *testing.T) {
	if os.Getenv("GALAXIA_NETWORK_TEST") == "" {
		t.Skip("needs root and GALAXIA_NETWORK_TEST=1")
	}
	programs := os.Getenv("PROGRAMS")
	command := func(arguments ...string) string {
		t.Helper()
		output, err := exec.Command("ip", arguments...).CombinedOutput()
		require.NoError(t, err, "ip %v: %s", arguments, output)
		return string(output)
	}
	command("netns", "add", "gj-switch")
	t.Cleanup(func() { _ = exec.Command("ip", "netns", "del", "gj-switch").Run() })
	command("-n", "gj-switch", "link", "add", "br0", "type", "bridge")
	command("-n", "gj-switch", "link", "set", "br0", "up")
	plug := func(name, adapter, mac string, addresses ...string) {
		wire := "gj-" + name + adapter[len(adapter)-1:]
		command("link", "add", wire, "type", "veth", "peer", "name", adapter, "address", mac, "netns", "gj-"+name)
		command("link", "set", wire, "netns", "gj-switch")
		command("-n", "gj-switch", "link", "set", wire, "master", "br0", "up")
		for _, address := range addresses {
			command("-n", "gj-"+name, "addr", "add", address, "dev", adapter)
		}
		command("-n", "gj-"+name, "link", "set", adapter, "up")
	}
	for name, addresses := range map[string][]string{"field": {"10.0.100.5/24"}, "robot": {"10.59.87.2/24"},
		"laptop": {"10.0.100.30/24"}} {
		command("netns", "add", "gj-"+name)
		t.Cleanup(func() { _ = exec.Command("ip", "netns", "del", "gj-"+name).Run() })
		command("-n", "gj-"+name, "link", "set", "lo", "up")
		plug(name, "eth0", map[string]string{"field": "02:00:00:00:01:05", "robot": "02:00:00:00:01:02",
			"laptop": "02:00:00:00:01:30"}[name], addresses...)
	}
	// It returns how to send it a signal; an interrupt ends it.
	start := func(name string, arguments ...string) func(os.Signal) {
		program := exec.Command("ip", append([]string{"netns", "exec", "gj-" + name}, arguments...)...)
		program.Stderr = os.Stderr
		require.NoError(t, program.Start())
		t.Cleanup(func() { _ = program.Process.Kill(); _ = program.Wait() })
		return func(signal os.Signal) {
			_ = program.Process.Signal(signal)
			if signal == os.Interrupt {
				_ = program.Wait()
			}
		}
	}
	ask := func(name, url, body string, answer any) error {
		arguments := []string{"netns", "exec", "gj-" + name, "curl", "-s", "--noproxy", "*", url}
		if body != "" {
			arguments = append(arguments, "-H", "Content-Type: application/json", "-d", body)
		}
		output, err := exec.Command("ip", arguments...).Output()
		if err == nil && answer != nil {
			err = json.Unmarshal(output, answer)
		}
		return err
	}
	eventually := func(what string, check func() bool) {
		t.Helper()
		require.Eventually(t, check, 30*time.Second, 200*time.Millisecond, what)
	}

	folder := t.TempDir()
	profile := fieldctl.DefaultProfile()
	profile.SetPath(filepath.Join(folder, "field", "galaxia-field.yaml"))
	require.NoError(t, os.MkdirAll(filepath.Join(folder, "field"), 0o755))
	profile.RobotRadio.TeamNumber = 5987
	require.NoError(t, profile.Save())
	field := []string{filepath.Join(programs, "galaxia-field"), "-simulate", "-no-window", "-profile", profile.Path()}
	tellField := start("field", field...)
	// The robot has nothing but the ports that are tried: where code goes to, and where its program answers.
	listens := func(port string) { start("robot", "python3", "-m", "http.server", port) }
	laptop := []string{filepath.Join(programs, "galaxia-join"), "run", "-folder", filepath.Join(folder, "laptop")}
	tellLaptop := start("laptop", laptop...)
	addresses := func() []string {
		var found []string
		for _, word := range strings.Fields(command("-n", "gj-laptop", "-4", "-o", "address")) {
			if address, _, err := net.ParseCIDR(word); err == nil && !address.IsLoopback() {
				found = append(found, word)
			}
		}
		return found
	}
	stands := func() (status join.Status) {
		_ = ask("laptop", "http://"+join.PageAddress+"/api/status", "", &status)
		return status
	}
	computers := func() (view fieldctl.RobotComputers) {
		_ = ask("field", "http://localhost:8770/api/robot-computers", "", &view)
		return view
	}
	answer := func(key string, answer fieldctl.ComputerAnswer) {
		body, _ := json.Marshal(answer)
		require.NoError(t, ask("field", "http://localhost:8770/api/robot-computers/"+key, string(body), nil))
	}
	name, _ := os.Hostname()
	var waiting fieldctl.WaitingComputer
	eventually("the laptop asks", func() bool {
		for _, waiting = range computers().Waiting {
			if waiting.Name != "Simulated laptop" {
				return stands().Code != ""
			}
		}
		return false
	})
	require.Equal(t, name, waiting.Name)
	require.Equal(t, stands().Code, waiting.Code, "both screens show the same code")
	require.Equal(t, []string{"10.0.100.30/24"}, addresses())

	// One yes at the field, one at the laptop.
	answer(waiting.Key, fieldctl.ComputerAnswer{LetIn: true, Code: waiting.Code, Wants: waiting.Wants})
	eventually("it is let in", func() bool { return stands().State == join.In })
	require.Equal(t, []string{"10.0.100.30/24"}, addresses(), "not before somebody at the laptop compared the code")
	key, _ := json.Marshal(map[string][]byte{"key": stands().Key})
	require.NoError(t, ask("laptop", "http://"+join.PageAddress+"/api/confirm", string(key), nil))
	// The robot is off, then on without a program, then its program runs: each is said as it is.
	eventually("it has an address", func() bool { return stands().Address != "" })
	require.False(t, stands().Deploy || stands().Dashboard, "no robot answers yet")
	listens("22")
	eventually("it reaches the robot", func() bool { return stands().Deploy })
	require.False(t, stands().Dashboard, "no program runs on it")
	listens("5810")
	eventually("the robot's program answers", func() bool { return stands().Deploy && stands().Dashboard })
	given := stands().Address
	require.True(t, join.GivenAddress(given, 5987), given)
	require.Equal(t, []string{"10.0.100.30/24", given + "/24"}, addresses())

	// While the field app does not answer, whoever works goes on; and the program finds its way after its own restart.
	tellField(syscall.SIGSTOP)
	eventually("the laptop notices", func() bool { return stands().Network == join.Unknown })
	require.Equal(t, given, stands().Address)
	tellField(syscall.SIGCONT)
	eventually("it goes on", func() bool { return stands().Network == join.Open && stands().Deploy })
	tellLaptop(os.Interrupt)
	require.Equal(t, []string{"10.0.100.30/24"}, addresses(), "the program takes its address with it")
	start("laptop", laptop...)
	eventually("it goes on by itself", func() bool { return stands().Deploy })
	require.Equal(t, given, stands().Address)

	// On a cable instead, with another address and adapter.
	command("-n", "gj-laptop", "addr", "del", "10.0.100.30/24", "dev", "eth0")
	plug("laptop", "eth1", "02:00:00:00:01:31", "10.0.100.31/24")
	eventually("the cable is taken", func() bool {
		return stands().Deploy && fmt.Sprint(addresses()) == fmt.Sprint([]string{"10.0.100.31/24", given + "/24"})
	})
	// In another network the address goes.
	command("-n", "gj-laptop", "addr", "del", "10.0.100.31/24", "dev", "eth1")
	command("-n", "gj-laptop", "addr", "add", "192.168.7.31/24", "dev", "eth1")
	eventually("it leaves", func() bool { return fmt.Sprint(addresses()) == "[192.168.7.31/24]" })
	command("-n", "gj-laptop", "addr", "add", "10.0.100.31/24", "dev", "eth1")
	eventually("it is back", func() bool { return stands().Deploy })

	// Another mode, and taken off.
	require.NoError(t, ask("field", "http://localhost:8770/api/mode", `{"mode":"fms"}`, nil))
	eventually("the mode takes it off", func() bool { return stands().Network == join.Closed && stands().Address == "" })
	require.NotContains(t, addresses(), given+"/24")
	answer(waiting.Key, fieldctl.ComputerAnswer{Confirm: true})
	eventually("it knows that it is off", func() bool { return stands().State == join.Out })
}
