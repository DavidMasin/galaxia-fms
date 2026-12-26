// The way to the robot for a device on the field network.
//
// In normal mode the robot is on the field's one network with an address of its own, 10.TE.AM.2, which a device with
// a 10.0.100.x address does not reach. This app passes connections on: it accepts one, looks up who has signed in on
// the device it comes from, and opens a connection of its own to the robot. There are two doors:
//   - The robot's address on the field network (10.0.100.6), for a program or browser that is given an address.
//   - A robot key, for one that insists on 10.TE.AM.2: a WireGuard tunnel to this app; see robottunnel.go.
//
// It is a relay in this program and never routing or NAT in Windows, which would join the networks this computer is
// in, the teams' among them, and go on doing so in FMS mode. Only TCP to a short list of ports passes, so nobody can
// drive through it: the Driver Station's packets (UDP 1110) and its connections (1740, and the SystemCore's system
// server on 6810) do not.
//
// It is open in normal mode only, never during a mode change or a match. That is checked for each new connection, and
// twice a second for those that are open. A driver station has its own address on the robot's network and never comes
// through here.

package fieldctl

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	robotWebPort = 80
	robotSshPort = 22
	// Connections at once, from one device and altogether.
	maxRobotConnectionsEach = 64
	maxRobotConnections     = 512
	// The field was last looked at longer ago than this: its mode is not known.
	robotModeAge = 20 * time.Second
)

// robotPorts is what may be reached on the robot: SSH (with a permission of its own), web pages, camera streams,
// Phoenix diagnostics, NetworkTables and the ports teams use for their own (5800 to 5810).
var robotPorts = func() []int {
	ports := []int{robotSshPort, robotWebPort, 443, 554, 1250, 1735}
	for port := 1180; port <= 1190; port++ {
		ports = append(ports, port)
	}
	for port := 5800; port <= 5810; port++ {
		ports = append(ports, port)
	}
	return ports
}()

func robotPortList() string {
	texts := make([]string, len(robotPorts))
	for i, port := range robotPorts {
		texts[i] = strconv.Itoa(port)
	}
	return strings.Join(texts, ",")
}

func robotAddress(team, host int) string {
	return fmt.Sprintf("10.%d.%d.%d", team/100, team%100, host)
}

// robotConnection is one connection passed on.
type robotConnection struct {
	client string // The device's address on the field network.
	person string
	// The account, for whose robot key it is.
	username string
	port     int
	host     int
	// The robot key it came with, or "".
	key           string
	started       time.Time
	device, robot net.Conn
}

func (connection *robotConnection) close() {
	_ = connection.device.Close()
	if connection.robot != nil {
		_ = connection.robot.Close()
	}
}

type robotRelay struct {
	access *LoginAccess
	mutex  sync.Mutex
	// The addresses this app added, and the listeners on the robot's address on the field network.
	open        bool
	listeners   []net.Listener
	added       []string
	connections map[*robotConnection]struct{}
	// Ports another program has, and why the way could not be opened.
	busy    []int
	problem string
	keys    robotKeys
	tunnel  *robotTunnel
	// Opens the connection to the robot; the tests replace it.
	dial func(ctx context.Context, address string) (net.Conn, error)
	// Keeps opening and closing apart; closing gives up an opening under way.
	doorMutex  sync.Mutex
	cancelOpen context.CancelFunc
}

func newRobotRelay(access *LoginAccess) *robotRelay {
	relay := &robotRelay{access: access, connections: map[*robotConnection]struct{}{}}
	relay.dial = relay.dialRobot
	relay.keys.load(access.controller.statePath + ".robot-keys")
	return relay
}

// gate says for which team the way to the robot may be open now, or why it may not.
func (relay *robotRelay) gate() (int, error) {
	controller := relay.access.controller
	settings := relay.access.settings()
	if !settings.On || !settings.Robot {
		return 0, errors.New("the way to the robot is switched off")
	}
	controller.mutex.Lock()
	modeId, checked, match := controller.state.Mode, controller.state.Checked, controller.matchRunning
	changing := controller.state.Change != nil && controller.state.Change.State == "running"
	controller.mutex.Unlock()
	mode := controller.Profile.Modes[modeId]
	team := controller.Profile.RobotRadio.TeamNumber
	switch {
	case changing:
		return 0, errors.New("the field is changing mode")
	case mode == nil || time.Since(checked) > robotModeAge:
		return 0, errors.New("the field's mode is not known, because its radio does not answer")
	case mode.Radio.TeamAccessPoint == nil || mode.Fms == "start":
		return 0, errors.New("the robot can be reached this way in normal mode only")
	case match:
		return 0, errors.New("a match is running")
	case team <= 0:
		return 0, errors.New("the team number is not set on the Radio tab")
	case controller.Hardware.Forwarding():
		return 0, errors.New("Windows is set to pass traffic between this computer's networks (IPEnableRouter), " +
			"which would join them; set it to 0 and restart the computer")
	}
	return team, nil
}

