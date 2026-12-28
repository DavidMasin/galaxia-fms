package fieldctl

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/DavidMasin/galaxia-fms/guard"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestComputersOnANetwork plays a field with computers of their own: network namespaces on one bridge, which passes
// everything on as the ProCurve does within a VLAN. The guards set real firewalls, and real connections are tried.
// It needs root, and runs by hand or in the checks on GitHub:
//
//	go test -c -o /tmp/fieldctl.test ./fieldctl && sudo GALAXIA_NETWORK_TEST=1 /tmp/fieldctl.test -test.run OnANetwork -test.v

const networkRole = "GALAXIA_NETWORK_ROLE"

// arpHardware is the simulated field with this computer's real ARP table.
type arpHardware struct{ *SimulatedHardware }

func (arpHardware) Neighbors(context.Context) ([]Neighbor, error) {
	data, err := os.ReadFile("/proc/net/arp")
	return ParseArp(string(data)), err
}

func (hardware arpHardware) Switch() SwitchDriver { return &ManualSwitch{profile: hardware.Profile} }

func TestMain(m *testing.M) {
	switch os.Getenv(networkRole) {
	case "":
		os.Exit(m.Run())
	case "field":
		playField()
	case "computer":
		playComputer()
	}
}

func playField() {
	profile := DefaultProfile()
	profile.SetPath(os.Getenv("FOLDER") + "/galaxia-field.yaml")
	profile.RobotRadio.TeamNumber = 5987
	controller := NewController(profile, arpHardware{NewSimulatedHardware(profile, "normal")}, true)
	reply := func(w http.ResponseWriter, value any, err error) {
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		_ = json.NewEncoder(w).Encode(value)
	}
	mux := http.NewServeMux()
	mux.HandleFunc(guard.Path, func(w http.ResponseWriter, r *http.Request) {
		var signed guard.Signed
		_ = json.NewDecoder(r.Body).Decode(&signed)
		address, _, _ := net.SplitHostPort(r.RemoteAddr)
		answer, err := controller.Guard(signed, address)
		reply(w, answer, err)
	})
	mux.HandleFunc("/reach", func(w http.ResponseWriter, r *http.Request) {
		reply(w, controller.ComputerReach(controller.RefreshNetwork(r.Context())), nil)
	})
	mux.HandleFunc("/in", func(w http.ResponseWriter, r *http.Request) {
		reply(w, "", controller.LetGuardIn(r.FormValue("key")))
	})
	mux.HandleFunc("/out", func(w http.ResponseWriter, r *http.Request) {
		reply(w, "", controller.RemoveGuard(r.FormValue("key")))
	})
	controller.guards.probe = guard.Probe
	mux.HandleFunc("/test", func(w http.ResponseWriter, r *http.Request) {
		result, err := controller.TestComputers(r.Context(), r.FormValue("from"), r.FormValue("to"))
		reply(w, result, err)
	})
	mux.HandleFunc("/rule", func(w http.ResponseWriter, r *http.Request) {
		err := profile.SetDeviceAccess(r.FormValue("mac"), &Access{Computers: r.FormValue("rule"),
			ComputersFrom: r.FormValue("from")})
		controller.RefreshNetwork(r.Context())
		reply(w, "", err)
	})
	go func() {
		for range time.Tick(300 * time.Millisecond) {
			controller.RefreshNetwork(context.Background())
		}
	}()
	fmt.Println(http.ListenAndServe(":8770", mux))
}

