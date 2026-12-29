package join

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"syscall"
)

// How a check came out.
const (
	CheckOk   = "ok"
	CheckWarn = "warn" // Something is missing, and code can still be put on the robot.
	CheckBad  = "bad"
)

// Check is one thing between this computer and the robot, tried a moment ago: what is so, and what to do about it.
type Check struct {
	// way, robot, code, program, page or restart.
	Id    string `json:"id"`
	State string `json:"state"`
	Words string `json:"words"`
	Fix   string `json:"fix"`
}

const (
	deployPort    = 22   // Where robot code goes to: SSH.
	dashboardPort = 5810 // NetworkTables, which the robot's program answers.
	pagePort      = 80
)

// tried is what this computer saw of the robot.
type tried struct {
	deploy, dashboard, page bool
	// It says that nothing listens there, so it is on and lets this computer through.
	refused bool
	// The robot, or its radio, answers a ping. Only asked when no port answers.
	ping, radio bool
	// The address this computer sends from when it sends to the robot.
	from string
}

// tryRobot opens the robot's ports, as the programmer's tools will.
func (computer *Computer) tryRobot(ctx context.Context, team int) tried {
	var saw tried
	var mutex sync.Mutex
	var done sync.WaitGroup
	robot := RobotAddress(team)
	for port, result := range map[int]*bool{deployPort: &saw.deploy, dashboardPort: &saw.dashboard, pagePort: &saw.page} {
		done.Go(func() {
			err := computer.Dial(ctx, net.JoinHostPort(robot, strconv.Itoa(port)))
			mutex.Lock()
			defer mutex.Unlock()
			*result = err == nil
			saw.refused = saw.refused || saidNo(err)
		})
	}
	done.Wait()
	if saw.deploy {
		return saw
	}
	saw.from = computer.sendsFrom(robot)
	if !saw.dashboard && !saw.page && !saw.refused {
		done.Go(func() { saw.ping = computer.Ping(ctx, robot) })
		done.Go(func() { saw.radio = computer.Ping(ctx, radioAddress(team)) })
		done.Wait()
	}
	return saw
}

// saidNo says whether the other computer answered that nothing listens on the port.
func saidNo(err error) bool {
	const windowsRefused = syscall.Errno(10061) // WSAECONNREFUSED, which Go's own word for it is not.
	var errno syscall.Errno
	return errors.As(err, &errno) && (errno == syscall.ECONNREFUSED || runtime.GOOS == "windows" && errno == windowsRefused)
}

// checks puts what was seen into words, for a computer that has an address on the robot's network.
func checks(status Status, saw tried) []Check {
	robot := RobotAddress(status.Team)
	if saw.deploy {
		list := []Check{{Id: "robot", State: CheckOk, Words: "The robot answers at " + robot + "."},
			{Id: "code", State: CheckOk, Words: "It takes code from this computer."}}
		if saw.dashboard {
			list = append(list, Check{Id: "program", State: CheckOk, Words: "A robot program is running."})
		} else {
			list = append(list, Check{Id: "program", State: CheckWarn, Words: "No robot program is running on it yet.",
				Fix: "Deploy one. After that, or after a restart, it takes up to a minute."})
		}
		if saw.page {
			list = append(list, Check{Id: "page", State: CheckOk, Words: "Its own page opens at http://" + robot + "."})
		}
		return list
	}
	if saw.from != "" && saw.from != status.Address {
		return []Check{{Id: "way", State: CheckBad,
			Words: "This computer sends what is for the robot another way, from " + saw.from + ".",
			Fix:   "Switch a VPN off, and unplug other cables and networks. Then this looks again by itself."}}
	}
	switch {
	case saw.dashboard || saw.page || saw.refused:
		// It lets this computer through, so the robot's list is not what holds it back.
		return []Check{{Id: "robot", State: CheckOk, Words: "The robot answers at " + robot + "."},
			{Id: "code", State: CheckBad, Words: "It does not answer where code goes to (SSH, port 22).",
				Fix: "Restart the robot, and wait a minute."}}
	case saw.ping:
		check := Check{Id: "code", State: CheckBad, Words: "It lets nothing else through from this computer.",
			Fix: "If the robot was just switched on, wait a minute. Otherwise ask whoever runs the field to look at who can " +
				"reach the robot, in Galaxia Field on the Network tab."}
		if status.List == ListWaiting {
			check.Fix = "The field is still putting this computer on the robot's list, which it does outside a match. Wait " +
				"a minute. If this stays, ask whoever runs the field to look at who can reach the robot, in Galaxia Field on " +
				"the Network tab."
		}
		return []Check{{Id: "robot", State: CheckOk, Words: "The robot is on, at " + robot + "."}, check}
	case saw.radio:
		return []Check{{Id: "robot", State: CheckBad, Words: "The robot's radio answers, but the robot does not.",
			Fix: "If it was just switched on, wait a minute. Otherwise look at the cable between its radio and its controller."}}
	}
	return []Check{{Id: "robot", State: CheckBad, Words: "Neither the robot nor its radio answers.",
		Fix: "Switch the robot on. Its radio needs a minute or two to join the field's. If it is on, ask whoever runs the " +
			"field whether the field's radio sees it."}}
}

// leftOver is what this program changed on the computer and could not put back.
func (computer *Computer) leftOver() []Check {
	if addresses, ok := computer.addresses.(interface{ LeftOff() bool }); !ok || !addresses.LeftOff() {
		return nil
	}
	return []Check{{Id: "restart", State: CheckWarn, Words: "Windows does not look for computers with the same address now.",
		Fix: "Galaxia Join had to switch that off for a moment, and Windows did not switch it on again. Restart this computer " +
			"when nobody needs it."}}
}

// RobotAddress is where a team's robot is.
func RobotAddress(team int) string { return fmt.Sprintf("10.%d.%d.2", team/100, team%100) }

// radioAddress is where the robot's radio is.
func radioAddress(team int) string { return fmt.Sprintf("10.%d.%d.1", team/100, team%100) }

func dialRobot(ctx context.Context, address string) error {
	connection, err := (&net.Dialer{Timeout: robotTimeout}).DialContext(ctx, "tcp4", address)
	if err == nil {
		connection.Close()
	}
	return err
}

// sendsFrom is the address that this computer would send from to another one, by its routes. Nothing is sent.
func sendsFrom(address string) string {
	connection, err := net.Dial("udp4", net.JoinHostPort(address, "9"))
	if err != nil {
		return ""
	}
	defer connection.Close()
	from, _ := netip.ParseAddrPort(connection.LocalAddr().String())
	return from.Addr().String()
}

// ping asks another computer whether it is there, with the system's own command. Where there is none, nobody answers.
func ping(ctx context.Context, address string) bool {
	ctx, cancel := context.WithTimeout(ctx, 2*robotTimeout)
	defer cancel()
	arguments := map[string][]string{"windows": {"-n", "1", "-w", "1000"}, "darwin": {"-c", "1", "-W", "1000"}}[runtime.GOOS]
	if arguments == nil {
		arguments = []string{"-c", "1", "-W", "1"}
	}
	command := exec.CommandContext(ctx, "ping", append(arguments, address)...)
	hideWindow(command)
	output, err := command.Output()
	// Windows' ping is content with a router that says the computer is not there. Only a real answer has a TTL, in every
	// language of Windows.
	return err == nil && strings.Contains(strings.ToLower(string(output)), "ttl=")
}
