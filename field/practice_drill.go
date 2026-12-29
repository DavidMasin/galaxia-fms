// Drills on the field: driver practice with a task (package drills). A drill is one more part to practise: teleop for as
// long as it lasts, ended by its clock or as soon as its goal is met. The field's sensors count and its lamps show where
// to go; a person's press does the same without either.
//
// A drill lights lamps and moves nothing: an output that is a moving part, or may be a motor, is never switched.

package field

import (
	"fmt"
	"github.com/DavidMasin/galaxia-fms/bus"
	"github.com/DavidMasin/galaxia-fms/device"
	"github.com/DavidMasin/galaxia-fms/drills"
	"github.com/DavidMasin/galaxia-fms/gamedef"
	"github.com/DavidMasin/galaxia-fms/model"
	"log"
	"slices"
	"time"
)

const (
	drillEventBuffer = 1024
	// How often the lamps of a drill are set again, in case something else has let go of them.
	drillLampPeriod = time.Second
	drillLampColour = "#00ff00"
)

// PracticePartDrill is what a drill asks, where it stands among the parts.
type PracticePartDrill struct {
	Kind string `json:"kind"`
	// Goal is what the result is: count, more is better, or time, less is better.
	Goal string `json:"goal"`
	// Presses is how many cycles or targets end it; 0 for as many as fit.
	Presses int    `json:"presses"`
	Counts  string `json:"counts"` // press or sensor.
	Words   string `json:"words"`
}

// PracticeDrillState is how the chosen drill goes.
type PracticeDrillState struct {
	Kind    string               `json:"kind"`
	Count   int                  `json:"count"`
	Goal    int                  `json:"goal"`
	Target  *PracticeDrillTarget `json:"target"` // Where to drive to now, or null.
	Last    float64              `json:"last"`   // Seconds that the last cycle or target took.
	Problem string               `json:"problem"`
}

// PracticeDrillTarget is the target that is lit.
type PracticeDrillTarget struct {
	Name   string  `json:"name"`
	Number int     `json:"number"` // Its place in the drill's list, from 1.
	Since  float64 `json:"since"`  // Seconds since the start of the run.
}

// drillRun is a drill while it is driven.
type drillRun struct {
	play   *drills.Play
	events *bus.Subscription
	// What each sensor last said. One that is missing here has not been heard since its device came.
	said    map[device.ChannelRef]float64
	lampsAt time.Time
}

func drillPart(drill *model.Drill, phase int) PracticePart {
	part := PracticePart{
		Id: drills.PartPrefix + drill.DrillId, Name: drill.Name, Seconds: float64(drill.Seconds),
		Robots: gamedef.RobotsTeleop, first: phase, last: phase,
		Drill: &PracticePartDrill{
			Kind: drill.Kind, Goal: "count", Presses: drill.Goal, Counts: "press", Words: drills.Words(drill),
		},
	}
	if drills.EndsByGoal(drill.Kind) {
		part.Drill.Goal = "time"
	}
	if slices.ContainsFunc(drillSensors(drill), func(input model.DrillInput) bool { return input.Device != "" }) {
		part.Drill.Counts = "sensor"
	}
	return part
}

// drillSensors returns the inputs that a drill goes by.
func drillSensors(drill *model.Drill) []model.DrillInput {
	if drill.Kind != model.DrillTargets {
		return []model.DrillInput{drill.Counter}
	}
	var inputs []model.DrillInput
	for _, target := range drill.Targets {
		inputs = append(inputs, target.Sensor)
	}
	return inputs
}

func (arena *Arena) drillOfPart(part string) *model.Drill {
	for i := range arena.drills {
		if drills.PartPrefix+arena.drills[i].DrillId == part {
			drill := arena.drills[i]
			return &drill
		}
	}
	return nil
}

// readDrills takes the stored drills into use.
func (arena *Arena) readDrills() error {
	stored, err := arena.Database.GetDrills()
	if err != nil {
		return fmt.Errorf("the drills could not be read: %w", err)
	}
	arena.drills = drills.List(stored)
	return nil
}

// Drills returns the drills there are, and those that were removed.
func (arena *Arena) Drills() (list, removed []model.Drill, err error) {
	stored, err := arena.Database.GetDrills()
	if err != nil {
		return nil, nil, err
	}
	return drills.List(stored), drills.Removed(stored), nil
}

