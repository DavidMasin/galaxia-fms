// Pretended robots: each is a driver station that connects to the FMS as the real one does, says that its robot is
// linked, and notes what the FMS tells the robot to do.

package main

import (
	"context"
	"fmt"
	"net"
	"slices"
	"strconv"
	"sync"
	"time"
)

type robot struct {
	team int
	on   *computer // The computer its driver station runs on, or nil for this one.
	udp  *net.UDPConn
	stop chan struct{}

	mu      sync.Mutex
	last    order
	wasAuto bool
	wasTele bool
	heard   []packet
}

// packet is an order, and when it came.
type packet struct {
	order
	at time.Time
}

// order is what the FMS tells a robot.
type order struct{ enabled, auto, eStop, aStop bool }

// newRobot starts the driver station of a team. Like the real one it connects again whenever the FMS closes the
// connection or is gone.
func newRobot(team int, on *computer) (*robot, error) {
	r := &robot{team: team, on: on, stop: make(chan struct{})}
	if err := on.inside(func() (err error) {
		r.udp, err = net.ListenUDP("udp4", &net.UDPAddr{IP: net.ParseIP(on.address())})
		return err
	}); err != nil {
		return nil, err
	}
	go r.connect()
	go r.report()
	go r.listen()
	return r, nil
}

func (r *robot) connect() {
	// The first message of a 2027 Driver Station: the port it wants the FMS's packets on, and its team.
	port, name := r.udp.LocalAddr().(*net.UDPAddr).Port, strconv.Itoa(r.team)
	hello := append([]byte{0, byte(5 + len(name)), 30, byte(port >> 8), byte(port), 0, byte(len(name))}, name...)
	for {
		if tcp, err := r.on.dial(
			context.Background(), "tcp4", fmt.Sprintf("%s:%d", r.on.fms(), driverStationTcpPort),
		); err == nil {
			if _, err = tcp.Write(hello); err == nil {
				r.keepAlive(tcp)
			}
			tcp.Close()
		}
		select {
		case <-r.stop:
			return
		case <-time.After(300 * time.Millisecond):
		}
	}
}

// keepAlive says every second that the driver station is there, until the connection ends. What the FMS sends on it is
// of no use here, but has to be taken.
func (r *robot) keepAlive(tcp net.Conn) {
	ended := make(chan struct{})
	go func() {
		defer close(ended)
		data := make([]byte, 512)
		for {
			if _, err := tcp.Read(data); err != nil {
				return
			}
		}
	}()
	for {
		select {
		case <-r.stop:
			return
		case <-ended:
			return
		case <-time.After(time.Second):
			_, _ = tcp.Write([]byte{0, 1, 29})
		}
	}
}

func (r *robot) report() {
	to := &net.UDPAddr{IP: net.ParseIP(r.on.fms()), Port: driverStationUdpPort}
	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-r.stop:
			return
		case <-ticker.C:
		}
		// Robot, radio and controller are linked; 12.5 V.
		_, _ = r.udp.WriteToUDP([]byte{0, 0, 1, 0x38, byte(r.team >> 8), byte(r.team), 12, 128}, to)
	}
}

func (r *robot) listen() {
	data := make([]byte, 1500)
	for {
		count, err := r.udp.Read(data)
		if err != nil {
			return
		}
		if count < 22 {
			continue
		}
		now := order{
			enabled: data[3]&0x04 != 0, auto: data[3]&0x02 != 0, eStop: data[3]&0x80 != 0, aStop: data[3]&0x40 != 0,
		}
		r.mu.Lock()
		r.wasAuto = r.wasAuto || now.enabled && now.auto
		r.wasTele = r.wasTele || now.enabled && !now.auto
		r.last = now
		r.heard = append(r.heard, packet{now, time.Now()})
		r.mu.Unlock()
	}
}

func (r *robot) now() order {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.last
}

// since gives every packet that came after a moment.
func (r *robot) since(moment time.Time) []packet {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.DeleteFunc(slices.Clone(r.heard), func(one packet) bool { return !one.at.After(moment) })
}

func (r *robot) forget() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.wasAuto, r.wasTele, r.heard = false, false, nil
}

// drove says in which kinds of phase the robot was enabled since forget.
func (r *robot) drove() (auto, teleop bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.wasAuto, r.wasTele
}

func (r *robot) close() {
	close(r.stop)
	r.udp.Close()
}