// check says who the device at address is, if it may reach a port of a thing on the robot's network.
func (relay *robotRelay) check(address string, port, host int) (*accessPass, error) {
	return relay.checkPass(address, port, host, true)
}

func (relay *robotRelay) checkPass(address string, port, host int, strict bool) (*accessPass, error) {
	team, err := relay.gate()
	if err != nil {
		return nil, err
	}
	if !slices.Contains(robotPorts, port) || host != 2 && !slices.Contains(relay.access.settings().MoreHosts, host) {
		return nil, errors.New("only the robot's own pages and dashboards can be reached")
	}
	pass := relay.access.pass(address, strict)
	switch {
	case pass == nil || pass.wifiOnly:
		return nil, errors.New("sign in first")
	case !pass.may(permRobot):
		return nil, errors.New("your account may not reach the robot; ask an admin of this field")
	case pass.team != 0 && pass.team != team:
		return nil, fmt.Errorf("your account is for team %d's robot, and the field has team %d's", pass.team, team)
	case port == robotSshPort && !pass.may(permRobotCode):
		return nil, errors.New("your account may not put code on the robot; ask an admin of this field")
	case strict && time.Since(pass.seen) > robotIdleLimit && pass.token == "":
		// Galaxia reported this one, and nothing has been heard from the device since.
		return nil, errors.New("the device has been quiet for a while; open Galaxia on it again")
	}
	return pass, nil
}

// keep opens or closes the way to the robot as the field stands now, and ends what may not stay.
func (relay *robotRelay) keep(ctx context.Context) {
	team, err := relay.gate()
	if err != nil {
		relay.shut(ctx, err.Error())
		return
	}
	relay.openDoor(ctx, team)
	relay.sweep()
}

func (relay *robotRelay) openDoor(ctx context.Context, team int) {
	relay.doorMutex.Lock()
	defer relay.doorMutex.Unlock()
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	relay.mutex.Lock()
	relay.cancelOpen = cancel
	relay.mutex.Unlock()
	controller := relay.access.controller
	settings := relay.access.settings()
	adapter := controller.Profile.Adapter
	door, own := settings.robotDoor(), robotAddress(team, settings.ownHost())
	have, _ := controller.Hardware.AdapterAddresses(adapter)
	has := func(ip string) bool {
		return slices.ContainsFunc(have, func(address string) bool { return strings.HasPrefix(address, ip+"/") })
	}
	relay.mutex.Lock()
	open := relay.open
	relay.mutex.Unlock()
	if open && has(door) && has(own) {
		return
	}
	if open {
		// The team or an address changed, or a cable came out: start over.
		relay.closeDoor(ctx)
	}
	for _, ip := range []string{door, own} {
		if has(ip) {
			continue
		}
		if err := controller.Hardware.SetExtraAddress(ctx, adapter, ip, true); err != nil {
			relay.setProblem("The way to the robot cannot open: this computer did not take the address " + ip + " (" +
				err.Error() + ").")
			return
		}
	}
	relay.mutex.Lock()
	relay.added = []string{door, own}
	relay.mutex.Unlock()
	waitForAddress(ctx, door)
	// The mode may have changed while Windows took the addresses.
	if _, err := relay.gate(); err != nil {
		relay.closeDoor(ctx)
		return
	}
	var listeners []net.Listener
	var busy []int
	for _, port := range robotPorts {
		listener, err := net.Listen("tcp4", net.JoinHostPort(door, strconv.Itoa(port)))
		if err != nil {
			busy = append(busy, port)
			continue
		}
		listeners = append(listeners, listener)
		go relay.serve(listener, port)
	}
	relay.mutex.Lock()
	relay.listeners, relay.busy, relay.open, relay.problem = listeners, busy, true, ""
	if len(listeners) == 0 {
		relay.problem = "The robot's address on the field network, " + door + ", could not be opened: another device or " +
			"program may have it."
	}
	relay.mutex.Unlock()
	fieldAddress, _, _ := controller.Profile.fieldAddressing()
	tunnel, err := startRobotTunnel(relay, fieldAddress)
	if err != nil {
		relay.setProblem("Robot keys do not work: " + err.Error() + ".")
	}
	relay.mutex.Lock()
	relay.tunnel = tunnel
	relay.mutex.Unlock()
	log.Printf("Access: the way to team %d's robot is open at %s", team, door)
}