// playComputer has two services that anybody may open, a shared folder's port and a UDP one, and the guard when
// asked for.
func playComputer() {
	for _, port := range []string{"445", "8791"} {
		listener, err := net.Listen("tcp", ":"+port)
		if err != nil {
			panic(err)
		}
		go func() {
			for {
				if connection, err := listener.Accept(); err == nil {
					connection.Close()
				}
			}
		}()
	}
	packets, err := net.ListenPacket("udp", ":5005")
	if err != nil {
		panic(err)
	}
	go func() {
		buffer := make([]byte, 100)
		for {
			if n, from, err := packets.ReadFrom(buffer); err == nil {
				_, _ = packets.WriteTo(buffer[:n], from)
			}
		}
	}()
	if folder := os.Getenv("FOLDER"); folder != "" {
		keeper, err := guard.New(folder, "", guard.NewFirewall())
		if err != nil {
			panic(err)
		}
		keeper.Every = 300 * time.Millisecond
		keeper.Run(context.Background())
	}
	select {}
}

type playedNetwork struct {
	t     *testing.T
	names map[string]string // Address by computer.
}

func command(t *testing.T, name string, arguments ...string) {
	output, err := exec.Command(name, arguments...).CombinedOutput()
	require.NoError(t, err, "%s %v: %s", name, arguments, output)
}

func (network *playedNetwork) add(name, address, mac string) {
	t := network.t
	inside := "gx-" + name
	command(t, "ip", "netns", "add", inside)
	t.Cleanup(func() { _ = exec.Command("ip", "netns", "del", inside).Run() })
	command(t, "ip", "link", "add", inside, "type", "veth", "peer", "name", "eth0", "address", mac, "netns", inside)
	command(t, "ip", "link", "set", inside, "netns", "gx-switch")
	command(t, "ip", "-n", "gx-switch", "link", "set", inside, "master", "br0", "up")
	command(t, "ip", "-n", inside, "addr", "add", address+"/24", "dev", "eth0")
	command(t, "ip", "-n", inside, "link", "set", "lo", "up")
	command(t, "ip", "-n", inside, "link", "set", "eth0", "up")
	network.names[name] = address
}

func (network *playedNetwork) start(name, role, folder string) *exec.Cmd {
	program := exec.Command("ip", "netns", "exec", "gx-"+name, os.Args[0])
	program.Env = append(os.Environ(), networkRole+"="+role, "FOLDER="+folder)
	program.Stderr = os.Stderr
	require.NoError(network.t, program.Start())
	stop := func() { _ = program.Process.Kill(); _ = program.Wait() }
	network.t.Cleanup(stop)
	return program
}

// opens tries a connection from one computer to an address, with bash's own.
func (network *playedNetwork) opens(from, kind, address, port string) bool {
	script := "exec 3<>/dev/" + kind + "/" + address + "/" + port
	if kind == "udp" {
		script += "; echo hello >&3; [ \"$(timeout 1 head -c 5 <&3)\" = hello ]"
	}
	return exec.Command("ip", "netns", "exec", "gx-"+from, "timeout", "1.5", "bash", "-c", script).Run() == nil
}

func (network *playedNetwork) field(path string) []byte {
	output, err := exec.Command("ip", "netns", "exec", "gx-field", "curl", "-sf", "--noproxy", "*",
		"http://127.0.0.1:8770"+path).Output()
	require.NoError(network.t, err, path)
	return output
}

func (network *playedNetwork) reach(mac string) ComputerReach {
	var reaches map[string]ComputerReach
	require.NoError(network.t, json.Unmarshal(network.field("/reach"), &reaches))
	return reaches[mac]
}