// SaveDrill adds a drill, or changes the one with its id.
func (arena *Arena) SaveDrill(drill model.Drill) (*model.Drill, error) {
	stored, err := arena.Database.GetDrills()
	if err != nil {
		return nil, err
	}
	if drill, err = drills.Prepare(drill, drills.List(stored), stored); err != nil {
		return nil, err
	}
	for _, input := range drillSensors(&drill) {
		if input.Device == "" {
			continue
		}
		if _, err = arena.drillSensor(input); err != nil {
			return nil, err
		}
	}
	for _, target := range drill.Targets {
		if target.Lamp.Device == "" {
			continue
		}
		if _, err = arena.drillLamp(target.Lamp); err != nil {
			return nil, err
		}
	}
	return &drill, arena.storeDrill(&drill)
}

// RemoveDrill takes a drill off the list, or puts it back. Its runs stay.
func (arena *Arena) RemoveDrill(id string, removed bool) error {
	stored, err := arena.Database.GetDrills()
	if err != nil {
		return err
	}
	drill := drills.Find(drills.List(stored), id)
	if !removed {
		if drill = drills.Find(drills.Removed(stored), id); drill != nil && len(arena.drills) >= drills.MaxDrills {
			return fmt.Errorf("there are %d drills already: remove one first", drills.MaxDrills)
		}
	}
	if drill == nil {
		return drills.ErrNoDrill
	}
	drill.Removed = removed
	return arena.storeDrill(drill)
}

// storeDrill stores a changed drill, and makes a run that waits on the field go by it.
func (arena *Arena) storeDrill(drill *model.Drill) error {
	if arena.PracticeLoaded() && (arena.MatchState == Countdown || arena.MatchState == InMatch) {
		return ErrPracticeRunning
	}
	if err := arena.Database.SaveDrill(drill); err != nil {
		return err
	}
	if err := arena.readDrills(); err != nil {
		return err
	}
	if arena.PracticeLoaded() && arena.MatchState == PreMatch &&
		arena.practice.part == drills.PartPrefix+drill.DrillId {
		return arena.loadPractice()
	}
	return nil
}

func (arena *Arena) drillChannel(id, channelId, dir, what string) (*device.Info, *device.Channel, error) {
	info, ok := arena.Devices.Device(id)
	if !ok || info.Manifest == nil || info.BuiltIn || info.State != model.DeviceApproved {
		return nil, nil, fmt.Errorf("the device %q of a drill is not there any more", id)
	}
	channel := info.Manifest.Channel(channelId)
	if channel == nil || channel.Dir != dir {
		return nil, nil, fmt.Errorf("%s has no %s %q", deviceName(&info), what, channelId)
	}
	return &info, channel, nil
}

func deviceName(info *device.Info) string {
	if info.Name != "" {
		return info.Name
	}
	return info.ID
}

// drillSensor returns the device of an input that can count: one that turns on, or counts, and is no stop.
func (arena *Arena) drillSensor(input model.DrillInput) (*device.Info, error) {
	info, channel, err := arena.drillChannel(input.Device, input.Channel, device.DirIn, "sensor")
	if err != nil {
		return nil, err
	}
	if !isDrillSensor(channel) || channel.Type == device.TypeCounter && input.Off {
		return nil, fmt.Errorf("%s cannot count for a drill", channel.DisplayName())
	}
	return info, nil
}

func isDrillSensor(channel *device.Channel) bool {
	return channel.Dir == device.DirIn && !channel.Safety &&
		(channel.Type == device.TypeDigital || channel.Type == device.TypeCounter)
}

func isDrillLamp(channel *device.Channel) bool {
	return channel.Dir == device.DirOut &&
		(device.CouldDrive(channel.Type) || channel.Type == device.TypeLEDStrip || channel.Type == device.TypeDisplay)
}