// waitForAddress waits until an address this computer just took can be used: Windows first makes sure for a few seconds
// that no other device has it.
func waitForAddress(ctx context.Context, ip string) {
	for attempt := 0; attempt < 40 && ctx.Err() == nil; attempt++ {
		if listener, err := net.Listen("tcp4", net.JoinHostPort(ip, "0")); err == nil {
			_ = listener.Close()
			return
		}
		time.Sleep(200 * time.Millisecond)
	}
}

func (relay *robotRelay) setProblem(problem string) {
	relay.mutex.Lock()
	defer relay.mutex.Unlock()
	relay.problem = problem
}

// shut closes the way to the robot: no new connections, the open ones ended, this computer's extra addresses gone. A
// field app that ended without tidying up left them, so they are looked for even when the way was never opened.
func (relay *robotRelay) shut(ctx context.Context, why string) {
	// The connections go first: opening may still be waiting on Windows.
	relay.endConnections(func(*robotConnection) bool { return true }, why)
	relay.mutex.Lock()
	if relay.cancelOpen != nil {
		relay.cancelOpen()
	}
	relay.mutex.Unlock()
	relay.doorMutex.Lock()
	defer relay.doorMutex.Unlock()
	relay.closeDoor(ctx)
	relay.endConnections(func(*robotConnection) bool { return true }, why)
}

func (relay *robotRelay) closeDoor(ctx context.Context) {
	relay.mutex.Lock()
	wasOpen := relay.open
	listeners, tunnel, remove := relay.listeners, relay.tunnel, relay.added
	relay.open, relay.listeners, relay.tunnel, relay.busy, relay.problem = false, nil, nil, nil, ""
	relay.mutex.Unlock()
	for _, listener := range listeners {
		_ = listener.Close()
	}
	if tunnel != nil {
		tunnel.close()
	}
	controller := relay.access.controller
	settings := relay.access.settings()
	if team := controller.Profile.RobotRadio.TeamNumber; settings.On && team > 0 {
		remove = append(slices.Clone(remove), settings.robotDoor(), robotAddress(team, settings.ownHost()))
	}
	have, _ := controller.Hardware.AdapterAddresses(controller.Profile.Adapter)
	var left []string
	for _, address := range have {
		ip, _, _ := strings.Cut(address, "/")
		if !slices.Contains(remove, ip) {
			continue
		}
		// Not with the change's own context, which a cancel ends: the address has to go in any case.
		removeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
		if err := controller.Hardware.SetExtraAddress(removeCtx, controller.Profile.Adapter, ip, false); err != nil {
			left = append(left, ip)
			log.Printf("Access: could not take the address %s off again: %v", ip, err)
		}
		cancel()
	}
	relay.mutex.Lock()
	relay.added = left
	if len(left) > 0 {
		relay.problem = "This computer still has the address " + strings.Join(left, " and ") + ", which it needs only for " +
			"the way to the robot. Restart it before a match."
	}
	relay.mutex.Unlock()
	if wasOpen {
		log.Printf("Access: the way to the robot is closed")
	}
}

func (relay *robotRelay) serve(listener net.Listener, port int) {
	for {
		conn, err := listener.Accept()
		if err != nil {
			if errors.Is(err, net.ErrClosed) {
				return
			}
			time.Sleep(50 * time.Millisecond)
			continue
		}
		client, _, _ := net.SplitHostPort(conn.RemoteAddr().String())
		go relay.pass(conn, client, port, 2, "")
	}
}