func TestComputersOnANetwork(t *testing.T) {
	if os.Getenv("GALAXIA_NETWORK_TEST") == "" {
		t.Skip("needs root and GALAXIA_NETWORK_TEST=1")
	}
	const ds, laptop, other, robot = "02:00:00:00:00:20", "02:00:00:00:00:30", "02:00:00:00:00:40", "02:00:00:00:00:02"
	network := &playedNetwork{t: t, names: map[string]string{}}
	command(t, "ip", "netns", "add", "gx-switch")
	t.Cleanup(func() { _ = exec.Command("ip", "netns", "del", "gx-switch").Run() })
	command(t, "ip", "-n", "gx-switch", "link", "add", "br0", "type", "bridge")
	command(t, "ip", "-n", "gx-switch", "link", "set", "br0", "up")
	network.add("field", "10.0.100.5", "02:00:00:00:00:05")
	network.add("ds", "10.0.100.20", ds)
	network.add("laptop", "10.0.100.30", laptop)
	network.add("other", "10.0.100.40", other)
	network.add("robot", "10.59.87.2", robot)
	command(t, "ip", "-n", "gx-ds", "addr", "add", "10.59.87.20/24", "dev", "eth0")
	command(t, "ip", "-n", "gx-other", "addr", "add", "10.59.87.40/24", "dev", "eth0")
	folder := t.TempDir()
	keptBy := func(name string) string {
		path := filepath.Join(folder, name)
		require.NoError(t, os.MkdirAll(path, 0o755))
		return path
	}
	field := network.start("field", "field", keptBy("field"))
	network.start("ds", "computer", keptBy("ds"))
	network.start("laptop", "computer", "")
	network.start("other", "computer", keptBy("other"))
	network.start("robot", "computer", "")
	eventually := func(what string, check func() bool) {
		t.Helper()
		require.Eventually(t, check, 15*time.Second, 200*time.Millisecond, what)
	}
	open := func(from, address string) bool { return network.opens(from, "tcp", address, "445") }
	eventually("the computers start", func() bool {
		return open("laptop", "10.0.100.20") && open("robot", "10.59.87.20") && open("other", "10.0.100.30") &&
			open("laptop", "10.0.100.5") == false
	})
	// The field knows the laptop once it has talked to it.
	open("laptop", "10.0.100.5")

	// Until David chooses anything, nothing changes.
	for _, mac := range []string{ds, other} {
		eventually("the guards ask", func() bool { return network.reach(mac).Asking })
		reach := network.reach(mac)
		network.field("/in?key=" + reach.Key)
		require.NoError(t, guard.Confirm(filepath.Join(folder, map[string]string{ds: "ds", other: "other"}[mac]), reach.Code))
	}
	eventually("the guards are in", func() bool { return network.reach(ds).State == ReachEnforced })
	assert.True(t, open("laptop", "10.0.100.20"))
	assert.True(t, open("other", "10.0.100.20"))

	link, _ := exec.Command("bash", "-c",
		"ip -n gx-ds -6 -o addr show dev eth0 scope link | grep -o 'fe80[^/]*'").Output()
	link6 := strings.TrimSpace(string(link))
	if link6 != "" {
		link6 += "%eth0"
		eventually("they reach each other over IPv6", func() bool { return open("other", link6) })
	} else {
		t.Log("This machine has no IPv6, so that is not tried")
	}

	network.field("/rule?mac=" + ds + "&rule=chosen&from=" + laptop)
	eventually("the rule holds", func() bool {
		return !open("other", "10.0.100.20") && network.reach(ds).State == ReachEnforced
	})
	assert.True(t, open("laptop", "10.0.100.20"), "the chosen one gets in")
	assert.False(t, open("other", "10.59.87.20"), "not at its second address either")
	assert.False(t, network.opens("other", "udp", "10.0.100.20", "5005"))
	assert.True(t, network.opens("laptop", "udp", "10.0.100.20", "5005"))
	assert.True(t, open("field", "10.0.100.20"), "the field computer always gets in")
	assert.True(t, open("robot", "10.59.87.20"), "and so does the robot")
	assert.True(t, network.opens("robot", "udp", "10.59.87.20", "5005"))
	assert.True(t, network.opens("other", "tcp", "10.0.100.20", "8791"), "a camera's pictures still come in")
	for _, address := range []string{"10.0.100.40", "10.59.87.2"} {
		assert.True(t, open("ds", address), "what the guarded computer opens itself works")
		assert.True(t, network.opens("ds", "udp", address, "5005"))
	}
	assert.True(t, network.opens("ds", "tcp", "10.0.100.5", "8770"), "the field computer, where the stops go")
	assert.NoError(t, exec.Command("ip", "netns", "exec", "gx-other", "ping", "-c", "1", "-W", "1", "10.0.100.20").Run(),
		"ping goes on")
	assert.True(t, open("laptop", "10.0.100.40"), "a computer without a rule is open")
	if link6 != "" {
		assert.False(t, open("other", link6), "nor over IPv6")
	}
	eventually("the other computer tells that it was kept out", func() bool {
		tried := network.reach(ds).Tried
		return len(tried) == 1 && !tried[0].In && !tried[0].Should
	})

	try := func(from, to string) ComputerTest {
		var result ComputerTest
		require.NoError(t, json.Unmarshal(network.field("/test?from="+from+"&to="+to), &result))
		t.Log(result.Text)
		return result
	}
	assert.Equal(t, []any{TestNo, true, true}, said(try(other, ds)))
	assert.Equal(t, []any{TestYes, true, true}, said(try(ds, other)))
	assert.Equal(t, []any{TestYes, true, true}, said(try(ds, laptop)))
	assert.Equal(t, []any{TestYes, true, true}, said(try("", ds)))
	assert.Equal(t, []any{TestYes, false, true}, said(try(laptop, ds)))
	// Asked in the moment the rule changes, it tells of the new one.
	network.field("/rule?mac=" + ds + "&rule=chosen&from=" + laptop + "," + other)
	assert.Equal(t, []any{TestYes, true, true}, said(try(other, ds)))
	network.field("/rule?mac=" + ds + "&rule=chosen&from=" + laptop)
	assert.Equal(t, []any{TestNo, true, true}, said(try(other, ds)))

	// Another computer takes the laptop's address.
	command(t, "ip", "-n", "gx-laptop", "link", "set", "eth0", "down")
	command(t, "ip", "-n", "gx-other", "addr", "add", "10.0.100.30/24", "dev", "eth0")
	command(t, "ip", "-n", "gx-other", "route", "replace", "10.0.100.20/32", "dev", "eth0", "src", "10.0.100.30")
	command(t, "ip", "-n", "gx-ds", "neigh", "flush", "dev", "eth0")
	assert.False(t, open("other", "10.0.100.20"), "its adapter gives it away")
	command(t, "ip", "-n", "gx-other", "route", "del", "10.0.100.20/32")
	command(t, "ip", "-n", "gx-other", "addr", "del", "10.0.100.30/24", "dev", "eth0")
	command(t, "ip", "-n", "gx-laptop", "link", "set", "eth0", "up")
	command(t, "ip", "-n", "gx-ds", "neigh", "flush", "dev", "eth0")

	network.field("/rule?mac=" + ds + "&rule=none")
	eventually("nobody gets in", func() bool { return !open("laptop", "10.0.100.20") })

	// The field app goes away, and somebody takes the rules out.
	_ = field.Process.Kill()
	command(t, "ip", "netns", "exec", "gx-ds", "nft", "delete", "table", "inet", "galaxia_guard")
	eventually("the rules come back", func() bool { return !open("laptop", "10.0.100.20") })
	status, err := guard.ReadStatus(filepath.Join(folder, "ds"))
	require.NoError(t, err)
	assert.True(t, status.Enforced)

	// Another field app at the same address has another key, so it is not followed.
	network.start("field", "field", keptBy("impostor"))
	eventually("the impostor answers", func() bool {
		status, err := guard.ReadStatus(filepath.Join(folder, "ds"))
		return err == nil && strings.Contains(status.Problem, "another field computer")
	})
	assert.False(t, open("laptop", "10.0.100.20"))
	assert.True(t, network.reach(ds).Asking)

	// With nobody let in, and a field that is not followed, the FMS and the robot still come in.
	assert.True(t, open("field", "10.0.100.20"))
	assert.True(t, open("robot", "10.59.87.20"))
	assert.True(t, network.opens("ds", "tcp", "10.0.100.5", "8770"))
}
