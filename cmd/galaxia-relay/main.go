// galaxia-relay runs on the field computer and lets the robot reach Tailscale through this computer's Wi-Fi, for
// driving the robot from home (mock-systemcore/README.md) when the network behind the field's router does not let
// Tailscale through. It passes on nothing else: only a robot may ask, and only for Tailscale's servers.
package main

import (
	"bufio"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/netip"
	"os"
	"strings"
	"time"
)

const listenPort = 8790

// The robots' addresses on the field network, as mock-systemcore/sbin/galaxia-sc-internet gives them out.
var (
	fieldNetwork = netip.MustParsePrefix("10.0.100.0/24")
	firstRobot   = netip.MustParseAddr("10.0.100.80")
	lastRobot    = netip.MustParseAddr("10.0.100.98")
)

type relay struct {
	robot func(netip.Addr) bool
	// The end of the server names that may be reached.
	allowed string
	dial    func(target string) (net.Conn, error)
}

func isRobot(address netip.Addr) bool {
	address = address.Unmap()
	return address.Compare(firstRobot) >= 0 && address.Compare(lastRobot) <= 0
}

func (relay *relay) allows(target string) bool {
	host, port, err := net.SplitHostPort(target)
	return err == nil && port == "443" && strings.HasSuffix(strings.ToLower(host), relay.allowed)
}

func (relay *relay) serve(listener net.Listener) error {
	for {
		connection, err := listener.Accept()
		if err != nil {
			return err
		}
		go relay.handle(connection)
	}
}

// Answers one "CONNECT server:443", the way programs ask an HTTPS proxy, and then passes the bytes on both ways.
func (relay *relay) handle(robot net.Conn) {
	defer robot.Close()
	source, err := netip.ParseAddrPort(robot.RemoteAddr().String())
	if err != nil || !relay.robot(source.Addr()) {
		return
	}
	_ = robot.SetDeadline(time.Now().Add(10 * time.Second))
	reader := bufio.NewReader(robot)
	request, err := http.ReadRequest(reader)
	if err != nil {
		return
	}
	if request.Method != http.MethodConnect || !relay.allows(request.Host) {
		log.Printf("Refused %s %s: only Tailscale is passed on", request.Method, request.Host)
		_, _ = io.WriteString(robot, "HTTP/1.1 403 Forbidden\r\nContent-Length: 0\r\nConnection: close\r\n\r\n")
		return
	}
	server, err := relay.dial(request.Host)
	if err != nil {
		log.Printf("%s could not be reached: %v", request.Host, err)
		_, _ = io.WriteString(robot, "HTTP/1.1 502 Bad Gateway\r\nContent-Length: 0\r\nConnection: close\r\n\r\n")
		return
	}
	defer server.Close()
	_ = robot.SetDeadline(time.Time{})
	if _, err = io.WriteString(robot, "HTTP/1.1 200 Connection established\r\n\r\n"); err != nil {
		return
	}
	log.Printf("Robot %s connected to %s", source.Addr().Unmap(), request.Host)
	done := make(chan struct{}, 2)
	pass := func(to io.Writer, from io.Reader) {
		_, _ = io.Copy(to, from)
		done <- struct{}{}
	}
	go pass(server, reader)
	go pass(robot, server)
	// Either side closing ends it: a robot switched off must not leave a connection behind.
	<-done
}

// A way out of this computer: one of its addresses and the adapter that has it.
type wayOut struct {
	address netip.Addr
	adapter net.Interface
}

func (way wayOut) dial(target string) (net.Conn, error) {
	dialer := net.Dialer{
		Timeout:   8 * time.Second,
		LocalAddr: net.TCPAddrFromAddrPort(netip.AddrPortFrom(way.address, 0)),
		// The field app sends this computer's own internet through the field's router. This stays on the adapter.
		Control: stayOnAdapter(way.adapter.Index),
	}
	return dialer.Dial("tcp4", target)
}

// Splits this computer's addresses into the one on the field network and the possible ways out.
func addresses() (field netip.Addr, ways []wayOut) {
	adapters, _ := net.Interfaces()
	for _, adapter := range adapters {
		if adapter.Flags&net.FlagUp == 0 || adapter.Flags&net.FlagLoopback != 0 {
			continue
		}
		found, _ := adapter.Addrs()
		var here []netip.Addr
		onField := false
		for _, entry := range found {
			prefix, err := netip.ParsePrefix(entry.String())
			if err != nil || !prefix.Addr().Is4() || prefix.Addr().IsLinkLocalUnicast() {
				continue
			}
			if fieldNetwork.Contains(prefix.Addr()) {
				field, onField = prefix.Addr(), true
			}
			here = append(here, prefix.Addr())
		}
		// The field's adapter also has addresses for the radio. None of them is a way out.
		if !onField {
			for _, address := range here {
				ways = append(ways, wayOut{address, adapter})
			}
		}
	}
	return field, ways
}

// Finds the adapter that really gets through to Tailscale. A block can let the connection open and then stay
// silent, so it asks for a page.
func findWayOut(ways []wayOut, page string) (wayOut, error) {
	for _, way := range ways {
		transport := &http.Transport{
			Dial: func(_, target string) (net.Conn, error) { return way.dial(target) }, DisableKeepAlives: true,
		}
		client := http.Client{Timeout: 10 * time.Second, Transport: transport}
		response, err := client.Get(page)
		if err == nil {
			response.Body.Close()
			if response.StatusCode == http.StatusOK {
				return way, nil
			}
			err = errors.New(response.Status)
		}
		fmt.Printf("  %s (%s) does not get through: %v\n", way.adapter.Name, way.address, err)
	}
	return wayOut{}, errors.New("no adapter of this computer gets through to Tailscale. Is its Wi-Fi connected?")
}

func run() error {
	allowed := flag.String("allow", ".tailscale.com", "end of the server names the robot may reach")
	page := flag.String("page", "https://controlplane.tailscale.com/key?v=100", "page that shows Tailscale answers")
	flag.Parse()

	fmt.Println("Galaxia relay: lets the robot reach Tailscale through this computer's Wi-Fi.")
	field, ways := addresses()
	if !field.IsValid() {
		return errors.New("this computer has no 10.0.100.x address: run it on the field computer, with the field connected")
	}
	fmt.Println("Looking for the way out...")
	way, err := findWayOut(ways, *page)
	if err != nil {
		return err
	}
	if err = openFirewall(); err != nil {
		fmt.Printf("The Windows firewall was not opened (%v): the robot may not get through.\n", err)
	}
	listener, err := net.Listen("tcp4", netip.AddrPortFrom(field, listenPort).String())
	if err != nil {
		return fmt.Errorf("%w (is it already running?)", err)
	}
	fmt.Printf("\nREADY, through %s (%s).\nKeep this window open while somebody drives from home. "+
		"Closing it cuts them off.\n\n", way.adapter.Name, way.address)
	return (&relay{robot: isRobot, allowed: *allowed, dial: way.dial}).serve(listener)
}

func main() {
	if err := run(); err != nil {
		fmt.Printf("\nIt is not running: %v\n\nPress Enter to close.\n", err)
		_, _ = bufio.NewReader(os.Stdin).ReadString('\n')
		os.Exit(1)
	}
}
