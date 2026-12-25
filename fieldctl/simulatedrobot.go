// The pretend robot, for choosing who can reach it in the simulated field: it answers the commands robotaccess.go
// sends, as mock-systemcore/sbin/galaxia-sc-access does.

package fieldctl

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
)

type simulatedRobot struct {
	prepared, on bool
	devices      []RobotDevice
	// For the tests: the MAC address the robot sees this computer with, when not its own.
	seenAs string
}

type simulatedRobotShell struct {
	sim *SimulatedHardware
}

func (sim *SimulatedHardware) Robot(ctx context.Context, addresses []string, login RobotLogin) (RobotShell,
	RobotLogin, error) {
	time.Sleep(sim.wait(300 * time.Millisecond))
	sim.mutex.Lock()
	defer sim.mutex.Unlock()
	if sim.radioMode != "normal" {
		return nil, login, errors.New("the field is not in normal mode")
	}
	return &simulatedRobotShell{sim: sim}, login, nil
}

func (shell *simulatedRobotShell) Close() {}

func (shell *simulatedRobotShell) Run(command, input string) (string, error) {
	shell.sim.mutex.Lock()
	defer shell.sim.mutex.Unlock()
	robot := &shell.sim.robot
	if strings.HasPrefix(command, "sha256sum") {
		if !robot.prepared {
			return "", nil
		}
		script, service, err := robotAccessFiles()
		return fmt.Sprintf("%x\n%x\n", sha256.Sum256(script), sha256.Sum256(service)), err
	}
	if strings.Contains(command, "systemctl enable") {
		robot.prepared = true
	}
	_, rest, found := strings.Cut(command, "-n "+robotAccessCommand+" ")
	if !found {
		return "", nil
	}
	arguments := strings.Fields(rest)
	named := func(name string) func(RobotDevice) bool {
		return func(device RobotDevice) bool { return device.Name == name }
	}
	switch arguments[0] {
	case "report":
		state := map[bool][2]string{true: {"on", "yes"}, false: {"off", "no"}}[robot.on]
		you := robot.seenAs
		if you == "" {
			you = shell.sim.OwnMacs()[0]
		}
		report := fmt.Sprintf("access %s\napplied %s\nyou %s\n", state[0], state[1], you)
		for _, device := range robot.devices {
			report += fmt.Sprintf("device %s %s\n", device.Mac, device.Name)
		}
		for _, thing := range simulatedThings {
			if thing.ip != "" {
				report += fmt.Sprintf("near %s %s\n", thing.mac, thing.ip)
			}
		}
		return report, nil
	case "add":
		if slices.ContainsFunc(robot.devices, named(arguments[1])) {
			return "", fmt.Errorf("there is already a device called %s", arguments[1])
		}
		robot.devices = append(robot.devices, RobotDevice{Name: arguments[1], Mac: arguments[2]})
	case "remove":
		robot.devices = slices.DeleteFunc(robot.devices, named(arguments[1]))
	case "off":
		robot.on = false
	}
	return "", nil
}

func (shell *simulatedRobotShell) Trial(command, prompt string, prove func() error, answer string) (string, error) {
	if err := prove(); err != nil {
		return "", err
	}
	shell.sim.mutex.Lock()
	defer shell.sim.mutex.Unlock()
	shell.sim.robot.on = true
	return "", nil
}
