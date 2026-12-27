package fieldctl

import (
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/crypto/ssh"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestRobotDeviceNames(t *testing.T) {
	for text, name := range map[string]string{"David's laptop": "Davids-laptop", " Hub light ": "Hub-light",
		"$(reboot); x": "reboot-x", "-rf": "rf", "דוד": "", "Computer 10.0.100.30": "Computer-10.0.100.30"} {
		assert.Equal(t, name, robotDeviceNameFrom(text), text)
	}
	assert.Len(t, robotDeviceNameFrom(strings.Repeat("a", 60)), 40)
}

func TestChoosingWhoReachesTheRobot(t *testing.T) {
	controller, hardware := simulatedController(t, "normal")
	ask := func(request RobotAccessRequest) *RobotAccessView {
		view, err := controller.RobotAccess(t.Context(), request)
		require.NoError(t, err)
		return view
	}
	fails := func(request RobotAccessRequest, message string) {
		_, err := controller.RobotAccess(t.Context(), request)
		assert.ErrorContains(t, err, message)
	}
	controller.Profile.RobotRadio.TeamNumber = 0
	assert.Equal(t, "team", ask(RobotAccessRequest{}).State)
	controller.Profile.RobotRadio.TeamNumber = 5987
	assert.Equal(t, "prepare", ask(RobotAccessRequest{}).State)

	controller.RefreshNetwork(t.Context())
	view := ask(RobotAccessRequest{Action: "prepare"})
	assert.Equal(t, "ready", view.State)
	assert.False(t, view.On)
	var nearby []string
	for _, device := range view.Nearby {
		nearby = append(nearby, device.Mac)
	}
	assert.Contains(t, nearby, "b8:af:67:00:00:12")
	assert.NotContains(t, nearby, "00:e0:4c:68:00:05", "this computer is added by itself")
	assert.NotContains(t, nearby, "50:c7:bf:aa:00:09", "nor is the Wi-Fi router a device that drives")

	fails(RobotAccessRequest{Action: "add", Name: "דוד", Mac: "b8:af:67:00:00:12"}, "English letters")
	fails(RobotAccessRequest{Action: "add", Name: "laptop", Mac: "b8:af; reboot"}, "MAC address")
	fails(RobotAccessRequest{Action: "remove", Name: "x; reboot"}, "not on the list")
	view = ask(RobotAccessRequest{Action: "add", Name: "Drive laptop", Mac: "B8-AF-67-00-00-12"})
	require.Len(t, view.Devices, 1)
	assert.Equal(t, "Drive-laptop", view.Devices[0].Name)
	assert.Equal(t, "10.0.100.20", view.Devices[0].Ip)

	view = ask(RobotAccessRequest{Action: "add", Name: "Drive laptop", Mac: "8c:16:45:00:00:14"})
	assert.Equal(t, "Drive-laptop-2", view.Devices[1].Name)
	ask(RobotAccessRequest{Action: "remove", Name: "Drive-laptop-2"})

	// Radios that put their own MAC address on everything would make one device of them all.
	hardware.robot.seenAs = "02:00:00:00:00:99"
	assert.Contains(t, ask(RobotAccessRequest{}).Blocked, "radios hide")
	fails(RobotAccessRequest{Action: "on"}, "radios hide")
	hardware.robot.seenAs = ""

	view = ask(RobotAccessRequest{Action: "on"})
	assert.True(t, view.On)
	require.Len(t, view.Devices, 2)
	assert.Equal(t, fieldPcName, view.Devices[1].Name)
	assert.True(t, view.Devices[1].This)
	fails(RobotAccessRequest{Action: "remove", Name: fieldPcName}, "stays on the list")
	assert.Len(t, ask(RobotAccessRequest{Action: "remove", Name: "Drive-laptop"}).Devices, 1)
	assert.False(t, ask(RobotAccessRequest{Action: "off"}).On)

	hardware.radioMode = "fms"
	assert.Equal(t, "unreachable", ask(RobotAccessRequest{}).State)
	fails(RobotAccessRequest{Action: "on"}, "does not answer")
}