// drillLamp returns the channel of a lamp if a drill may switch it. It is asked again each time one is switched, by the
// rules of the Programming page (bench.Bench): never a moving part, and what may be a motor only after a person said that
// nothing moves on it.
func (arena *Arena) drillLamp(lamp model.DrillLamp) (*device.Channel, error) {
	info, channel, err := arena.drillChannel(lamp.Device, lamp.Channel, device.DirOut, "output")
	if err != nil {
		return nil, err
	}
	if !isDrillLamp(channel) {
		return nil, fmt.Errorf("%s is no lamp", channel.DisplayName())
	}
	for _, part := range arena.Devices.MovingParts() {
		if part.Device == lamp.Device && part.Channel == lamp.Channel {
			return nil, fmt.Errorf("%s moves something, and a drill moves nothing", part.Name)
		}
	}
	if device.CouldDrive(channel.Type) && !slices.Contains(info.NothingMoves, lamp.Channel) {
		return nil, fmt.Errorf(
			"%s may be a motor: somebody who sets up devices says first, on the Programming page, that nothing moves on it",
			channel.DisplayName(),
		)
	}
	return channel, nil
}

// DrillChannel is a sensor or a lamp that a drill can use.
type DrillChannel struct {
	Device  string `json:"device"`
	Channel string `json:"channel"`
	Name    string `json:"name"`
	Type    string `json:"type"`
	Online  bool   `json:"online"`
	Problem string `json:"problem"` // Why it cannot be chosen now, or empty.
}

// DrillChannels lists what the field has for drills.
func (arena *Arena) DrillChannels() (sensors, lamps []DrillChannel) {
	sensors, lamps = []DrillChannel{}, []DrillChannel{}
	for _, info := range arena.Devices.Devices() {
		if info.BuiltIn || info.Manifest == nil || info.State != model.DeviceApproved {
			continue
		}
		for _, channel := range info.Manifest.Channels {
			one := DrillChannel{
				Device: info.ID, Channel: channel.ID, Name: deviceName(&info) + ", " + channel.DisplayName(),
				Type: channel.Type, Online: info.Online,
			}
			if isDrillSensor(channel) {
				sensors = append(sensors, one)
			} else if isDrillLamp(channel) {
				if _, err := arena.drillLamp(model.DrillLamp{Device: info.ID, Channel: channel.ID}); err != nil {
					one.Problem = err.Error()
				}
				lamps = append(lamps, one)
			}
		}
	}
	return sensors, lamps
}

// drillChannelsOf returns the channels of a device that drills name, also removed ones.
func (arena *Arena) drillChannelsOf(deviceId string) []string {
	var channels []string
	stored, err := arena.Database.GetDrills()
	if err != nil {
		log.Printf("Failed to read the drills: %v", err)
	}
	for i := range stored {
		for _, input := range drillSensors(&stored[i]) {
			if input.Device == deviceId {
				channels = append(channels, input.Channel)
			}
		}
		for _, target := range stored[i].Targets {
			if target.Lamp.Device == deviceId {
				channels = append(channels, target.Lamp.Channel)
			}
		}
	}
	return channels
}

// moveDrillDevice makes every drill name a new device in place of an old one.
func (arena *Arena) moveDrillDevice(from, to string, channels map[string]string) error {
	stored, err := arena.Database.GetDrills()
	if err != nil {
		return err
	}
	for i := range stored {
		if drills.Move(&stored[i], from, to, channels) {
			if err = arena.storeDrill(&stored[i]); err != nil {
				return err
			}
		}
	}
	return nil
}

// startDrill begins the drill of the run whose record has just been opened, if it is one.
func (arena *Arena) startDrill() {
	practice := arena.practice
	if practice.drill == nil {
		return
	}
	drill := practice.drill
	practice.record.Drill = &model.PracticeDrill{
		Id: drill.DrillId, Version: drill.Version, Kind: drill.Kind, Name: drill.Name, Goal: drill.Goal,
		Targets: []model.PracticeTarget{},
	}
	playing := &drillRun{
		play: drills.NewPlay(*drill), events: arena.Bus.Subscribe([]string{"device"}, drillEventBuffer),
		said: map[device.ChannelRef]float64{},
	}
	for _, input := range drillSensors(drill) {
		ref := device.ChannelRef{Device: input.Device, Channel: input.Channel}
		if input.Device == "" {
			continue
		}
		if info, ok := arena.Devices.Device(input.Device); ok && info.Online {
			// A sensor that never said anything rests at off.
			value, _ := info.Inputs[input.Channel].Value.(float64)
			playing.said[ref] = value
		}
	}
	practice.playing = playing
	arena.setDrillLamps(time.Now())
}

// drillTime is how many seconds after the start of the run a moment was.
func (arena *Arena) drillTime(moment time.Time) float64 {
	return moment.Sub(arena.MatchStartTime).Seconds() - arena.phaseStartSec(arena.firstPhase())
}

