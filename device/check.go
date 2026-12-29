// Checking devices by hand: a person presses every button and breaks every beam once, and looks at every light. The
// FMS ticks the inputs off by itself as they change; what an output did only a person can say. While a device is
// being checked its buttons do nothing to the field, so that checking the start button does not start a match. Stops
// always work.

package device

import (
	"fmt"
	"github.com/DavidMasin/galaxia-fms/model"
	"time"
)

const (
	// A check that nobody goes on with ends by itself.
	checkIdle = 10 * time.Minute
	// How long an output is shown for a check, and how fast it blinks meanwhile.
	showOutputTime  = 4 * time.Second
	showOutputBlink = 250 * time.Millisecond
	// How long an output tested from the Devices page stays as it was set.
	manualTestTime = 30 * time.Second
)

// States of one channel in a check.
const (
	CheckWaiting = "waiting" // Nothing has happened yet.
	CheckHalf    = "half"    // A button was pressed and not released yet.
	CheckOk      = "ok"
	CheckFailed  = "failed"
)

// deviceCheck is a check that is going on.
type deviceCheck struct {
	touched  time.Time
	channels map[string]string
	first    map[string]any // The value each input had when the check began, or the first one since.
	pressed  map[string]bool
	unknown  map[string]bool // Inputs that had not reported before, so that their first value says little.
}

// showing is an output that is shown for a check, on top of whatever drives it.
type showing struct {
	until   time.Time
	toggled time.Time
	on      bool
	command *Command // What it borrowed the output with, so that it only ever gives back its own.
}

// StartCheck begins checking the given devices. It is refused while a match runs.
func (m *Manager) StartCheck(ids []string) error {
	m.mu.Lock()
	defer m.unlock()
	if m.match.Running {
		return errMatchRunning
	}
	for _, id := range ids {
		dev := m.devices[id]
		if dev == nil || dev.builtIn || !dev.approved() || dev.manifest == nil {
			return fmt.Errorf("device %q cannot be checked: it has to be let in and to have connected once", id)
		}
	}
	for _, id := range ids {
		dev := m.devices[id]
		check := &deviceCheck{
			touched: m.now(), channels: map[string]string{}, first: map[string]any{}, pressed: map[string]bool{},
			unknown: map[string]bool{},
		}
		for _, channel := range dev.manifest.Channels {
			check.channels[channel.ID] = CheckWaiting
			if input := dev.inputs[channel.ID]; input != nil && dev.online() {
				check.first[channel.ID] = input.Value
			}
		}
		dev.check = check
	}
	return nil
}

var errMatchRunning = fmt.Errorf("not while a match is running")

// EndCheck ends the check of the given devices, or of every device if none are given.
func (m *Manager) EndCheck(ids []string) {
	m.mu.Lock()
	defer m.unlock()
	if len(ids) == 0 {
		ids = sortedKeys(m.devices)
	}
	for _, id := range ids {
		if dev := m.devices[id]; dev != nil {
			dev.check = nil
		}
	}
}

// endChecks ends every check because a match begins. The caller holds mu.
func (m *Manager) endChecks() {
	for _, dev := range m.devices {
		dev.check = nil
	}
	for ref := range m.showings {
		m.endShowing(ref)
	}
}

// PrepareForMatch ends every check and hand test: from the countdown on, buttons and outputs belong to the match. The
// arena calls it on every pass of its loop while a match is about to start or running.
func (m *Manager) PrepareForMatch() {
	m.mu.Lock()
	defer m.unlock()
	m.endChecks()
	m.endManualTests(time.Time{})
	m.releaseKept()
}

// observeCheck looks at an input for the check that is going on, if there is one. The caller holds mu.
func (m *Manager) observeCheck(dev *device, channel *Channel, value any) {
	check := dev.check
	if check == nil {
		return
	}
	state := check.channels[channel.ID]
	if state != CheckWaiting && state != CheckHalf {
		return
	}
	first, known := check.first[channel.ID]
	if !known {
		// The device had not reported this input before. A tag or a code is news by itself; anything else has to
		// change first.
		check.first[channel.ID] = value
		if channel.Type != TypeText {
			check.unknown[channel.ID] = true
			return
		}
	}
	passed := false
	switch channel.Type {
	case TypeDigital:
		// It has to have been both on and off: a wire that hangs loose often shows only one of them.
		if value != first && check.unknown[channel.ID] {
			// Its first report may have been the press itself, so that this is the release: it was both by now.
			passed = true
		} else if value != first {
			if state != CheckHalf {
				m.emit("device.checking", map[string]any{"id": dev.record.DeviceId, "channel": channel.ID})
			}
			check.pressed[channel.ID], check.channels[channel.ID] = true, CheckHalf
		} else {
			passed = check.pressed[channel.ID]
		}
	default:
		passed = !known || value != first
	}
	if passed {
		m.finishCheck(dev, channel.ID, true)
	}
}

// finishCheck stores how the check of a channel went. The caller holds mu.
func (m *Manager) finishCheck(dev *device, channelID string, ok bool) {
	now := m.now()
	if dev.record.Checks == nil {
		dev.record.Checks = make(map[string]model.DeviceCheck)
	}
	dev.record.Checks[channelID] = model.DeviceCheck{Ok: ok, Time: now.UTC()}
	state, text := CheckOk, " was checked and works"
	if !ok {
		state, text = CheckFailed, " was checked and does not work"
	}
	if dev.check != nil {
		dev.check.touched, dev.check.channels[channelID] = now, state
	}
	id := dev.record.DeviceId
	m.note(id, "checked", dev.manifest.Channel(channelID).DisplayName()+text)
	m.persist(id)
	m.emit("device.checked", map[string]any{"id": id, "channel": channelID, "ok": ok})
}