// pass passes one connection on, if its device may.
func (relay *robotRelay) pass(device net.Conn, client string, port, host int, key string) {
	defer device.Close()
	pass, err := relay.check(client, port, host)
	if err != nil {
		return
	}
	connection := &robotConnection{client: client, person: pass.person(), username: pass.username, port: port, host: host,
		key: key, started: time.Now(), device: device}
	if !relay.add(connection) {
		return
	}
	defer relay.remove(connection)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	robot, err := relay.dial(ctx, net.JoinHostPort(robotAddress(relay.access.controller.Profile.RobotRadio.TeamNumber,
		host), strconv.Itoa(port)))
	if err != nil {
		return
	}
	relay.mutex.Lock()
	_, still := relay.connections[connection]
	connection.robot = robot
	relay.mutex.Unlock()
	// It may have been ended while the robot was being reached.
	if _, err = relay.checkPass(client, port, host, false); !still || err != nil {
		_ = robot.Close()
		return
	}
	relay.access.touch(client)
	log.Printf("Access: %s (%s) reached the robot, port %d", connection.person, client, port)
	done := make(chan struct{}, 2)
	copyOne := func(to, from net.Conn) {
		_, _ = io.Copy(to, from)
		if half, ok := to.(interface{ CloseWrite() error }); ok {
			_ = half.CloseWrite()
		} else {
			_ = to.Close()
		}
		done <- struct{}{}
	}
	go copyOne(robot, device)
	go copyOne(device, robot)
	<-done
	// The other half gets a while to finish, then both go.
	select {
	case <-done:
	case <-time.After(time.Minute):
	}
	_ = robot.Close()
	relay.access.touch(client)
	log.Printf("Access: %s (%s) left the robot, port %d, after %s", connection.person, client, port,
		time.Since(connection.started).Round(time.Second))
}

func (relay *robotRelay) add(connection *robotConnection) bool {
	relay.mutex.Lock()
	defer relay.mutex.Unlock()
	mine := 0
	for other := range relay.connections {
		if other.client == connection.client {
			mine++
		}
	}
	if mine >= maxRobotConnectionsEach || len(relay.connections) >= maxRobotConnections {
		return false
	}
	relay.connections[connection] = struct{}{}
	return true
}

func (relay *robotRelay) remove(connection *robotConnection) {
	relay.mutex.Lock()
	defer relay.mutex.Unlock()
	delete(relay.connections, connection)
}

// sweep ends the connections whose device may no longer reach the robot.
func (relay *robotRelay) sweep() {
	relay.endConnections(func(connection *robotConnection) bool {
		if connection.key != "" && !relay.keys.owned(connection.key, connection.username) {
			return true
		}
		_, err := relay.checkPass(connection.client, connection.port, connection.host, false)
		return err != nil
	}, "it is not allowed any more")
}

func (relay *robotRelay) endConnections(which func(*robotConnection) bool, why string) {
	relay.mutex.Lock()
	connections := make([]*robotConnection, 0, len(relay.connections))
	for connection := range relay.connections {
		connections = append(connections, connection)
	}
	relay.mutex.Unlock()
	for _, connection := range connections {
		if !which(connection) {
			continue
		}
		relay.mutex.Lock()
		delete(relay.connections, connection)
		connection.close()
		relay.mutex.Unlock()
		log.Printf("Access: ended the connection of %s (%s) to the robot, port %d: %s", connection.person,
			connection.client, connection.port, why)
	}
}

// counts is how many connections each device has open.
func (relay *robotRelay) counts() map[string]int {
	relay.mutex.Lock()
	defer relay.mutex.Unlock()
	counts := map[string]int{}
	for connection := range relay.connections {
		counts[connection.client]++
	}
	return counts
}

func (relay *robotRelay) problems() []string {
	relay.mutex.Lock()
	defer relay.mutex.Unlock()
	problems := []string{relay.problem}
	if relay.open && len(relay.listeners) > 0 && len(relay.busy) > 0 {
		problems = append(problems, fmt.Sprintf("Another program on this computer has port %s, so the robot's is not "+
			"reachable at its field address. A robot key still reaches it.", PortList(relay.busy)))
	}
	return problems
}

// dialRobot connects from this computer's address on the robot's network, so that it never goes by way of a router.
func (relay *robotRelay) dialRobot(ctx context.Context, address string) (net.Conn, error) {
	own := robotAddress(relay.access.controller.Profile.RobotRadio.TeamNumber, relay.access.settings().ownHost())
	dialer := net.Dialer{LocalAddr: &net.TCPAddr{IP: net.ParseIP(own)}, KeepAlive: 15 * time.Second}
	return dialer.DialContext(ctx, "tcp4", address)
}
