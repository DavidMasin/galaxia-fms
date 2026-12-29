package bench

import (
	"github.com/DavidMasin/galaxia-fms/device"
	"github.com/DavidMasin/galaxia-fms/model"
	"slices"
	"time"
)

// Status is everything the Programming page and the app show.
type Status struct {
	Profile     string            `json:"profile"`
	InMatch     bool              `json:"inMatch"` // Outputs belong to the match.
	Stop        string            `json:"stop"`    // Which stop of the field is pressed, or "".
	Robot       RobotStatus       `json:"robot"`
	Sensors     []SensorStatus    `json:"sensors"`
	Outputs     []OutputStatus    `json:"outputs"`
	Stopwatches []StopwatchStatus `json:"stopwatches"` // Only the times, as Galaxia 1.3.0 had them.
	// Measurements has every kind of them, with the results that are kept.
	Measurements []MeasurementStatus `json:"measurements"`
	Trying       string              `json:"trying"`
	Triggers     []Trigger           `json:"triggers"`
}

// RobotStatus is how the link to the robot's program stands.
type RobotStatus struct {
	On        bool      `json:"on"`
	Connected bool      `json:"connected"`
	Address   string    `json:"address"`
	Problem   string    `json:"problem"`
	Refused   []Problem `json:"refused"` // What the program asked for and did not get, newest first.
	Missing   []Missing `json:"missing"` // What the program says it uses and the field does not have.
}

// SensorStatus is one input.
type SensorStatus struct {
	Device     string     `json:"device"`
	Channel    string     `json:"channel"`
	DeviceName string     `json:"deviceName"`
	Name       string     `json:"name"`
	Type       string     `json:"type"`
	Unit       string     `json:"unit"`
	Safety     bool       `json:"safety"` // Part of a stop: on means that all is well.
	Online     bool       `json:"online"`
	Value      any        `json:"value"` // A number, or a text; null while nothing is known.
	Since      *time.Time `json:"since"`
	Count      *int64     `json:"count"`     // Since the counts were set to zero; null for what does not count.
	LastOnSec  *float64   `json:"lastOnSec"` // How long it was last on.
	Topic      string     `json:"topic"`
}

// OutputStatus is one output that can be switched here.
type OutputStatus struct {
	Device     string          `json:"device"`
	Channel    string          `json:"channel"`
	DeviceName string          `json:"deviceName"`
	Name       string          `json:"name"`
	Type       string          `json:"type"`
	Online     bool            `json:"online"`
	Shows      *device.Command `json:"shows"` // What it is told now, or null.
	ByHand     bool            `json:"byHand"`
	Until      *time.Time      `json:"until"`     // When it is given back by itself.
	Robot      bool            `json:"robot"`     // The robot's program may switch it.
	RobotAsks  any             `json:"robotAsks"` // What the program asks for now, or null.
	Problem    string          `json:"problem"`
	// NothingMoves is null for an output that cannot drive a motor. False keeps it off here until a person is sure.
	NothingMoves *bool  `json:"nothingMoves"`
	Topic        string `json:"topic"`
}

// Trigger is a moment a stopwatch can be started or stopped by.
type Trigger struct {
	Device  string `json:"device"`
	Channel string `json:"channel"`
	Off     bool   `json:"off"`
	Text    string `json:"text"`
}

