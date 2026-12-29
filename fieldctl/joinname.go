// The short name of the page for a new computer: http://join.local instead of http://10.0.100.5:8770/join.
//
// Two things make it work. The name is answered on every network of this computer by multicast DNS, which phones and
// computers ask for names that end in .local, and by this computer's DNS where the Wi-Fi router hands that out (dns.go).
// And port 80 of the field address has a small door, which sends whoever comes to the page and does nothing else. While
// the sign-in page is on (access.go), that page has port 80 and sends them on itself.
//
// Any computer on the network can answer for a name, so the name is for people's fingers and the address is what is shown
// beside it. Not galaxia.local: a computer that is called Galaxia in Windows answers to that.

package fieldctl

import (
	"context"
	"errors"
	"github.com/DavidMasin/galaxia-fms/discovery"
	"log"
	"net"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	// JoinName is for typing. JoinPlainName is for what does not ask the network for a .local name.
	JoinName      = "join.local"
	JoinPlainName = "join.internal"
)

// IsJoinName says whether a request's host is one of the short names.
func IsJoinName(host string) bool {
	if name, _, err := net.SplitHostPort(host); err == nil {
		host = name
	}
	return slices.Contains([]string{JoinName, JoinPlainName}, strings.ToLower(strings.TrimSuffix(host, ".")))
}

type shortName struct {
	mutex sync.Mutex
	open  bool
	// The ports of the door; the tests have their own.
	port, secure int
}

func (name *shortName) answers() bool {
	name.mutex.Lock()
	defer name.mutex.Unlock()
	return name.open
}

func (name *shortName) set(open bool) {
	name.mutex.Lock()
	defer name.mutex.Unlock()
	name.open = open
}

// localName is the address of a name that this computer's DNS answers itself, or "".
func (controller *Controller) localName(name string) string {
	if IsJoinName(name) && controller.shortName.answers() {
		own, _, _ := controller.Profile.fieldAddressing()
		return own
	}
	return controller.Access.localName(name)
}

// JoinDoor sends whoever comes to the page for a new computer, by the field's address, so that what the page says of itself
// is that address. Nothing else is behind it, in no mode of the field.
func (controller *Controller) JoinDoor() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		own, _, _ := controller.Profile.fieldAddressing()
		if r.Method != http.MethodGet && r.Method != http.MethodHead || !IsJoinName(r.Host) && !sameHost(r.Host, own) ||
			r.URL.Path != "/" && r.URL.Path != "/join" && r.URL.Path != "/join/sign" {
			http.NotFound(w, r)
			return
		}
		path := "/join"
		if r.URL.Path == "/join/sign" {
			path = r.URL.Path
		}
		w.Header().Set("Cache-Control", "no-store")
		http.Redirect(w, r, "http://"+net.JoinHostPort(own, strconv.Itoa(FieldAppPort))+path, http.StatusFound)
	})
}

func sameHost(host, own string) bool {
	if name, _, err := net.SplitHostPort(host); err == nil {
		host = name
	}
	return host == own
}

// runShortName keeps the name and the door, while this app has the program for a new computer.
func (controller *Controller) runShortName(ctx context.Context) {
	name := &controller.shortName
	if len(controller.joins.programs) == 0 {
		return // There is no page to send anybody to.
	}
	go (&discovery.Service{Host: strings.TrimSuffix(JoinName, ".local"), Type: "_galaxia-join._tcp", Port: FieldAppPort,
		Describe: func() (string, []string) { return "Galaxia Field", nil }}).Announce(ctx)
	server := &http.Server{Handler: controller.JoinDoor(), ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout: 10 * time.Second, IdleTimeout: 10 * time.Second, MaxHeaderBytes: 16 << 10}
	var door, secure net.Listener
	var said string
	closeDoor := func() {
		for _, listener := range []net.Listener{door, secure} {
			if listener != nil {
				_ = listener.Close()
			}
		}
		door, secure = nil, nil
	}
	defer closeDoor()
	for {
		own, _, _ := controller.Profile.fieldAddressing()
		wanted := net.JoinHostPort(own, strconv.Itoa(name.port))
		signIn := controller.Access.settings().On
		if door != nil && (signIn || door.Addr().String() != wanted || !hasAddress(own)) {
			closeDoor()
		}
		if door == nil && !signIn && own != "" {
			listener, err := net.Listen("tcp4", wanted)
			if err == nil {
				door = listener
				if err = controller.Hardware.OpenJoinFirewall(ctx); err != nil {
					err = errors.New("the firewall was not opened for it: " + err.Error())
				}
				go func() { _ = server.Serve(listener) }()
				// A browser may try the secure port first. Turned away at once, it does not wait.
				if secure, _ = net.Listen("tcp4", net.JoinHostPort(own, strconv.Itoa(name.secure))); secure != nil {
					go refuseAll(secure)
				}
			}
			if err != nil && err.Error() != said {
				said = err.Error()
				log.Printf("http://%s: %v", JoinName, err)
			}
		}
		name.set(door != nil || signIn && controller.Access.serving())
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Second):
		}
	}
}
