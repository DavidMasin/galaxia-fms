package main

import (
	"bytes"
	"encoding/json"
	"github.com/DavidMasin/galaxia-fms/fieldctl"
	"github.com/DavidMasin/galaxia-fms/join"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"net"
	"net/http"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

func onlyThrownAway(t *testing.T) {
	if os.Getenv("GALAXIA_JOIN_TEST") == "" {
		t.Skip("changes this computer; set GALAXIA_JOIN_TEST=1 on one that is thrown away")
	}
}

func do(t *testing.T, name string, arguments ...string) string {
	t.Helper()
	output, err := exec.Command(name, arguments...).CombinedOutput()
	require.NoError(t, err, "%s %v: %s", name, arguments, output)
	return strings.TrimSpace(string(output))
}

func powershell(t *testing.T, script string) string {
	t.Helper()
	return do(t, "powershell", "-NoProfile", "-NonInteractive", "-Command", script)
}

// endByForce ends the service's process as a crash would.
func endByForce(t *testing.T) {
	t.Helper()
	id := powershell(t, "(Get-CimInstance Win32_Service -Filter \"Name='"+serviceName+"'\").ProcessId")
	require.NotContains(t, []string{"", "0"}, id, "the service runs")
	do(t, "taskkill", "/F", "/PID", id)
}

func addressesOf(t *testing.T, adapter *net.Interface) []string {
	t.Helper()
	addresses, err := adapter.Addrs()
	require.NoError(t, err)
	var found []string
	for _, address := range addresses {
		if prefix, err := netip.ParsePrefix(address.String()); err == nil && prefix.Addr().Is4() {
			found = append(found, prefix.String())
		}
	}
	slices.Sort(found)
	return found
}

// An adapter that gets its address by DHCP goes on doing so beside the address on the robot's network. netsh would switch
// that off.
func TestDhcpStays(t *testing.T) {
	onlyThrownAway(t)
	index, err := strconv.Atoi(powershell(t,
		"(Get-NetIPInterface -AddressFamily IPv4 -Dhcp Enabled -ConnectionState Connected | "+
			"Where-Object InterfaceAlias -notlike 'Loopback*' | Select-Object -First 1).ifIndex"))
	require.NoError(t, err)
	adapter, err := net.InterfaceByIndex(index)
	require.NoError(t, err)
	before := addressesOf(t, adapter)
	t.Logf("%s has %v by DHCP", adapter.Name, before)
	state := func() string {
		return powershell(t, "(Get-NetIPInterface -AddressFamily IPv4 -InterfaceIndex "+strconv.Itoa(index)+").Dhcp; "+
			"(Get-NetIPAddress -AddressFamily IPv4 -InterfaceIndex "+strconv.Itoa(index)+" | Sort-Object IPAddress | "+
			"ForEach-Object { \"$($_.IPAddress) $($_.PrefixOrigin) $($_.AddressState)\" }) -join ', '")
	}
	t.Log(state())
	address := netip.MustParsePrefix("10.59.87.220/24")
	addresses := join.NewAddresses()
	// The network of a cloud machine answers for every address, as some routers do. TestTheServiceOnThisComputer tries the
	// other side, that a computer which has the address is found.
	checks := func() string {
		return powershell(t, "(Get-NetIPInterface -AddressFamily IPv4 -InterfaceIndex "+strconv.Itoa(index)+").DadTransmits")
	}
	often := checks()
	require.NoError(t, addresses.Add(*adapter, address))
	assert.Equal(t, often, checks(), "Windows checks other addresses as before")
	defer addresses.Remove(*adapter, address)
	assert.False(t, addresses.Lost(*adapter, address))
	check := func(when string) {
		now := state()
		t.Log(when, now)
		assert.Contains(t, now, "Enabled", when)
		assert.Contains(t, now, "Dhcp Preferred", when)
		assert.Contains(t, now, "10.59.87.220 Manual Preferred", when)
		assert.Subset(t, addressesOf(t, adapter), before, when)
	}
	check("beside it:")
	do(t, "ipconfig", "/renew", adapter.Name)
	check("after a renewal:")
	// Only until the computer starts again: the stored settings know nothing of it.
	assert.Empty(t, powershell(t, "Get-NetIPAddress -PolicyStore PersistentStore -ErrorAction SilentlyContinue | "+
		"Where-Object IPAddress -eq '10.59.87.220' | ForEach-Object IPAddress"))
	require.NoError(t, addresses.Remove(*adapter, address))
	require.NoError(t, addresses.Remove(*adapter, address), "taking off what is not there is no error")
	assert.Equal(t, before, addressesOf(t, adapter))
}

// TestTheServiceOnThisComputer goes the whole way with the real programs: the program is put on, asks, is let in, takes its
// address, survives being ended by force, and is taken off. The field is the simulated one, at a second address of the
// adapter that Docker's containers are on.
func TestTheServiceOnThisComputer(t *testing.T) {
	onlyThrownAway(t)
	start := func() (container string, address netip.Addr) {
		container = do(t, "docker", "run", "-d", "mcr.microsoft.com/windows/nanoserver:ltsc2025", "ping", "-t", "127.0.0.1")
		container = container[strings.LastIndex(container, "\n")+1:]
		t.Cleanup(func() { _ = exec.Command("docker", "rm", "-f", container).Run() })
		return container, netip.MustParseAddr(do(t, "docker", "inspect", "-f",
			"{{range .NetworkSettings.Networks}}{{.IPAddress}}{{end}}", container))
	}
	container, taken := start()
	gateway := do(t, "docker", "inspect", "-f", "{{range .NetworkSettings.Networks}}{{.Gateway}}{{end}}", container)
	var adapter *net.Interface
	var own netip.Prefix
	all, err := net.Interfaces()
	require.NoError(t, err)
	for _, one := range all {
		for _, address := range addressesOf(t, &one) {
			if prefix := netip.MustParsePrefix(address); prefix.Addr().String() == gateway {
				adapter, own = &one, prefix
			}
		}
	}
	require.NotNil(t, adapter)
	addresses := join.NewAddresses()
	// The computer that has an address is found, also one that has only just come up: Windows' own check misses one of those
	// now and then. Each container is asked for as soon as it answers.
	for try := range 5 {
		if try > 0 {
			container, taken = start()
		}
		has := netip.PrefixFrom(taken, own.Bits())
		var said string
		require.Eventually(t, func() bool {
			_ = exec.Command("ping", "-n", "1", "-w", "500", taken.String()).Run()
			said = powershell(t, "(Get-NetNeighbor -InterfaceIndex "+strconv.Itoa(adapter.Index)+" -IPAddress "+
				taken.String()+" -ErrorAction SilentlyContinue).State; exit 0")
			return said == "Reachable"
		}, 30*time.Second, 300*time.Millisecond, "the container answers")
		began := time.Now()
		err = addresses.Add(*adapter, has)
		t.Logf("%s: %v after %v", has, err, time.Since(began).Round(10*time.Millisecond))
		if !assert.ErrorIs(t, err, join.ErrTaken) {
			inside, _ := exec.Command("docker", "exec", container, "ipconfig", "/all").CombinedOutput()
			t.Log(said, string(inside))
			_ = addresses.Remove(*adapter, has)
		}
	}
	assert.Equal(t, []string{own.String()}, addressesOf(t, adapter))

	bytesOf := own.Masked().Addr().As4()
	bytesOf[3] = 251
	field := netip.PrefixFrom(netip.AddrFrom4(bytesOf), own.Bits())
	require.NoError(t, addresses.Add(*adapter, field))
	t.Cleanup(func() { _ = addresses.Remove(*adapter, field) })
	require.NoError(t, addresses.Add(*adapter, field), "one that is there already stays")
	before := addressesOf(t, adapter)

	folder := t.TempDir()
	joinProgram, fieldProgram := filepath.Join(folder, "galaxia-join.exe"), filepath.Join(folder, "galaxia-field.exe")
	do(t, "go", "build", "-ldflags", "-H=windowsgui", "-o", joinProgram, ".")
	do(t, "go", "build", "-o", fieldProgram, "../galaxia-field")
	profile := fieldctl.DefaultProfile()
	profile.SetPath(filepath.Join(folder, "galaxia-field.yaml"))
	profile.RobotRadio.TeamNumber = 5987
	require.NoError(t, profile.Save())
	app := exec.Command(fieldProgram, "-simulate", "-no-window", "-profile", profile.Path())
	require.NoError(t, app.Start())
	t.Cleanup(func() { _ = app.Process.Kill(); _ = app.Wait() })

	ask := func(url string, body, answer any) error {
		var response *http.Response
		var err error
		if body == nil {
			response, err = http.Get(url)
		} else {
			data, _ := json.Marshal(body)
			response, err = http.Post(url, "application/json", bytes.NewReader(data))
		}
		if err != nil {
			return err
		}
		defer response.Body.Close()
		if answer == nil {
			return nil
		}
		return json.NewDecoder(response.Body).Decode(answer)
	}
	stands := func() (status join.Status) {
		_ = ask("http://"+join.PageAddress+"/api/status", nil, &status)
		return status
	}
	eventually := func(what string, check func() bool) {
		t.Helper()
		if !assert.Eventually(t, check, time.Minute, 300*time.Millisecond, what) {
			t.Fatalf("%+v", stands())
		}
	}
	program := func(arguments ...string) {
		t.Helper()
		command := exec.Command(joinProgram, arguments...)
		command.Env = append(os.Environ(), "GALAXIA_QUIET=1")
		output, err := command.CombinedOutput()
		require.NoError(t, err, "%s", output)
	}
	t.Cleanup(func() {
		command := exec.Command(joinProgram, "remove")
		command.Env = append(os.Environ(), "GALAXIA_QUIET=1")
		_ = command.Run()
	})
	program("add", "-field", net.JoinHostPort(field.Addr().String(), "8770"))
	assert.Contains(t, do(t, "sc.exe", "qc", serviceName), "AUTO_START")
	for _, path := range []string{dataFolder(), filepath.Join(dataFolder(), "join.json")} {
		access := do(t, "icacls", path)
		assert.NotContains(t, access, "Users", "only the system and administrators read its key: %s", access)
		assert.Contains(t, access, "SYSTEM")
	}
	assert.NotContains(t, do(t, "icacls", programPath()), "Users:(I)(F)")
	assert.FileExists(t, shortcutPath())

	var waiting fieldctl.WaitingComputer
	name, _ := os.Hostname()
	eventually("the computer asks", func() bool {
		var view fieldctl.RobotComputers
		_ = ask("http://localhost:8770/api/robot-computers", nil, &view)
		for _, waiting = range view.Waiting {
			if strings.EqualFold(waiting.Name, name) {
				return true
			}
		}
		return false
	})
	assert.Equal(t, before, addressesOf(t, adapter))
	require.NoError(t, ask("http://localhost:8770/api/robot-computers/"+waiting.Key,
		fieldctl.ComputerAnswer{LetIn: true, Code: waiting.Code, Wants: waiting.Wants}, nil))
	eventually("it is let in", func() bool { return stands().State == join.In })
	assert.Equal(t, waiting.Code, stands().Code)
	require.NoError(t, ask("http://"+join.PageAddress+"/api/confirm", map[string][]byte{"key": stands().Key}, nil))
	eventually("it takes its address", func() bool { return stands().Address != "" })
	given := stands().Address + "/24"
	assert.Contains(t, addressesOf(t, adapter), given)
	assert.Len(t, addressesOf(t, adapter), len(before)+1)

	// Stopped, it leaves nothing; ended by force, Windows starts it again and it goes on.
	do(t, "sc.exe", "stop", serviceName)
	eventually("it gives the address back", func() bool { return slices.Equal(before, addressesOf(t, adapter)) })
	eventually("it starts again", func() bool { return exec.Command("sc.exe", "start", serviceName).Run() == nil })
	eventually("it goes on", func() bool { return stands().Address+"/24" == given })
	endByForce(t)
	eventually("it is started again", func() bool { return stands().Address+"/24" == given })

	// Taking it off, also right after it was ended by force, without the field.
	_ = app.Process.Kill()
	do(t, "sc.exe", "failure", serviceName, "reset=", "0", "actions=", "")
	endByForce(t)
	assert.Contains(t, addressesOf(t, adapter), given, "it had no time to give it back")
	program("remove")
	assert.Equal(t, before, addressesOf(t, adapter))
	assert.NoDirExists(t, dataFolder())
	assert.NoDirExists(t, filepath.Dir(programPath()))
	assert.NoFileExists(t, shortcutPath())
	assert.Error(t, exec.Command("sc.exe", "query", serviceName).Run())

	// And from its own page, where the service takes itself off.
	program("add", "-field", net.JoinHostPort(field.Addr().String(), "8770"))
	eventually("it runs again", func() bool { return stands().Name != "" })
	require.NoError(t, ask("http://"+join.PageAddress+"/api/leave", map[string]bool{}, nil))
	eventually("nothing of it is left", func() bool {
		_, data := os.Stat(dataFolder())
		return stands().Name == "" && os.IsNotExist(data) && !installed() &&
			exec.Command("sc.exe", "query", serviceName).Run() != nil
	})
	assert.Equal(t, before, addressesOf(t, adapter))
}