// ReportCheck stores what a person says about a channel: a light that did or did not come on, or a button that does
// nothing.
func (m *Manager) ReportCheck(ref ChannelRef, ok bool) error {
	m.mu.Lock()
	defer m.unlock()
	dev, err := m.editable(ref.Device)
	if err != nil {
		return err
	}
	if dev.manifest.Channel(ref.Channel) == nil {
		return fmt.Errorf("device %q has no channel %q", ref.Device, ref.Channel)
	}
	m.finishCheck(dev, ref.Channel, ok)
	return nil
}

// ShowOutput makes an output show itself for a few seconds, whatever drives it, and gives it back afterwards. It is
// how a person checks the wiring of an output that has a job. It is refused while a match runs, and for an output
// that moves something.
func (m *Manager) ShowOutput(ref ChannelRef) error {
	m.mu.Lock()
	defer m.unlock()
	dev, err := m.editable(ref.Device)
	if err != nil {
		return err
	}
	channel := dev.manifest.Channel(ref.Channel)
	switch {
	case m.match.Running:
		return errMatchRunning
	case channel == nil || channel.Dir != DirOut:
		return fmt.Errorf("device %q has no output channel %q", ref.Device, ref.Channel)
	case !dev.approved() || !dev.online():
		return fmt.Errorf("device %q is not connected", ref.Device)
	case m.motion.outputsOff || m.motion.closing:
		return fmt.Errorf("all outputs are switched off")
	case m.motion.unread && movable(channel.Type):
		return fmt.Errorf("it is not known yet which outputs move something; try again in a moment")
	case m.motion.borrowed[ref] != nil && m.showings[ref] == nil:
		return fmt.Errorf("%s is showing something else right now", channel.DisplayName())
	}
	if _, moving := m.movingPart(ref); moving {
		return fmt.Errorf("%s moves something, so it only moves while its own button is held", channel.DisplayName())
	}
	if dev.check != nil {
		dev.check.touched = m.now()
	}
	if channel.Type == TypeSound {
		m.transmit(ref, &Command{Play: "buzzer", Transient: true})
		return nil
	}
	now := m.now()
	m.showings[ref] = &showing{until: now.Add(showOutputTime), toggled: now, on: true}
	m.show(ref, showCommand(channel, true))
	return nil
}

// show puts a command on an output on top of whatever drives it. The caller holds mu.
func (m *Manager) show(ref ChannelRef, command *Command) {
	m.showings[ref].command = command
	m.motion.borrowed[ref] = command
	m.applyOutput(ref)
}

// showCommand is how an output shows itself.
func showCommand(channel *Channel, on bool) *Command {
	switch channel.Type {
	case TypeLEDStrip:
		// Red, green and blue in turn show a strip whose colours are wired or set in another order.
		third := max(1, channel.Pixels/3)
		command := &Command{P: PatternSolid, C: []string{"#ff0000"}, Br: number(0.5)}
		if channel.Pixels >= 3 {
			command.Seg = []Segment{
				{S: 0, N: third, P: PatternSolid, C: []string{"#ff0000"}},
				{S: third, N: third, P: PatternSolid, C: []string{"#00ff00"}},
				{S: 2 * third, N: channel.Pixels - 2*third, P: PatternSolid, C: []string{"#0000ff"}},
			}
		}
		return command
	case TypeDisplay:
		text := "8888"
		return &Command{Text: &text}
	}
	if on {
		return &Command{V: number(1)}
	}
	return &Command{V: number(0)}
}

// endShowing gives an output back to whatever drives it. The caller holds mu.
func (m *Manager) endShowing(ref ChannelRef) {
	show := m.showings[ref]
	delete(m.showings, ref)
	if m.motion.borrowed[ref] == show.command {
		delete(m.motion.borrowed, ref)
		m.applyOutput(ref)
	}
}

// tickChecks runs what depends on time passing: shown outputs that blink and end, checks nobody goes on with, and
// hand tests that ran out. The caller holds mu.
func (m *Manager) tickChecks(now time.Time) {
	for ref, show := range m.showings {
		dev := m.devices[ref.Device]
		if dev == nil || now.After(show.until) || m.match.Running || m.motion.borrowed[ref] != show.command {
			m.endShowing(ref)
			continue
		}
		channel := dev.manifest.Channel(ref.Channel)
		blinks := channel != nil && (channel.Type == TypeDigital || channel.Type == TypeRelay || channel.Type == TypePWM)
		if blinks && now.Sub(show.toggled) >= showOutputBlink {
			show.on, show.toggled = !show.on, now
			m.show(ref, showCommand(channel, show.on))
		}
	}
	for _, dev := range m.devices {
		if dev.check != nil && now.Sub(dev.check.touched) > checkIdle {
			dev.check = nil
		}
	}
	m.endManualTests(now)
}

// endManualTests ends the hand tests of outputs that ran out by the given time, or all of them if it is zero. The
// caller holds mu.
func (m *Manager) endManualTests(now time.Time) {
	ended := false
	for ref, until := range m.manualUntil {
		if now.IsZero() || now.After(until) {
			m.endManualTest(ref)
			ended = true
		}
	}
	if ended {
		// A binding set loaded while a channel was under test could not drive it; now it can.
		m.recompile()
	}
}
