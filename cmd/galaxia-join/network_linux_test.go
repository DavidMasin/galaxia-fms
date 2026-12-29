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
	"runtime"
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
		"laptop": {"10.0.100.30/24"}, "other": {"10.0.100.40/24"}, "router": {"10.0.100.9/24"}} {
		command("netns", "add", "gj-"+name)
		t.Cleanup(func() { _ = exec.Command("ip", "netns", "del", "gj-"+name).Run() })
		command("-n", "gj-"+name, "link", "set", "lo", "up")
		plug(name, "eth0", map[string]string{"field": "02:00:00:00:01:05", "robot": "02:00:00:00:01:02",
			"laptop": "02:00:00:00:01:30", "other": "02:00:00:00:01:40", "router": "02:00:00:00:01:09"}[name], addresses...)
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
	// The program for a laptop such as this one lies beside the field app.
	require.NoError(t, copyProgram(filepath.Join(programs, "galaxia-join"), filepath.Join(programs,
		"galaxia-join-"+runtime.GOOS+"-"+runtime.GOARCH)))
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

	// How somebody gets there who types the short name, and the line of the page for a terminal.
	run := func(name, script string) string {
		t.Helper()
		output, err := exec.Command("ip", "netns", "exec", "gj-"+name, "bash", "-c", script).CombinedOutput()
		require.NoError(t, err, "%s: %s", script, output)
		return strings.TrimSpace(string(output))
	}
	require.Equal(t, "10.0.100.5", run("laptop", "ip route add 224.0.0.0/4 dev eth0; python3 - <<'END'\n"+askForName+"\nEND"))
	const byName = "curl -s --noproxy '*' --resolve join.local:80:10.0.100.5 "
	require.Equal(t, "http://10.0.100.5:8770/join", run("laptop", byName+"-o /dev/null -w '%{redirect_url}' http://join.local"))
	require.Contains(t, run("laptop", byName+"-L http://join.local"), `"http://10.0.100.5:8770/join/get/$(uname -s)-$(uname -m)"`)
	require.Contains(t, run("laptop", byName+"-L http://join.local/join/sign"), "Bring your laptop")
	require.Equal(t, "same", run("laptop", "cd "+folder+` && curl --noproxy '*' -sfo galaxia-join "http://10.0.100.5:8770/join/get/$(uname -s)-$(uname -m)" && cmp galaxia-join `+
		filepath.Join(programs, "galaxia-join")+" && echo same"))

	// One yes at the field, one at the laptop.
	answer(waiting.Key, fieldctl.ComputerAnswer{LetIn: true, Code: waiting.Code, Wants: waiting.Wants})
	eventually("it is let in", func() bool { return stands().State == join.In })
	require.Equal(t, []string{"10.0.100.30/24"}, addresses(), "not before somebody at the laptop compared the code")
	key, _ := json.Marshal(map[string][]byte{"key": stands().Key})
	require.NoError(t, ask("laptop", "http://"+join.PageAddress+"/api/confirm", string(key), nil))
	// The robot is off, then on without a program, then its program runs: each is said as it is.
	eventually("it has an address", func() bool { return stands().Address != "" })
	require.False(t, stands().Deploy || stands().Dashboard, "no robot answers yet")
	// It answers a ping, and it says that nothing listens: it is on, and holds nobody back.
	eventually("the check says so", func() bool { return len(stands().Checks) == 2 })
	require.Contains(t, stands().Checks[1].Fix, "Restart the robot")
	command("-n", "gj-robot", "link", "set", "eth0", "down")
	eventually("it is off", func() bool { return len(stands().Checks) == 1 && stands().Checks[0].State == join.CheckBad })
	command("-n", "gj-robot", "link", "set", "eth0", "up")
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
	require.NoError(t, ask("laptop", "http://"+join.PageAddress+"/api/leave", "{}", nil))
	eventually("the program ends when it is asked to", func() bool { return stands().Name == "" })

	// Back in normal mode another program comes, on a network where a router answers for every address of the robot's network,
	// and where another computer took the first one that the field gives.
	require.NoError(t, ask("field", "http://localhost:8770/api/mode", `{"mode":"normal"}`, nil))
	eventually("normal mode again", func() bool {
		var state fieldctl.FieldState
		_ = ask("field", "http://localhost:8770/api/state", "", &state)
		return state.Mode == "normal" && (state.Change == nil || state.Change.State != "running")
	})
	before := addresses()
	start("router", "python3", "-c", answersForAll)
	command("-n", "gj-other", "addr", "add", "10.59.87.220/24", "dev", "eth0")
	command("-n", "gj-other", "addr", "add", "10.59.87.221/24", "dev", "eth0")
	start("laptop", filepath.Join(programs, "galaxia-join"), "run", "-folder", filepath.Join(folder, "another"))
	eventually("it asks", func() bool {
		for _, waiting = range computers().Waiting {
			if waiting.Name != "Simulated laptop" {
				return stands().Code == waiting.Code
			}
		}
		return false
	})
	require.NotEmpty(t, stands().Asked)
	answer(waiting.Key, fieldctl.ComputerAnswer{LetIn: true, Code: waiting.Code, Wants: waiting.Wants})
	eventually("it is let in", func() bool { return stands().State == join.In })
	key, _ = json.Marshal(map[string][]byte{"key": stands().Key})
	require.NoError(t, ask("laptop", "http://"+join.PageAddress+"/api/confirm", string(key), nil))
	eventually("it finds an address that is free, and reaches the robot", func() bool { return stands().Deploy })
	require.True(t, join.GivenAddress(stands().Address, 5987), stands().Address)
	require.NotContains(t, []string{"10.59.87.220", "10.59.87.221"}, stands().Address)

	// Leaving: the computer is as it was, and the field has forgotten it.
	require.NoError(t, ask("laptop", "http://"+join.PageAddress+"/api/leave", "{}", nil))
	eventually("it is as it was", func() bool { return fmt.Sprint(addresses()) == fmt.Sprint(before) })
	for _, computer := range computers().Computers {
		require.NotEqual(t, waiting.Key, computer.Key)
	}
}

// askForName asks the network for join.local as a computer does, and prints the address.
const askForName = `import socket
s = socket.socket(socket.AF_INET, socket.SOCK_DGRAM)
s.settimeout(3)
q = b"\x00\x07\x00\x00\x00\x01\x00\x00\x00\x00\x00\x00\x04join\x05local\x00\x00\x01\x00\x01"
for _ in range(10):
    s.sendto(q, ("224.0.0.251", 5353))
    try:
        answer = s.recv(2000)
    except socket.timeout:
        continue
    print(socket.inet_ntoa(answer[answer.rindex(b"\x00\x04") + 2:][:4]) if answer.count(b"\x00\x04") else "none")
    break`

// answersForAll is a router that says of every address on the robot's network that it is there, but for the robot's own.
const answersForAll = `import socket
s = socket.socket(socket.AF_PACKET, socket.SOCK_RAW, socket.htons(0x0806))
s.bind(("eth0", 0x0806))
own = bytes.fromhex("020000000109")
while True:
    p = s.recv(2000)
    if p[20:22] == b"\x00\x01" and p[38:41] == bytes([10, 59, 87]) and p[41] != 2 and p[6:12] != own:
        s.send(p[6:12] + own + p[12:20] + b"\x00\x02" + own + p[38:42] + p[22:28] + p[28:32] + bytes(18))`