// playDrill is a drill's part of a pass of the arena loop.
func (arena *Arena) playDrill(now time.Time) {
	practice := arena.practice
	if practice.playing == nil {
		return
	}
	playing, counted := practice.playing, false
	for {
		var event bus.Event
		select {
		case event = <-playing.events.C:
		default:
			if counted {
				arena.noteDrill()
			}
			if playing.play.Tick(arena.drillTime(now)) {
				arena.setDrillLamps(now)
				arena.practiceLooked = time.Time{} // Told at once: the driver's time runs from now.
			} else if now.Sub(playing.lampsAt) >= drillLampPeriod {
				arena.setDrillLamps(now)
			}
			return
		}
		counted = arena.hearDrillEvent(event) || counted
	}
}

// hearDrillEvent takes in what a device says, and reports whether that counted.
func (arena *Arena) hearDrillEvent(event bus.Event) bool {
	playing := arena.practice.playing
	data, ok := event.Data.(map[string]any)
	if !ok {
		return false
	}
	id, _ := data["id"].(string)
	if event.Type == "device.offline" {
		// What it says when it is back is how things are, and not something that happened.
		for ref := range playing.said {
			if ref.Device == id {
				delete(playing.said, ref)
			}
		}
		return false
	}
	if event.Type != "device.input" {
		return false
	}
	channelId, _ := data["channel"].(string)
	ref := device.ChannelRef{Device: id, Channel: channelId}
	if !slices.ContainsFunc(drillSensors(arena.practice.drill), func(input model.DrillInput) bool {
		return input.Device == id && input.Channel == channelId
	}) {
		return false
	}
	value, _ := data["value"].(float64)
	was, known := playing.said[ref]
	playing.said[ref] = value
	info, _ := arena.Devices.Device(id)
	if !known || info.Manifest == nil {
		return false
	}
	at := arena.drillTime(event.Time)
	switch channel := info.Manifest.Channel(channelId); {
	case channel == nil || was == value:
		return false
	case channel.Type == device.TypeCounter:
		// A lower total is a device that started again, and has counted since.
		return value > 0 && playing.play.Seen(id, channelId, false, at)
	}
	return playing.play.Seen(id, channelId, value == 0, at)
}

func (arena *Arena) pressDrill() error {
	if err := arena.practice.playing.play.Press(arena.drillTime(time.Now())); err != nil {
		return err
	}
	arena.noteDrill()
	return nil
}

func (arena *Arena) takeBackDrill() error {
	if err := arena.practice.playing.play.TakeBack(); err != nil {
		return err
	}
	arena.noteDrill()
	return nil
}

// noteDrill puts what was counted into the record, and ends the run when its goal is met.
func (arena *Arena) noteDrill() {
	practice := arena.practice
	play := practice.playing.play
	practice.record.Marks, practice.record.Drill.Targets = play.Marks(), play.Reached()
	arena.storePracticeMarks(practice.record)
	arena.practiceLooked = time.Time{}
	arena.setDrillLamps(time.Now())
	if !play.Done() || arena.PhaseIndex < 0 {
		return
	}
	// The clock runs out now: the run ends as any other does, with its end sound. A warning that was still to come before
	// the end is not given any more.
	practice.length = practice.record.Marks[len(practice.record.Marks)-1]
	for _, cue := range arena.Game.Match.Phases[arena.PhaseIndex].Cues {
		if cue.Offset(practice.length) < practice.length {
			arena.cuesFired[cue] = true
		}
	}
}

// closeDrillRecord notes in the record of a run that has ended whether its drill was finished.
func (arena *Arena) closeDrillRecord(run *model.PracticeRun, aborted bool) {
	playing := arena.practice.playing
	if playing == nil {
		return
	}
	run.Drill.Finished = playing.play.Done() || !aborted && !drills.EndsByGoal(run.Drill.Kind)
	arena.endDrill()
}

// endDrill gives the lamps back and stops listening.
func (arena *Arena) endDrill() {
	if arena.practice == nil || arena.practice.playing == nil {
		return
	}
	arena.practice.playing.events.Close()
	arena.practice.playing = nil
	for _, target := range arena.practice.drill.Targets {
		if target.Lamp.Device != "" {
			arena.Devices.ReturnOutput(device.ChannelRef(target.Lamp))
		}
	}
}

