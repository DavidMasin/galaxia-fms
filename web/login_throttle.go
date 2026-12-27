// A brake on guessing passwords: an address that fails to log in too often has to wait, and so does everybody
// guessing at one account from many addresses.

package web

import (
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
)

const (
	// How many failed logins one address may make within loginFailureWindow before it has to wait.
	loginFailureLimit = 10
	// How far back failed logins count, and so how long a blocked address waits.
	loginFailureWindow = time.Minute
	// How many failed logins an account takes from anywhere within accountFailureWindow before each further try has
	// to wait: a second, then two, four and so on up to accountMaxWait. It is never locked for good, or somebody could
	// keep an admin out on purpose.
	accountFailureLimit  = 20
	accountFailureWindow = 15 * time.Minute
	accountMaxWait       = 30 * time.Second
	// A failure is forgotten once it is past both windows.
	loginFailureMemory = accountFailureWindow
)

// loginThrottle remembers the recent failed logins of each address and each account. Its zero value is ready to use.
type loginThrottle struct {
	mu       sync.Mutex
	failures map[string][]time.Time
	// The addresses each account has logged in from, which do not wait for what others got wrong.
	known map[string]map[string]bool
}

func accountKey(username string) string {
	// Unknown names count too: a name that did not would show that there is no such account.
	name := strings.ToLower(username)
	if len(name) > 40 {
		name = name[:40]
	}
	return "account " + name
}

// recent drops the failures under a key that are older than the window, and returns the rest.
func (throttle *loginThrottle) recent(key string, now time.Time, window time.Duration) []time.Time {
	failures := throttle.failures[key]
	keep := 0
	for _, at := range failures {
		if now.Sub(at) < window {
			failures[keep] = at
			keep++
		}
	}
	failures = failures[:keep]
	if keep == 0 {
		// Addresses that stopped trying are forgotten, so the map does not grow with every visitor.
		delete(throttle.failures, key)
	} else {
		throttle.failures[key] = failures
	}
	return failures
}

// blocked reports whether the address has failed too often lately to try again now.
func (throttle *loginThrottle) blocked(address string, now time.Time) bool {
	throttle.mu.Lock()
	defer throttle.mu.Unlock()
	return len(throttle.recent(address, now, loginFailureWindow)) >= loginFailureLimit
}

// accountBlocked reports whether a try at the account from the address has to wait, because of what was tried from
// anywhere. An address the account has logged in from before does not wait, nor does the field's own computer.
func (throttle *loginThrottle) accountBlocked(username, address string, now time.Time) bool {
	throttle.mu.Lock()
	defer throttle.mu.Unlock()
	key := accountKey(username)
	if isLoopback(address) || throttle.known[key][address] {
		return false
	}
	failures := throttle.recent(key, now, accountFailureWindow)
	over := len(failures) - accountFailureLimit
	if over < 0 {
		return false
	}
	wait := accountMaxWait
	if over < 5 {
		wait = min(wait, time.Second<<over)
	}
	return now.Sub(failures[len(failures)-1]) < wait
}

// failed records a failed login from the address, at the account unless it is empty.
func (throttle *loginThrottle) failed(address, username string, now time.Time) {
	throttle.mu.Lock()
	defer throttle.mu.Unlock()
	if throttle.failures == nil {
		throttle.failures = make(map[string][]time.Time)
	}
	throttle.failures[address] = append(throttle.recent(address, now, loginFailureWindow), now)
	if username != "" {
		key := accountKey(username)
		throttle.failures[key] = append(throttle.recent(key, now, accountFailureWindow), now)
	}
	if len(throttle.failures) > 1000 {
		// Somebody is trying many names. What is old goes; it would otherwise stay until its name was tried again.
		for key := range throttle.failures {
			throttle.recent(key, now, loginFailureMemory)
		}
	}
}

// succeeded forgets the address's failures, and remembers it for the account: whoever is there knows a password.
func (throttle *loginThrottle) succeeded(address, username string) {
	throttle.mu.Lock()
	defer throttle.mu.Unlock()
	delete(throttle.failures, address)
	if username == "" {
		return
	}
	key := accountKey(username)
	if throttle.known == nil {
		throttle.known = make(map[string]map[string]bool)
	}
	if throttle.known[key] == nil || len(throttle.known[key]) > 100 {
		throttle.known[key] = make(map[string]bool)
	}
	throttle.known[key][address] = true
}

// clientAddress is the address a request came from, without its port. Headers that claim another address are not
// believed: anyone can send them.
func clientAddress(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}