// The radios' own addresses on the team's network, and the robot's, are not devices to let in.
func TestTheRadiosAreNotNearbyDevices(t *testing.T) {
	controller, _ := simulatedController(t, "normal")
	view := &RobotAccessView{Team: 5987}
	controller.fillRobotAccess(t.Context(), view, robotReport{near: []Neighbor{{Ip: "10.59.87.1", Mac: "02:00:00:00:00:01"},
		{Ip: "10.0.100.82", Mac: "02:00:00:00:00:02"}, {Ip: "10.59.87.4", Mac: "02:00:00:00:00:04"},
		{Ip: "10.59.87.20", Mac: "02:00:00:00:00:20"}}})
	var ips []string
	for _, device := range view.Nearby {
		ips = append(ips, device.Ip)
	}
	assert.Contains(t, ips, "10.59.87.20")
	assert.NotContains(t, ips, "10.59.87.1")
	assert.NotContains(t, ips, "10.59.87.4")
	assert.NotContains(t, ips, "10.0.100.82")
}

// robotOverSsh is an SSH server that runs what it is sent in bash, with the kit's folders under root. While shut, it
// takes no new connections.
func robotOverSsh(t *testing.T, root string, shut *atomic.Bool) string {
	_, private, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)
	signer, err := ssh.NewSignerFromKey(private)
	require.NoError(t, err)
	config := &ssh.ServerConfig{PasswordCallback: func(meta ssh.ConnMetadata, password []byte) (*ssh.Permissions, error) {
		if meta.User() != "systemcore" || string(password) != "systemcore" {
			return nil, errors.New("wrong password")
		}
		return nil, nil
	}}
	config.AddHostKey(signer)
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { listener.Close() })
	run := func(channel ssh.Channel, line string) {
		line = strings.NewReplacer("/usr/local/sbin", root, "/etc/systemd/system", root).Replace(line)
		command := exec.Command("bash", "-c", line)
		command.Env = append(os.Environ(), "PATH="+root+"/bin:"+os.Getenv("PATH"), "SSH_CLIENT=10.0.100.5 5000 22",
			"GALAXIA_SC_CONF="+root+"/conf", "GALAXIA_SC_ACCESS_LIST="+root+"/list", "STATE="+root+"/applied")
		stdin, _ := command.StdinPipe()
		go func() {
			buffer := make([]byte, 4096)
			for {
				n, err := channel.Read(buffer)
				_, _ = stdin.Write(buffer[:n])
				if err != nil {
					stdin.Close()
					return
				}
			}
		}()
		command.Stdout, command.Stderr = channel, channel.Stderr()
		status := struct{ Status uint32 }{}
		if err := command.Run(); err != nil {
			status.Status = 1
		}
		_, _ = channel.SendRequest("exit-status", false, ssh.Marshal(status))
		channel.Close()
	}
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			if shut.Load() {
				if _, err := os.Stat(root + "/applied"); err == nil {
					conn.Close()
					continue
				}
			}
			go func() {
				_, channels, requests, err := ssh.NewServerConn(conn, config)
				if err != nil {
					return
				}
				go ssh.DiscardRequests(requests)
				for offered := range channels {
					channel, requests, _ := offered.Accept()
					go func() {
						for request := range requests {
							_ = request.Reply(request.Type == "exec", nil)
							if request.Type == "exec" {
								go run(channel, string(request.Payload[4:]))
							}
						}
					}()
				}
			}()
		}
	}()
	return listener.Addr().String()
}

