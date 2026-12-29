//go:build linux || darwin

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
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"
)

// TestTheServiceOnThisComputer goes the whole way on a real Mac or Linux with the real programs: the program is put on, asks,
// is let in, takes its address, survives being ended by force, and is taken off, once from its page and once from the
// terminal. The field is the simulated one, at a second address of the same adapter.
func TestTheServiceOnThisComputer(t *testing.T) {
	if os.Getenv("GALAXIA_JOIN_TEST") == "" {
		t.Skip("changes this computer and needs root; set GALAXIA_JOIN_TEST=1 on one that is thrown away")
	}
	do := func(name string, arguments ...string) string {
		t.Helper()
		output, err := exec.Command(name, arguments...).CombinedOutput()
		require.NoError(t, err, "%s %v: %s", name, arguments, output)
		return string(output)
	}
	adapter := "gjservice"
	if runtime.GOOS == "darwin" {
		adapter = "feth72"
		do("ifconfig", adapter, "create")
		t.Cleanup(func() { _ = exec.Command("ifconfig", adapter, "destroy").Run() })
		do("ifconfig", "feth73", "create")
		t.Cleanup(func() { _ = exec.Command("ifconfig", "feth73", "destroy").Run() })
		do("ifconfig", adapter, "peer", "feth73")
		do("ifconfig", "feth73", "up")
		do("ifconfig", adapter, "inet", "10.0.100.30/24", "up")
		// A second address of one network has a mask of its own there; with the network's the Mac has no way to it.
		do("ifconfig", adapter, "inet", "10.0.100.5/32", "alias")
	} else {
		do("ip", "link", "add", adapter, "type", "veth", "peer", "name", "gjpeer")
		t.Cleanup(func() { _ = exec.Command("ip", "link", "del", adapter).Run() })
		do("ip", "link", "set", "gjpeer", "up")
		do("ip", "address", "add", "10.0.100.30/24", "dev", adapter)
		do("ip", "address", "add", "10.0.100.5/24", "dev", adapter)
		do("ip", "link", "set", adapter, "up")
	}
	addresses := func() []string {
		found := []string{}
		one, err := net.InterfaceByName(adapter)
		require.NoError(t, err)
		all, err := one.Addrs()
		require.NoError(t, err)
		for _, address := range all {
			if strings.Contains(address.String(), ".") {
				found = append(found, address.String())
			}
		}
		slices.Sort(found)
		return found
	}
	before := addresses()

	folder := t.TempDir()
	joinProgram, fieldProgram := filepath.Join(folder, "galaxia-join"), filepath.Join(folder, "galaxia-field")
	do("go", "build", "-o", joinProgram, ".")
	do("go", "build", "-o", fieldProgram, "../galaxia-field")
	profile := fieldctl.DefaultProfile()
	profile.SetPath(filepath.Join(folder, "galaxia-field.yaml"))
	profile.RobotRadio.TeamNumber = 5987
	require.NoError(t, profile.Save())
	app := exec.Command(fieldProgram, "-simulate", "-no-window", "-profile", profile.Path())
	said, err := os.Create(filepath.Join(folder, "field.txt"))
	require.NoError(t, err)
	defer said.Close()
	app.Stdout, app.Stderr = said, said
	require.NoError(t, app.Start())
	t.Cleanup(func() { _ = app.Process.Kill(); _ = app.Wait() })

	client := &http.Client{Timeout: 25 * time.Second, Transport: &http.Transport{Proxy: nil}}
	ask := func(url string, body, answer any) error {
		var response *http.Response
		var err error
		if body == nil {
			response, err = client.Get(url)
		} else {
			data, _ := json.Marshal(body)
			response, err = client.Post(url, "application/json", bytes.NewReader(data))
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
		_ = ask(page+"api/status", nil, &status)
		return status
	}
	eventually := func(what string, check func() bool) {
		t.Helper()
		if !assert.Eventually(t, check, 40*time.Second, 300*time.Millisecond, what) {
			if runtime.GOOS == "linux" {
				output, _ := exec.Command("journalctl", "-u", unitNameForTest, "--no-pager", "-n", "40").CombinedOutput()
				t.Logf("%s", output)
			} else {
				output, _ := os.ReadFile("/Library/Logs/galaxia-join.log")
				t.Logf("%s", output)
			}
			output, _ := os.ReadFile(said.Name())
			t.Logf("The field app: %s", output)
			t.Logf("From here: %v", ask("http://10.0.100.5:8770/api/join", nil, nil))
			if runtime.GOOS == "darwin" {
				output, _ = exec.Command("route", "-n", "get", "10.0.100.5").CombinedOutput()
				t.Logf("%s", output)
			}
			t.Fatalf("%+v", stands())
		}
	}
	program := func(arguments ...string) {
		t.Helper()
		t.Logf("%v: %s", arguments, do(joinProgram, arguments...))
	}
	t.Cleanup(func() { _ = exec.Command(joinProgram, "remove").Run() })
	gone := func() {
		t.Helper()
		eventually("everything is as it was", func() bool { return slices.Equal(before, addresses()) && !pageAnswers() })
		eventually("nothing of it is left", func() bool {
			_, program := os.Stat(programPath())
			_, data := os.Stat(dataFolder())
			return os.IsNotExist(program) && os.IsNotExist(data) && !serviceThereForTest()
		})
	}
	letIn := func() {
		t.Helper()
		program("add")
		info, err := os.Stat(dataFolder())
		require.NoError(t, err)
		assert.Equal(t, os.FileMode(0o700), info.Mode().Perm(), "only root reads its key")
		var waiting fieldctl.WaitingComputer
		eventually("the computer asks", func() bool {
			var view fieldctl.RobotComputers
			_ = ask("http://localhost:8770/api/robot-computers", nil, &view)
			for _, waiting = range view.Waiting {
				if waiting.Code == stands().Code {
					return true
				}
			}
			return false
		})
		assert.Equal(t, before, addresses())
		require.NoError(t, ask("http://localhost:8770/api/robot-computers/"+waiting.Key,
			fieldctl.ComputerAnswer{LetIn: true, Code: waiting.Code, Wants: waiting.Wants}, nil))
		eventually("it is let in", func() bool { return stands().State == join.In })
		require.NoError(t, ask(page+"api/confirm", map[string][]byte{"key": stands().Key}, nil))
		eventually("it takes its address", func() bool { return stands().Address != "" })
		assert.Contains(t, addresses(), stands().Address+"/24")
		assert.Len(t, addresses(), len(before)+1)
		require.NotEmpty(t, stands().Checks)
		assert.Contains(t, stands().Checks[0].Words, "Neither the robot nor its radio", "there is no robot here")
	}

	letIn()
	given := stands().Address
	// Ended by force, the system starts it again and it goes on.
	do("pkill", "-KILL", "-f", programPath()+" run")
	eventually("it is started again", func() bool { return stands().Address == given })
	// Leaving at its page.
	require.NoError(t, ask(page+"api/leave", map[string]bool{}, nil))
	gone()
	var view fieldctl.RobotComputers
	require.NoError(t, ask("http://localhost:8770/api/robot-computers", nil, &view))
	assert.Empty(t, view.Computers, "the field has forgotten it")

	// And in the terminal, right after it was ended by force, without the field.
	letIn()
	_ = app.Process.Kill()
	program("remove")
	gone()
}
