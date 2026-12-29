// The computers of the evening on a network (evening.go). Each is a network namespace with an address and an adapter
// of its own, on one bridge that passes everything on, as the field's switch does. Linux has these, and needs root for
// them.

package main

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// fieldAddress is the field computer's, which the programs look for the field at.
const fieldAddress = "10.0.100.5"

// computer is one of them. A nil one is the computer that the rehearsal runs on.
type computer struct {
	name, ip, mac string
	folder        string // Where its user's files are.
	client        *http.Client
}

func (c *computer) address() string {
	if c == nil {
		return "127.0.0.1"
	}
	return c.ip
}

// fms is where the computer finds the FMS.
func (c *computer) fms() string {
	if c == nil {
		return "127.0.0.1"
	}
	return fieldAddress
}

func (c *computer) dial(ctx context.Context, network, address string) (net.Conn, error) {
	dialer := net.Dialer{Timeout: 5 * time.Second}
	var connection net.Conn
	err := c.inside(func() (err error) {
		connection, err = dialer.DialContext(ctx, network, address)
		return err
	})
	return connection, err
}

// opens says whether the computer can open a TCP port of another.
func (c *computer) opens(address string) error {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	connection, err := c.dial(ctx, "tcp4", address)
	if err == nil {
		connection.Close()
	}
	return err
}

// listen takes connections on every address of the computer, until the computer is gone.
func (c *computer) listen(port int, serve func(net.Listener)) error {
	return c.inside(func() error {
		listener, err := net.Listen("tcp4", fmt.Sprintf(":%d", port))
		if err == nil {
			go serve(listener)
		}
		return err
	})
}

// wiring is the bridge and what is plugged into it.
type wiring struct {
	folder string
	added  []string // Its namespaces.
}

const switchName = "gxr-switch"

func ip(arguments ...string) error {
	if output, err := exec.Command("ip", arguments...).CombinedOutput(); err != nil {
		return fmt.Errorf("ip %s: %v: %s", strings.Join(arguments, " "), err, output)
	}
	return nil
}

func newWiring(folder string) (*wiring, error) {
	n := &wiring{folder: folder}
	if err := n.namespace(switchName); err != nil {
		return nil, err
	}
	for _, line := range []string{"link add br0 type bridge", "link set br0 up"} {
		if err := ip(append([]string{"-n", switchName}, strings.Fields(line)...)...); err != nil {
			n.close()
			return nil, err
		}
	}
	return n, nil
}

func (n *wiring) namespace(name string) error {
	if err := ip("netns", "add", name); err != nil {
		return err
	}
	n.added = append(n.added, name)
	return nil
}

// add plugs a computer in. It reaches the teams' networks and the field's own, whichever it is on. On the real
// field the FMS's router stands between those.
func (n *wiring) add(name string, last byte, addresses ...string) (*computer, error) {
	inside := "gxr-" + name
	c := &computer{
		name: inside, ip: addresses[0], mac: fmt.Sprintf("02:00:00:00:01:%02x", last), folder: filepath.Join(n.folder, name),
	}
	c.client = &http.Client{
		Timeout: 10 * time.Second, Transport: &http.Transport{DialContext: c.dial},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	if err := os.MkdirAll(c.folder, 0o755); err != nil {
		return nil, err
	}
	if err := n.namespace(inside); err != nil {
		return nil, err
	}
	// A new namespace can take over "pass traffic between networks" from the machine it is made on (a runner with
	// Docker has it on). No computer of the field passes traffic, and the field app refuses to reach the robot on one
	// that does, so each starts with it off.
	_ = exec.Command("ip", "netns", "exec", inside, "sysctl", "-q", "-w", "net.ipv4.ip_forward=0").Run()
	lines := []string{
		"link add " + inside + " type veth peer name eth0 address " + c.mac + " netns " + inside,
		"link set " + inside + " netns " + switchName,
		"-n " + switchName + " link set " + inside + " master br0 up",
		"-n " + inside + " link set lo up",
		"-n " + inside + " link set eth0 up",
	}
	for _, address := range addresses {
		lines = append(lines, "-n "+inside+" addr add "+address+"/24 dev eth0")
	}
	lines = append(lines, "-n "+inside+" route add 10.99.0.0/16 dev eth0")
	if !strings.HasPrefix(c.ip, "10.0.100.") {
		lines = append(lines, "-n "+inside+" route add 10.0.100.0/24 dev eth0")
	}
	for _, line := range lines {
		if err := ip(strings.Fields(line)...); err != nil {
			return nil, err
		}
	}
	return c, nil
}

func (n *wiring) close() {
	for _, name := range n.added {
		_ = ip("netns", "del", name)
	}
}

// command is a program on the computer, with the folders of a user of its own.
func (c *computer) command(binary string, arguments ...string) *exec.Cmd {
	command := exec.Command("ip", append([]string{"netns", "exec", c.name, binary}, arguments...)...)
	command.Dir = c.folder
	command.Env = append(os.Environ(),
		"HOME="+c.folder, "XDG_CONFIG_HOME="+filepath.Join(c.folder, "config"),
		"XDG_CACHE_HOME="+filepath.Join(c.folder, "cache"), "HTTP_PROXY=", "HTTPS_PROXY=", "http_proxy=", "https_proxy=")
	return command
}

func (c *computer) start(binary string, arguments ...string) (*program, error) {
	started := &program{output: new(logBuffer)}
	return started, started.run(c.command(binary, arguments...))
}
