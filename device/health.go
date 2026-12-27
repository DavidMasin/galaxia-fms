// Health: what a person should know about each device, in plain words and with what to do about it, and a short
// history of what happened to it. The history is for finding a loose wire or a weak signal, so it lives in memory
// only.

package device

import (
	"fmt"
	"github.com/DavidMasin/galaxia-fms/model"
	"slices"
	"time"
)

// Levels of health, best first.
const (
	HealthGood    = "good"
	HealthNote    = "note"    // Something is not finished, such as a device without a job.
	HealthWarning = "warning" // It works, and may not go on doing so.
	HealthProblem = "problem" // It does not work.
)

const (
	historySize      = 40
	unsteadyWindow   = 30 * time.Minute // Dropped connections and restarts are counted this long.
	unsteadyDrops    = 3
	unsteadyRestarts = 2
	weakSignal       = -75.0 // dBm.
	lowBattery       = 20.0  // Per cent.
	lowMemory        = 15_000.0
	silentStatus     = 20 * time.Second // A device reports its status every 5 seconds.
	recentRefusal    = 10 * time.Minute
	stuckInput       = 2 * time.Minute
	restartSlack     = 2.0 // Seconds the uptime may go back without the device having restarted.
)

// HistoryEntry is one thing that happened to a device.
type HistoryEntry struct {
	Time time.Time `json:"time"`
	Kind string    `json:"kind"`
	Text string    `json:"text"`
}

// HealthItem is one thing to know about a device.
type HealthItem struct {
	Level string `json:"level"`
	Code  string `json:"code"`
	Text  string `json:"text"`
	Fix   string `json:"fix,omitempty"` // What to do about it.
}

// Health is how a device is doing. Level is that of its worst item.
type Health struct {
	Level string       `json:"level"`
	Items []HealthItem `json:"items"`
}

var healthRank = map[string]int{HealthGood: 0, HealthNote: 1, HealthWarning: 2, HealthProblem: 3}

// note writes a line in a device's history. The caller holds mu.
func (m *Manager) note(deviceID, kind, text string) {
	dev := m.devices[deviceID]
	if dev == nil {
		return
	}
	dev.history = append(dev.history, HistoryEntry{Time: m.now(), Kind: kind, Text: text})
	if len(dev.history) > historySize {
		dev.history = slices.Clone(dev.history[len(dev.history)-historySize:])
	}
}

// noteEvent writes the events worth remembering in the device's history. Every event passes here (see emit).
func (m *Manager) noteEvent(kind string, data any) {
	fields, ok := data.(map[string]any)
	if !ok {
		return
	}
	id, _ := fields["id"].(string)
	reason, _ := fields["reason"].(string)
	transport, _ := fields["transport"].(string)
	switch kind {
	case "device.pending":
		m.note(id, "found", "Connected for the first time")
	case "device.online":
		m.note(id, "online", "Connected over "+transport)
	case "device.offline":
		m.note(id, "offline", "Connection lost")
	case "device.fault":
		m.note(id, "fault", "Stop fault: "+reason)
	case "device.fault_cleared":
		m.note(id, "cleared", "Stop fault cleared")
	case "device.refused":
		m.note(id, "refused", reason)
	}
}

// History returns what happened to a device lately, oldest first.
func (m *Manager) History(deviceID string) []HistoryEntry {
	m.mu.Lock()
	defer m.mu.Unlock()
	if dev := m.devices[deviceID]; dev != nil {
		return append([]HistoryEntry{}, dev.history...)
	}
	return []HistoryEntry{}
}

// unsteady keeps the moments that are recent enough to count.
func unsteady(moments []time.Time, now time.Time) []time.Time {
	return slices.DeleteFunc(moments, func(at time.Time) bool { return now.Sub(at) > unsteadyWindow })
}

// noteStatus looks for a restart in a status report. The caller holds mu, and stores the status afterwards.
func (m *Manager) noteStatus(dev *device, status Status, now time.Time) {
	if status.Up == nil || dev.status.Up == nil || *status.Up >= *dev.status.Up-restartSlack {
		return
	}
	dev.restarts = append(unsteady(dev.restarts, now), now)
	text := "Restarted"
	if status.Reset != "" {
		text += " (" + status.Reset + ")"
	}
	m.note(dev.record.DeviceId, "restarted", text)
}

