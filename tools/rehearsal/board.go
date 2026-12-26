// The field's devices of the rehearsal: ready-made ones (field-devices/kits) without their hardware.

package main

import (
	"errors"
	"fmt"
	"github.com/DavidMasin/galaxia-fms/field-devices/kits"
	"github.com/DavidMasin/galaxia-fms/field-devices/kits/pretend"
	"sync"
	"time"
)

// wanted is a device the rehearsal's field has: its id, which kit it is, and where it stands.
type wanted struct{ id, kit, place string }

var fieldDevices = []wanted{
	{"stop-r1", "team-stop", "R1"}, {"stop-b1", "team-stop", "B1"}, {"field-stop", "field-stop", "field"},
	{"gate", "gate-switch", "field"}, {"stage", "gate-motor", "field"}, {"goal-red", "goal-counter", "red"},
	{"goal-blue", "goal-counter", "blue"}, {"horn", "horn", "field"}, {"stack", "stack-light", "field"},
	{"timer", "match-timer", "field"}, {"start", "start-button", "field"},
}

type board struct {
	*pretend.Board
	id string
}

func newBoard(want wanted, port int) (*board, error) {
	kit := kits.Find(want.kit)
	if kit == nil {
		return nil, fmt.Errorf("there is no kit %q", want.kit)
	}
	config := kits.Config{
		Kind: kit.ID, ID: want.id, Name: kit.Title, Place: want.place, Board: kit.Boards[0], FMS: "127.0.0.1", Port: port,
	}
	if config.Net = kits.NetWifi; config.Board == kits.BoardEth {
		config.Net = kits.NetEth
	} else {
		config.SSID, config.Pass = "field", "galaxia-field"
	}
	for _, part := range kit.Parts {
		pins := part.Pins[config.Board]
		part.Pin = pins[0]
		if len(pins) > 1 {
			part.Pin2 = pins[1]
		}
		config.Parts = append(config.Parts, part.Part)
	}
	if err := config.Check(); err != nil {
		return nil, fmt.Errorf("the settings of %s: %w", want.id, err)
	}
	return &board{pretend.New(config, ""), want.id}, nil
}

func (b *board) ask(request object) error {
	if answer := b.Ask(request); answer["ok"] != true {
		return fmt.Errorf("%s: %v", b.id, answer["error"])
	}
	return nil
}

func (b *board) press(channel string, value any) error {
	return b.ask(object{"galaxia": "press", "ch": channel, "v": value})
}

// hit presses a stop button, or turns it back. Its contact is closed while nobody presses it.
func (b *board) hit(channel string, pressed bool) error {
	if pressed {
		return b.press(channel, 0)
	}
	return b.press(channel, 1)
}

func (b *board) fault(what string, on bool) error {
	return b.ask(object{"galaxia": "fault", "what": what, "on": on})
}

// sees is what a person standing at the board would see of an output.
func (b *board) sees(channel string) object {
	outputs, _ := b.Ask(object{"galaxia": "look"})["outputs"].(map[string]any)
	seen, _ := outputs[channel].(map[string]any)
	return seen
}

func (b *board) on(channel string) bool { return b.sees(channel)["on"] == true }

func (b *board) state() string {
	state, _ := b.Ask(object{"galaxia": "look"})["state"].(string)
	return state
}

// stageTravel is how long the stage takes from one end to the other.
const stageTravel = 1500 * time.Millisecond

// stage is what the motor board moves: it runs from one end switch to the other while a relay is on.
type stage struct {
	motor *board
	stop  chan struct{}
	done  sync.WaitGroup

	mu      sync.Mutex
	at      time.Duration // From 0, closed, to stageTravel, open.
	moved   time.Time     // When it last moved.
	started time.Time     // When the movement going on, or the last one, began.
	both    bool          // Both directions were on at once.
}

func newStage(motor *board) (*stage, error) {
	s := &stage{motor: motor, stop: make(chan struct{})}
	if err := s.switches(); err != nil {
		return nil, err
	}
	s.done.Add(1)
	go s.run()
	return s, nil
}

func (s *stage) switches() error {
	pressed := map[bool]int{true: 1}
	return errors.Join(
		s.motor.press("closed", pressed[s.at <= 0]), s.motor.press("opened", pressed[s.at >= stageTravel]),
	)
}

func (s *stage) run() {
	defer s.done.Done()
	last, moving := time.Now(), false
	for {
		select {
		case <-s.stop:
			return
		case <-time.After(5 * time.Millisecond):
		}
		opening, closing := s.motor.on("open"), s.motor.on("close")
		now := time.Now()
		s.mu.Lock()
		s.both = s.both || opening && closing
		if opening != closing {
			if !moving {
				s.started = now
			}
			s.moved = now
			if opening {
				s.at = min(s.at+now.Sub(last), stageTravel)
			} else {
				s.at = max(s.at-now.Sub(last), 0)
			}
			_ = s.switches()
		}
		moving, last = opening != closing, now
		s.mu.Unlock()
	}
}

func (s *stage) position() time.Duration {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.at
}

func (s *stage) lastMoved() time.Time {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.moved
}

func (s *stage) everBoth() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.both
}

// moving reports whether it moved within the last moment.
func (s *stage) moving() bool { return time.Since(s.lastMoved()) < 50*time.Millisecond }

func (s *stage) close() {
	close(s.stop)
	s.done.Wait()
}
