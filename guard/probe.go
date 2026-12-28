package guard

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"slices"
	"strconv"
	"sync"
	"syscall"
	"time"
)

// Test is a try that a person at the field asked for: can this computer open the one with these addresses now?
type Test struct {
	Id        string   `json:"id"`
	Addresses []string `json:"addresses"`
}

// Tested is what came of a Test.
type Tested struct {
	Id      string   `json:"id"`
	Answers []Answer `json:"answers"`
}

// Answer is a port that said something. One that says nothing is left out.
type Answer struct {
	Port int `json:"port"`
	// Something runs there. Otherwise the computer said that nothing does, which no firewall stopped.
	Open bool `json:"open"`
}

// ProbePorts are what a test tries: another guard, shared folders, remote desktop, SSH, web pages and VNC. They are
// fixed here, so that nobody can use the guards to look through all of a network's ports.
var ProbePorts = []int{TryPort, 445, 3389, 22, 80, 5900}

const (
	maxProbed    = 4
	probeTimeout = 3 * time.Second // Windows tells of a port without a program only after two seconds.
)

// Probe tries to open a computer at each of its addresses. Only private ones are tried.
func Probe(ctx context.Context, addresses []string) []Answer {
	ctx, cancel := context.WithTimeout(ctx, probeTimeout)
	defer cancel()
	var mutex sync.Mutex
	var wait sync.WaitGroup
	found := map[int]bool{}
	for _, address := range addresses[:min(len(addresses), maxProbed)] {
		ip, err := netip.ParseAddr(address)
		if err != nil || !ip.Is4() || !ip.IsPrivate() {
			continue
		}
		for _, port := range ProbePorts {
			wait.Go(func() {
				connection, err := (&net.Dialer{}).DialContext(ctx, "tcp4", net.JoinHostPort(address, strconv.Itoa(port)))
				if err == nil {
					connection.Close()
				}
				// The second is Windows' own number for it.
				if err == nil || errors.Is(err, syscall.ECONNREFUSED) || errors.Is(err, syscall.Errno(10061)) {
					mutex.Lock()
					found[port] = found[port] || err == nil
					mutex.Unlock()
				}
			})
		}
	}
	wait.Wait()
	answers := []Answer{}
	for port, open := range found {
		answers = append(answers, Answer{port, open})
	}
	slices.SortFunc(answers, func(a, b Answer) int { return a.Port - b.Port })
	return answers
}

// test does a test the field asked for once, and lets the loop tell of it at once.
func (guard *Guard) test(ctx context.Context, asked *Test) {
	if asked == nil || asked.Id == guard.testing {
		return
	}
	guard.testing = asked.Id
	go func() {
		answers := Probe(ctx, asked.Addresses)
		guard.mutex.Lock()
		guard.tested = &Tested{Id: asked.Id, Answers: answers}
		guard.mutex.Unlock()
		select {
		case guard.hurry <- struct{}{}:
		default:
		}
	}()
}