// The real script, over real SSH, with stand-ins for the firewall and the network.
func TestRobotAccessOverSsh(t *testing.T) {
	if os.Getuid() != 0 {
		t.Skip("the list is only changed by root")
	}
	root := t.TempDir()
	stand := func(name, script string) {
		require.NoError(t, os.MkdirAll(root+"/bin", 0o755))
		require.NoError(t, os.WriteFile(filepath.Join(root, "bin", name), []byte("#!/bin/bash\n"+script), 0o755))
	}
	stand("sudo", `shift; exec "$@"`)
	stand("systemctl", "exit 0")
	stand("ip", `echo "10.0.100.5 lladdr 02:00:00:00:00:05 REACHABLE"; echo "10.59.87.20 lladdr 02:00:00:00:00:20 STALE"`)
	firewall := `case "$*" in
  *" -D "*) exit 1 ;;
  *" -S "*) [ -e "$STATE" ] ;;
  *" -X "*) rm -f "$STATE" ;;
  *" -N "*) touch "$STATE" ;;
esac`
	stand("iptables", firewall)
	stand("ip6tables", firewall)
	require.NoError(t, os.WriteFile(root+"/conf", []byte("ACCESS=off\n"), 0o644))
	var shut atomic.Bool
	address := robotOverSsh(t, root, &shut)

	hardware := &RealHardware{}
	_, _, err := hardware.Robot(t.Context(), []string{address}, RobotLogin{Password: "other"})
	assert.ErrorIs(t, err, ErrRobotLogin)
	_, _, err = hardware.Robot(t.Context(), []string{address}, RobotLogin{HostKey: "ssh-ed25519 AAAA"})
	assert.ErrorIs(t, err, ErrRobotHostKey)
	_, _, err = hardware.Robot(t.Context(), []string{address}, RobotLogin{HostKey: "ssh-rsa AAAA"})
	assert.ErrorIs(t, err, ErrRobotHostKey)
	// The first address does not answer, as in FMS mode.
	shell, login, err := hardware.Robot(t.Context(), []string{"127.0.0.1:1", address}, RobotLogin{})
	require.NoError(t, err)
	defer shell.Close()
	assert.True(t, strings.HasPrefix(login.HostKey, "ssh-ed25519 "))

	prepared, err := robotPrepared(shell)
	require.NoError(t, err)
	assert.False(t, prepared)
	require.NoError(t, prepareRobot(shell))
	prepared, err = robotPrepared(shell)
	require.NoError(t, err)
	assert.True(t, prepared)

	report, err := readRobotReport(shell)
	require.NoError(t, err)
	assert.Equal(t, robotReport{you: "02:00:00:00:00:05", near: []Neighbor{
		{Ip: "10.0.100.5", Mac: "02:00:00:00:00:05"}, {Ip: "10.59.87.20", Mac: "02:00:00:00:00:20"}}}, report)

	controller, _ := simulatedController(t, "normal")
	connect := func() (RobotShell, error) {
		shell, _, err := hardware.Robot(t.Context(), []string{address}, login)
		return shell, err
	}
	controller.Hardware = ownMacHardware{Hardware: controller.Hardware, mac: "02:00:00:00:00:05"}
	change := func(request RobotAccessRequest) error {
		report, err = readRobotReport(shell)
		require.NoError(t, err)
		_, err = controller.changeRobotAccess(shell, connect, report, request)
		return err
	}
	require.NoError(t, change(RobotAccessRequest{Action: "add", Name: "Laptop", Mac: "02:00:00:00:00:20"}))
	assert.ErrorContains(t, change(RobotAccessRequest{Action: "add", Name: "Laptop", Mac: "02:00:00:00:00:20"}),
		"already on the list, as Laptop")

	// Locked out: the robot goes back to letting everybody in.
	shut.Store(true)
	assert.ErrorContains(t, change(RobotAccessRequest{Action: "on"}), "could not get back in")
	assert.Eventually(t, func() bool {
		_, err := os.Stat(root + "/applied")
		return os.IsNotExist(err)
	}, 5*time.Second, 20*time.Millisecond)
	conf, _ := os.ReadFile(root + "/conf")
	assert.Equal(t, "ACCESS=off\n", string(conf))

	shut.Store(false)
	require.NoError(t, change(RobotAccessRequest{Action: "on"}))
	report, err = readRobotReport(shell)
	require.NoError(t, err)
	assert.True(t, report.on && report.applied)
	assert.Equal(t, []RobotDevice{{Name: "Laptop", Mac: "02:00:00:00:00:20"},
		{Name: fieldPcName, Mac: "02:00:00:00:00:05"}}, report.devices)
	require.NoError(t, change(RobotAccessRequest{Action: "on"}), "on again is nothing to do")
	require.NoError(t, change(RobotAccessRequest{Action: "off"}))
	assert.NoFileExists(t, root+"/applied")
}

// ownMacHardware is the simulated field with another MAC address for this computer.
type ownMacHardware struct {
	Hardware
	mac string
}

func (hardware ownMacHardware) OwnMacs() []string { return []string{hardware.mac} }