// setDrillLamps lights the lamp of the target that is lit and keeps those of the others dark.
func (arena *Arena) setDrillLamps(now time.Time) {
	playing := arena.practice.playing
	playing.lampsAt = now
	lit, _ := playing.play.Lit()
	for i, target := range arena.practice.drill.Targets {
		if target.Lamp.Device == "" {
			continue
		}
		ref := device.ChannelRef(target.Lamp)
		channel, err := arena.drillLamp(target.Lamp)
		if err != nil {
			arena.Devices.ReturnOutput(ref) // It has become a moving part, say. drillProblem tells.
			continue
		}
		if err = arena.Devices.BorrowOutput(ref, lampCommand(channel.Type, target.Name, i == lit)); err != nil {
			log.Printf("Drill: %v", err)
		}
	}
}

func lampCommand(channelType, name string, on bool) *device.Command {
	level := 0.0
	if on {
		level = 1
	}
	switch channelType {
	case device.TypeLEDStrip:
		if on {
			return &device.Command{P: device.PatternSolid, C: []string{drillLampColour}}
		}
		return &device.Command{P: device.PatternOff}
	case device.TypeDisplay:
		if !on {
			name = ""
		}
		return &device.Command{Text: &name}
	}
	return &device.Command{V: &level}
}

// drillProblem says what of a drill's devices does not work, or "".
func (arena *Arena) drillProblem(drill *model.Drill) string {
	for _, input := range drillSensors(drill) {
		if input.Device == "" {
			continue
		}
		if info, err := arena.drillSensor(input); err != nil {
			return sentence(err) + " Count with a press, or choose another sensor."
		} else if !info.Online {
			return deviceName(info) + " is not connected. Count with a press until it is."
		}
	}
	for _, target := range drill.Targets {
		if target.Lamp.Device == "" {
			continue
		}
		if _, err := arena.drillLamp(target.Lamp); err != nil {
			return sentence(err) + " The target is only shown on the screen."
		}
		if info, ok := arena.Devices.Device(target.Lamp.Device); ok && !info.Online {
			return deviceName(&info) + " is not connected. The target is only shown on the screen."
		}
	}
	return ""
}

func sentence(err error) string {
	text := []rune(err.Error())
	if text[0] >= 'a' && text[0] <= 'z' {
		text[0] -= 'a' - 'A'
	}
	return string(text) + "."
}

// drillState is how the drill that is chosen stands, or nil when the part is none.
func (arena *Arena) drillState(part string) *PracticeDrillState {
	drill := arena.drillOfPart(part)
	if drill == nil {
		return nil
	}
	state := &PracticeDrillState{Kind: drill.Kind, Goal: drill.Goal, Problem: arena.drillProblem(drill)}
	if !arena.PracticeLoaded() {
		return state
	}
	if playing := arena.practice.playing; playing != nil {
		state.Count, state.Last = len(playing.play.Marks()), playing.play.Last()
		if lit, since := playing.play.Lit(); lit >= 0 {
			state.Target = &PracticeDrillTarget{Name: drill.Targets[lit].Name, Number: lit + 1, Since: since}
		}
	} else if run := arena.practice.record; run != nil && arena.MatchState == PostMatch {
		state.Count = len(run.Marks)
	}
	return state
}

// PracticeRuns returns the runs, newest first, with how each drill compares with those before it: those of one team unless
// it is zero, and at most limit unless that is zero.
func (arena *Arena) PracticeRuns(team, limit int) ([]model.PracticeRun, error) {
	all, err := arena.Database.GetPracticeRuns(0, 0)
	if err != nil {
		return nil, err
	}
	drills.Compare(all)
	runs := all[:0]
	for _, run := range all {
		if limit > 0 && len(runs) == limit {
			break
		}
		if team == 0 || run.HasTeam(team) {
			runs = append(runs, run)
		}
	}
	return runs, nil
}

// PracticeProgress sums up how a driver does, by the days of the field computer's clock.
func (arena *Arena) PracticeProgress(driver string) (*drills.Progress, error) {
	runs, err := arena.Database.GetPracticeRuns(0, 0)
	if err != nil {
		return nil, err
	}
	progress := drills.ProgressOf(runs, arena.drills, driver, time.Local)
	return &progress, nil
}

// ErrNoDrill is returned for a drill that does not exist.
var ErrNoDrill = drills.ErrNoDrill