// stopActions are the field actions that stop robots.
var stopActions = []string{ActionEStop, ActionAStop, ActionFieldStop}

// health works out how a device is doing. The caller holds mu.
func (m *Manager) health(dev *device) Health {
	now := m.now()
	id := dev.record.DeviceId
	health := Health{Level: HealthGood, Items: []HealthItem{}}
	add := func(level, code, text, fix string) {
		health.Items = append(health.Items, HealthItem{Level: level, Code: code, Text: text, Fix: fix})
		if healthRank[level] > healthRank[health.Level] {
			health.Level = level
		}
	}
	if dev.record.State == model.DevicePending {
		add(HealthNote, "pending", "Waiting to be let in", "Set it up if you recognise it.")
		return health
	}
	if dev.record.State == model.DeviceBlocked {
		add(HealthNote, "blocked", "Blocked: it is refused when it connects", "")
		return health
	}

	bound, stops := make(map[string]bool), make(map[string]bool)
	for _, input := range m.source.Inputs {
		if input.Device == id {
			bound[input.Channel] = true
			if slices.Contains(stopActions, input.Action.Field) {
				stops[input.Channel] = true
			}
		}
	}
	for _, output := range m.source.Outputs {
		if output.Device == id {
			bound[output.Channel] = true
		}
	}
	for ref, owner := range m.claims {
		if ref.Device == id && owner != ManualOutputOwner {
			bound[ref.Channel] = true
		}
	}

	if dev.refusedToken != "" {
		add(
			HealthProblem, "new_token", "It is refused, because it came back with another key",
			"A board that was erased makes a new key. If this is the same board, accept the new key.",
		)
	} else if !dev.online() {
		level := HealthNote
		if len(bound) > 0 || dev.record.Required {
			level = HealthProblem
		}
		if dev.record.LastSeen.IsZero() {
			add(level, "never_seen", "It has not connected yet", "Switch it on, near the devices' Wi-Fi.")
		} else {
			add(
				level, "offline", "Not connected",
				"Check its power first, then that the devices' Wi-Fi works. If its light is on, switch it off and on.",
			)
		}
	}
	for _, fault := range m.sortedFaults() {
		if fault.Device == id {
			add(
				HealthProblem, "fault", "A stop is held: "+fault.Reason,
				"Make sure that the field is safe and the button is released, then clear the fault.",
			)
			break
		}
	}
	for _, problem := range m.set.problems.Errors() {
		for _, input := range m.source.Inputs {
			if input.Device == id && input.ID == problem.Binding {
				add(HealthProblem, "job", "A job does not work: "+problem.Message, "Give "+input.Channel+" a new job.")
			}
		}
		for _, output := range m.source.Outputs {
			if output.Device == id && output.ID == problem.Binding {
				add(HealthProblem, "job", "A job does not work: "+problem.Message, "Give "+output.Channel+" a new job.")
			}
		}
	}
	for _, channel := range sortedKeys(dev.record.Checks) {
		if !dev.record.Checks[channel].Ok && dev.manifest.Channel(channel) != nil {
			add(
				HealthProblem, "check_failed",
				dev.manifest.Channel(channel).DisplayName()+" did not work when it was checked",
				"Check its wires, then check it again.",
			)
		}
	}

	if dev.online() {
		if dev.status.RSSI != nil && *dev.status.RSSI < weakSignal {
			add(
				HealthWarning, "weak_signal", fmt.Sprintf("Weak Wi-Fi (%.0f dBm)", *dev.status.RSSI),
				"Bring it or the Wi-Fi access point closer, or take metal out of the way.",
			)
		}
		if !dev.statusTime.IsZero() && now.Sub(dev.statusTime) > silentStatus && !dev.builtIn {
			add(
				HealthWarning, "silent", "It is connected but has stopped reporting",
				"Switch it off and on.",
			)
		}
		if dev.status.Heap != nil && *dev.status.Heap < lowMemory {
			add(HealthWarning, "memory", "It is almost out of memory", "Restart it before the next match.")
		}
	}
	if dev.status.Batt != nil && *dev.status.Batt < lowBattery {
		add(HealthWarning, "battery", fmt.Sprintf("Battery at %.0f%%", *dev.status.Batt), "Charge it.")
	}
	if drops := len(unsteady(slices.Clone(dev.drops), now)); drops >= unsteadyDrops {
		add(
			HealthWarning, "drops", fmt.Sprintf("Lost its connection %d times in half an hour", drops),
			"Usually the Wi-Fi is too far away or the power supply is weak.",
		)
	}
	if restarts := len(unsteady(slices.Clone(dev.restarts), now)); restarts >= unsteadyRestarts {
		text := fmt.Sprintf("Restarted by itself %d times in half an hour", restarts)
		fix := "Usually the power supply is weak or a plug is loose."
		if dev.status.Reset == "crash" || dev.status.Reset == "watchdog" {
			fix = "Its program crashes. Load newer firmware."
		}
		add(HealthWarning, "restarts", text, fix)
	}
	if dev.status.Update != "" {
		add(HealthNote, "update", "Firmware update: "+dev.status.Update, "")
	}
	if refusal := dev.refusal; refusal != nil && dev.refusedToken == "" && now.Sub(refusal.Time) < recentRefusal {
		add(HealthWarning, "refused", "The FMS did not take something it sent: "+refusal.Reason, "")
	}
	for _, binding := range m.set.inputs {
		input := dev.inputs[binding.ref.Channel]
		if binding.ref.Device != id || !dev.online() || input == nil || !binding.state.level ||
			binding.channelType != TypeDigital || now.Sub(input.Since) < stuckInput {
			continue
		}
		// Only what is touched for a moment can be stuck: a stop or a held timer may stay on.
		momentary := binding.kind == actionTrigger || (binding.kind == actionScore &&
			(binding.def.Action.Op == "increment" || binding.def.Action.Op == "decrement"))
		if momentary {
			add(
				HealthWarning, "stuck", dev.manifest.Channel(binding.ref.Channel).DisplayName()+" stays on",
				"Something blocks the sensor, or the button or its wire is stuck.",
			)
		}
	}

	if !dev.builtIn && dev.manifest != nil {
		for _, channel := range dev.manifest.Channels {
			if stops[channel.ID] && !channel.Safety {
				add(
					HealthWarning, "plain_stop",
					"The stop on "+channel.DisplayName()+" fails unseen: a broken wire looks like a button nobody presses",
					"Use a stop box with a closed (NC) contact. Never let this be the only stop.",
				)
			}
		}
		if len(bound) == 0 {
			add(HealthNote, "no_job", "It has no job yet", "Choose what it does.")
		}
		var unchecked, untriedStops []string
		for _, channel := range dev.manifest.Channels {
			if _, checked := dev.record.Checks[channel.ID]; !bound[channel.ID] || checked {
				continue
			}
			if stops[channel.ID] {
				untriedStops = append(untriedStops, channel.DisplayName())
			} else {
				unchecked = append(unchecked, channel.DisplayName())
			}
		}
		if len(untriedStops) > 0 {
			add(
				HealthWarning, "stop_unchecked", "Nobody has tried this stop yet: "+joinWords(untriedStops),
				"Press it once in the field check, before robots drive.",
			)
		}
		if len(unchecked) > 0 {
			add(HealthNote, "unchecked", "Nobody has checked it yet: "+joinWords(unchecked), "Check it by hand once.")
		}
	}
	slices.SortStableFunc(health.Items, func(a, b HealthItem) int { return healthRank[b.Level] - healthRank[a.Level] })
	return health
}

// joinWords writes a list as people do: "a, b and c".
func joinWords(words []string) string {
	switch len(words) {
	case 0:
		return ""
	case 1:
		return words[0]
	}
	text := words[0]
	for _, word := range words[1 : len(words)-1] {
		text += ", " + word
	}
	return text + " and " + words[len(words)-1]
}