// Status returns everything as it stands.
func (b *Bench) Status() Status {
	infos := b.devices.Devices()
	moving := map[device.ChannelRef]bool{}
	for _, part := range b.devices.MovingParts() {
		moving[device.ChannelRef{Device: part.Device, Channel: part.Channel}] = true
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	status := Status{
		Profile: b.profile, InMatch: b.inMatch, Stop: b.stop, Sensors: []SensorStatus{}, Outputs: []OutputStatus{},
		Stopwatches: []StopwatchStatus{}, Triggers: []Trigger{}, Measurements: []MeasurementStatus{}, Trying: b.set.Trying,
		Robot: RobotStatus{
			On: b.set.RobotLink, Connected: b.link.connected, Address: b.link.address, Refused: slices.Clone(b.problems),
			Missing: b.missing(infos),
		},
	}
	slices.Reverse(status.Robot.Refused)
	if status.Robot.Refused == nil {
		status.Robot.Refused = []Problem{}
	}
	if status.Robot.On && !status.Robot.Connected {
		if status.Robot.Problem = b.link.problem; status.Robot.Problem == "" {
			status.Robot.Problem = "Connecting to the robot."
		}
	}
	for _, info := range infos {
		if info.State != model.DeviceApproved || info.Manifest == nil {
			continue
		}
		for _, channel := range info.Manifest.Channels {
			ref := device.ChannelRef{Device: info.ID, Channel: channel.ID}
			switch {
			case channel.Dir == device.DirIn:
				status.Sensors = append(status.Sensors, b.sensorStatus(info, channel, ref))
				status.addTriggers(info, channel)
			case !info.BuiltIn && !moving[ref]:
				status.Outputs = append(status.Outputs, b.outputStatus(info, channel, ref))
			}
		}
	}
	for _, moment := range []string{"enabled", "auto", "teleop", "disabled"} {
		status.Triggers = append(
			status.Triggers, Trigger{Device: RobotDevice, Channel: moment, Text: robotMoments[moment]},
		)
	}
	for _, name := range sortedMarks(b.link.marks) {
		status.Triggers = append(status.Triggers,
			Trigger{Device: MarkDevice, Channel: name, Text: "Robot code turns the mark " + name + " on"},
			Trigger{Device: MarkDevice, Channel: name, Off: true, Text: "Robot code turns the mark " + name + " off"},
		)
	}
	for _, def := range b.set.Stopwatches {
		watch := b.watches[def.Id].measurement()
		watch.StartText, watch.StopText = status.text(def.Start), status.text(def.Stop)
		if def.Kind == model.BenchTest {
			watch.StartText = status.lampText(def.Lamp)
		}
		status.Measurements = append(status.Measurements, watch)
		if def.Kind == model.BenchTime {
			old := b.watches[def.Id].status()
			old.StartText, old.StopText = watch.StartText, watch.StopText
			status.Stopwatches = append(status.Stopwatches, old)
		}
	}
	return status
}

func sortedMarks(marks map[string]bool) []string {
	names := make([]string, 0, len(marks))
	for name := range marks {
		if validMark(name) {
			names = append(names, name)
		}
	}
	slices.Sort(names)
	return names
}

func (b *Bench) sensorStatus(info device.Info, channel *device.Channel, ref device.ChannelRef) SensorStatus {
	status := SensorStatus{
		Device: info.ID, Channel: channel.ID, DeviceName: info.Name, Name: channel.DisplayName(), Type: channel.Type,
		Unit: channel.Unit, Safety: channel.Safety, Online: info.Online, Topic: topicRoot + "Field/" + ref.String(),
	}
	if last, ok := info.Inputs[channel.ID]; ok && info.Online {
		since := last.Since
		status.Value, status.Since = last.Value, &since
	}
	seen := b.sensors[ref]
	if channel.Type == device.TypeDigital || channel.Type == device.TypeCounter {
		count := int64(0)
		if seen != nil {
			count = seen.total - seen.zero
		}
		status.Count = &count
	}
	if seen != nil && seen.lastOn > 0 {
		seconds := seen.lastOn.Seconds()
		status.LastOnSec = &seconds
	}
	return status
}

func (b *Bench) outputStatus(info device.Info, channel *device.Channel, ref device.ChannelRef) OutputStatus {
	status := OutputStatus{
		Device: info.ID, Channel: channel.ID, DeviceName: info.Name, Name: channel.DisplayName(), Type: channel.Type,
		Online: info.Online, Shows: info.Outputs[channel.ID], Robot: slices.Contains(b.set.RobotOutputs, ref.String()),
		Topic: askRoot + ref.String(),
	}
	if device.CouldDrive(channel.Type) {
		sure := slices.Contains(info.NothingMoves, channel.ID)
		status.NothingMoves = &sure
	}
	if hand, ok := b.hands[ref]; ok {
		until := hand.until
		status.ByHand, status.Until = true, &until
	}
	if asked := b.asks[ref]; asked != nil {
		status.RobotAsks, status.Problem = asked.value, asked.problem
	}
	return status
}

func triggerName(info device.Info, channel *device.Channel) string {
	name := channel.DisplayName()
	if len(info.Manifest.Channels) > 1 || name == channel.ID {
		name = info.Name + ", " + name
	}
	return name
}

func (status *Status) lampText(lamp string) string {
	for _, output := range status.Outputs {
		if output.Device+"/"+output.Channel == lamp {
			return output.DeviceName + ", " + output.Name + " goes on"
		}
	}
	return lamp + " goes on"
}

func (status *Status) addTriggers(info device.Info, channel *device.Channel) {
	name := triggerName(info, channel)
	switch channel.Type {
	case device.TypeDigital:
		status.Triggers = append(status.Triggers,
			Trigger{Device: info.ID, Channel: channel.ID, Text: name + " turns on"},
			Trigger{Device: info.ID, Channel: channel.ID, Off: true, Text: name + " turns off"},
		)
	case device.TypeCounter:
		status.Triggers = append(status.Triggers, Trigger{Device: info.ID, Channel: channel.ID, Text: name + " counts"})
	}
}

// text says a trigger in words, also one whose device is gone.
func (status *Status) text(trigger model.BenchTrigger) string {
	for _, known := range status.Triggers {
		if known.Device == trigger.Device && known.Channel == trigger.Channel && known.Off == trigger.Off {
			return known.Text
		}
	}
	verb := " turns on"
	if trigger.Off {
		verb = " turns off"
	}
	if trigger.Device == MarkDevice {
		return "Robot code turns the mark " + trigger.Channel + verb[len(" turns"):]
	}
	return trigger.Device + "/" + trigger.Channel + verb
}
