// Package robotcheck says in plain lines what is wrong with the robot and what to do about it, from what package
// robotdata knows. It judges and does nothing else: it cannot enable, stop or change a robot. What the robot says can be
// put there by anything that reaches it, so nothing may move, open or stop because of a line. And that nothing is wrong
// does not mean that a robot is safe to be near.
package robotcheck

import (
	"fmt"
	"github.com/DavidMasin/galaxia-fms/diag"
	"github.com/DavidMasin/galaxia-fms/robotdata"
	"regexp"
	"slices"
	"strings"
	"time"
)

// State is how a line is.
type State string

const (
	Ok   State = "ok"
	Warn State = "warn"
	Bad  State = "bad"
)

// Line is one thing that was looked at. Words and Fix are Galaxia's own and hold no names; what the robot itself said is
// in Quote.
type Line struct {
	Id    string `json:"id"`
	Name  string `json:"name"`
	State State  `json:"state"`
	Words string `json:"words"`
	Fix   string `json:"fix"`
	Quote string `json:"quote"`
}

// Unknown is something that nobody told, so it is not known whether it is well.
type Unknown struct {
	Id    string `json:"id"`
	Name  string `json:"name"`
	Words string `json:"words"`
	Fix   string `json:"fix"`
}

// Result is the whole check. Its state is that of its worst line, or empty when nothing could be looked at.
type Result struct {
	At       time.Time `json:"at"`
	Team     int       `json:"team"`
	State    State     `json:"state"`
	Words    string    `json:"words"`
	Lines    []Line    `json:"lines"`
	NotKnown []Unknown `json:"notKnown"`
}

// What the check goes by. They are guidance for people, not rules of the game.
const (
	restGoodVolts = 12.3
	restLowVolts  = 11.8
	sagVolts      = 9.0
	lowLoadVolts  = 8.0 // Below it under load a battery is to be changed, as the batteries page says too.

	canBusyPercent = 80.0
	canFullPercent = 95.0
	canGaugeWarn   = 96.0 // Where a CAN chip itself warns.

	loopMs = 20.0 // WPILib's own.

	slowDelay     = 50 * time.Millisecond
	verySlowDelay = 150 * time.Millisecond
	fewAnswers    = 5

	// Below this the radio itself warns of its speed.
	cautionMbps = 172.1

	clockWarn = time.Minute
	diskWarn  = 85.0
	diskFull  = 95.0
	hotDegree = 80.0
	busyShare = 90.0
	manyRuns  = 3
	manyCan   = 3 // Errors in a minute. One or two come when a device wakes up.
)

const publishFix = "The robot program has to publish it. AdvantageKit does so by itself; docs/robot-data.md has the names."

// commit is a version that is safe to say in Galaxia's own words. Any other is the robot's, and is quoted.
var commit = regexp.MustCompile(`^[0-9a-f]{6,40}$`)

type checker struct {
	facts  robotdata.Facts
	result Result
}

func (check *checker) add(id, name string, state State, words, fix string) *Line {
	if state == Ok {
		fix = ""
	}
	check.result.Lines = append(check.result.Lines, Line{Id: id, Name: name, State: state, Words: words, Fix: fix})
	return &check.result.Lines[len(check.result.Lines)-1]
}

func (check *checker) unknown(id, name, words, fix string) {
	check.result.NotKnown = append(check.result.NotKnown, Unknown{id, name, words, fix})
}

// Judge looks at what is known.
func Judge(facts robotdata.Facts, at time.Time) Result {
	check := &checker{facts: facts, result: Result{
		At: at.UTC(), Team: facts.Team, Lines: []Line{}, NotKnown: []Unknown{},
	}}
	if facts.Resting || facts.Team == 0 && facts.Address == "" {
		check.result.Words = facts.Problem
		return check.result
	}
	check.robot()
	if facts.Fresh {
		check.code()
		check.stop()
		check.driverStation()
		check.battery()
		check.brownouts()
		check.can()
		check.loop()
	}
	check.radio()
	if facts.Fresh {
		check.delay()
		check.lost()
		check.clock()
		check.computer()
		check.alerts()
	}
	check.sum()
	return check.result
}

func (check *checker) sum() {
	worst, wrong := Ok, 0
	for _, line := range check.result.Lines {
		if line.State != Ok {
			wrong++
		}
		if line.State == Bad || line.State == Warn && worst == Ok {
			worst = line.State
		}
	}
	check.result.State = worst
	things := "1 thing"
	if wrong != 1 {
		things = fmt.Sprintf("%d things", wrong)
	}
	switch worst {
	case Bad:
		check.result.Words = "Do not drive yet. Look at " + things + "."
	case Warn:
		check.result.Words = "Look at " + things + " before you drive."
	default:
		check.result.Words = "Nothing wrong was found."
		if len(check.result.NotKnown) > len(check.result.Lines) {
			check.result.Words = "Nothing wrong was found, but the robot tells little."
		}
	}
	if count := len(check.result.NotKnown); count == 1 {
		check.result.Words += " 1 thing is not known."
	} else if count > 1 {
		check.result.Words += fmt.Sprintf(" %d things are not known.", count)
	}
}

func times(count int) string {
	switch count {
	case 1:
		return "once"
	case 2:
		return "twice"
	}
	return fmt.Sprintf("%d times", count)
}

func ms(length time.Duration) string {
	if length < 10*time.Millisecond {
		return fmt.Sprintf("%.1f ms", float64(length)/float64(time.Millisecond))
	}
	return fmt.Sprintf("%.0f ms", float64(length)/float64(time.Millisecond))
}

func (check *checker) robot() {
	const name = "Robot"
	facts := check.facts
	switch {
	case facts.Fresh:
		words := "Its program runs and answers"
		if facts.Address != "" {
			words += " at " + facts.Address
		}
		check.add("robot", name, Ok, words+".", "")
	case facts.Connected:
		check.add("robot", name, Bad, "It has stopped answering.",
			"Wait a few seconds. If it does not come back, look whether the robot still has power.")
	case facts.Radio != nil && facts.Radio.Linked:
		check.add("robot", name, Bad, "Its radio is linked, but its program does not answer.",
			"Wait a minute if it was just turned on or got new code. Then look in the Driver Station whether robot code runs. "+
				"If it does, this computer has no way to the robot's network: the Robot page says how to give it one.")
	case facts.Radio != nil:
		check.add("robot", name, Bad, "It does not answer, and its radio is not linked.",
			"Turn the robot on and wait a minute. If the radio stays away, look at its power cable and lights.")
	default:
		check.add("robot", name, Bad, "It does not answer.",
			"Turn the robot on and wait a minute. In normal mode this computer also needs an address on the robot's network: "+
				"the Robot page says how to give it one.")
	}
}

func (check *checker) code() {
	const id, name = "code", "Robot code"
	facts := check.facts
	if facts.Starts >= manyRuns {
		check.add(id, name, Warn, fmt.Sprintf("The program started %s in the last 10 minutes.", times(facts.Starts)),
			"If nobody put new code on it, the program crashes or the robot loses power: read what the Driver Station prints, "+
				"and pull at the battery's and the controller's cables.")
		return
	}
	code := facts.Code
	if code == nil || code.Version == "" {
		check.unknown(id, name, "The program runs but does not say which version it is.",
			"Build it with a version file, as AdvantageKit's templates do, and publish it.")
		return
	}
	version, quote := "Version "+code.Version, ""
	if !commit.MatchString(code.Version) {
		version, quote = "It says its version", code.Version
	}
	if code.Changed {
		check.add(id, name, Warn, version+", with changes that were not committed.",
			"Commit the code before you drive with it for long, so that you can come back to it.").Quote = quote
		return
	}
	check.add(id, name, Ok, version+", all committed.", "").Quote = quote
}

func (check *checker) stop() {
	const id, name = "stop", "Emergency stop"
	facts := check.facts
	switch {
	case facts.FieldEStop:
		check.add(id, name, Bad, "The field holds this robot in an emergency stop.",
			"Find out who pressed it and why. The head referee's panel or Field Control lets it go.")
	case facts.EStop:
		check.add(id, name, Bad, "The robot says it is emergency stopped.",
			"Find out why first. Then start the robot code again, or turn the robot off and on.")
	case facts.Enabled == nil:
		check.unknown(id, name, "The program does not say whether it is enabled or stopped.",
			"Look at the Driver Station. "+publishFix)
	default:
		check.add(id, name, Ok, "The robot does not say that it is emergency stopped.", "")
	}
}

func (check *checker) driverStation() {
	facts := check.facts
	const id, name = "driver_station", "Driver Station"
	if facts.Attached == nil {
		check.unknown(id, name, "The program does not say whether a Driver Station is connected to it.", publishFix)
	} else if !*facts.Attached {
		check.add(id, name, Warn, "No Driver Station is connected to the robot.",
			"Open the Driver Station, check its team number, and check that its computer is on the robot's network.")
		return // Without one there are no joysticks either.
	} else {
		check.add(id, name, Ok, "A Driver Station is connected to the robot.", "")
	}
	const sticksId, sticksName = "joysticks", "Joysticks"
	const plug = "Plug the controllers in, and look at their order on the Driver Station's USB tab."
	switch {
	case facts.StickMissing > 0:
		check.add(sticksId, sticksName, Warn, "The program looks for a joystick, or a button of one, that is not there.", plug)
	case !facts.SticksKnown:
		check.unknown(sticksId, sticksName, "The program does not say which joysticks it sees.",
			"Look at the Driver Station's USB tab. "+publishFix)
	case len(facts.Sticks) == 0:
		check.add(sticksId, sticksName, Warn, "The robot sees no joystick.", plug)
	default:
		words := "The robot sees 1 joystick."
		if len(facts.Sticks) > 1 {
			words = fmt.Sprintf("The robot sees %d joysticks.", len(facts.Sticks))
		}
		check.add(sticksId, sticksName, Ok, words, "").Quote = strings.Join(facts.Sticks, ", ")
	}
}

func (check *checker) battery() {
	const id, name = "battery", "Battery"
	const charged = "Put a charged battery in."
	facts := check.facts
	if facts.Battery == nil {
		check.unknown(id, name, "The robot does not say its voltage.", "Look at the Driver Station. "+publishFix)
		return
	}
	if facts.Rest == nil || facts.Enabled != nil && *facts.Enabled && facts.RestAge > 2*time.Minute {
		words := fmt.Sprintf("%.1f V now. Disable the robot for a few seconds to see the battery at rest.", *facts.Battery)
		if *facts.Battery < sagVolts {
			check.add(id, name, Warn, words, charged)
			return
		}
		check.unknown(id, name, words, "")
		return
	}
	words := fmt.Sprintf("%.1f V at rest.", *facts.Rest)
	switch {
	case *facts.Rest < restLowVolts:
		check.add(id, name, Bad, words+" It is empty.", charged)
	case *facts.Rest < restGoodVolts:
		check.add(id, name, Warn, words+" It is not full.", charged+" This one lasts only a short drive.")
	default:
		check.add(id, name, Ok, words, "")
	}
}

func (check *checker) brownouts() {
	const id, name = "brownouts", "Voltage under load"
	const cables = "Put a charged battery in and pull at its cables and the main breaker's. If it goes on, the robot draws too " +
		"much: set current limits."
	facts := check.facts
	lowest := ""
	if facts.Lowest != nil {
		lowest = fmt.Sprintf(" The lowest was %.1f V.", *facts.Lowest)
	}
	least := max(lowLoadVolts, facts.BrownoutVolts+0.5)
	switch {
	case facts.BrownedOut:
		check.add(id, name, Bad, "The robot is browned out: the voltage is too low, and its motors are held off."+lowest, cables)
	case facts.Brownouts > 0:
		check.add(id, name, Bad, "The robot browned out "+times(facts.Brownouts)+" in the last 10 minutes."+lowest, cables)
	case facts.Lowest != nil && *facts.Lowest < least:
		check.add(id, name, Warn, fmt.Sprintf("The voltage fell to %.1f V in the last 10 minutes, close to a brownout.",
			*facts.Lowest), cables)
	case facts.Lowest == nil:
		check.unknown(id, name, "The robot says neither its voltage nor its brownouts.", publishFix)
	case !facts.BrownoutKnown:
		check.add(id, name, Ok, fmt.Sprintf("Not below %.1f V in the last 10 minutes, as far as was seen.", *facts.Lowest), "")
	default:
		check.add(id, name, Ok, "No brownout in the last 10 minutes."+lowest, "")
	}
}

func (check *checker) can() {
	const id, name = "can", "CAN bus"
	const wires = "Look for the device that does not answer in the motor controller's own program (Phoenix Tuner or REV " +
		"Hardware Client), then for a loose CAN wire just before it, and for the 120 ohm at both ends."
	facts := check.facts
	busiest := robotdata.CanBus{}
	for _, bus := range facts.CanBuses {
		if bus.Use > busiest.Use {
			busiest = bus
		}
	}
	use := ""
	if busiest.Use > 0 {
		use = fmt.Sprintf(" %s is %.0f%% busy.", busiest.Name, busiest.Use)
	}
	switch {
	case facts.CanDown:
		check.add(id, name, Bad, "The robot says that a CAN bus is down."+use, wires)
	case facts.CanGauge >= canGaugeWarn:
		check.add(id, name, Bad, "The CAN bus has so many errors that it hardly works."+use, wires)
	case facts.CanErrors >= manyCan:
		check.add(id, name, Warn, "There were CAN errors in the last minute, "+times(facts.CanErrors)+"."+use, wires).
			Quote = facts.CanLine
	case busiest.Use >= canFullPercent:
		check.add(id, name, Bad, "The CAN bus is full."+use,
			"Have motor controllers send their values less often, or use a second bus.")
	case busiest.Use >= canBusyPercent:
		check.add(id, name, Warn, "The CAN bus is nearly full."+use,
			"Have motor controllers send their values less often, or use a second bus.")
	case !facts.CanKnown:
		check.unknown(id, name, "The robot does not say how its CAN bus is.", publishFix)
	case facts.CanErrors > 0:
		check.add(id, name, Ok, "Hardly any CAN errors in the last minute."+use, "").Quote = facts.CanLine
	default:
		check.add(id, name, Ok, "No CAN errors in the last minute."+use, "")
	}
}

func (check *checker) loop() {
	const id, name = "loop", "Loop time"
	const fix = "Look for what waits or prints in the periodic code: reading a file, a slow sensor, many prints. Then try again."
	facts := check.facts
	if !facts.LoopKnown {
		check.unknown(id, name, "The program does not say how long its loop takes.", publishFix)
		return
	}
	if len(facts.Loops) == 0 {
		if facts.Overruns > 0 {
			check.add(id, name, Warn, "The program printed "+times(facts.Overruns)+
				" in the last minute that its loop took too long.", fix)
		} else {
			check.add(id, name, Ok, "The program printed no loop overrun in the last minute.", "")
		}
		return
	}
	over := 0
	for _, loop := range facts.Loops {
		if loop > loopMs {
			over++
		}
	}
	sorted := slices.Sorted(slices.Values(facts.Loops))
	usual, worst := sorted[len(sorted)/2], sorted[len(sorted)-1]
	words := fmt.Sprintf("%.0f ms as a rule, %.0f ms at worst, of the 20 ms there are.", usual, worst)
	share := float64(over) / float64(len(sorted))
	switch {
	case share > 0.2:
		check.add(id, name, Bad, words+" It is too long much of the time, so the robot reacts late.", fix)
	case share > 0.02 && over > 1 || facts.Overruns > 5:
		check.add(id, name, Warn, words+" It is too long now and then.", fix)
	default:
		check.add(id, name, Ok, words, "")
	}
}

func (check *checker) radio() {
	const id, name = "radio", "Radio link"
	const nearer = "Bring the robot nearer to the field's radio, and look that no metal is around the robot's radio."
	facts := check.facts
	radio := facts.Radio
	if radio == nil {
		check.unknown(id, name, "The field's radio does not tell how the link is.",
			"Galaxia Field asks it, on the field's computer: open that program. An older one has to be updated.")
		return
	}
	if !radio.Linked {
		if facts.Fresh {
			check.add(id, name, Warn, "The robot answers, but not through the field's radio. Is it on a cable?",
				"Take the cable off and see that the radio links before you drive.")
			return
		}
		check.add(id, name, Bad, "The robot's radio is not linked to the field's.",
			"See that the robot is on and its radio has power, and that it was set up for this team with this field's key.")
		return
	}
	words := "Linked"
	if radio.SignalDb > 0 {
		words += fmt.Sprintf(", %d dB above the noise", radio.SignalDb)
	}
	if radio.RxMbps > 0 {
		words += fmt.Sprintf(", up to %.0f Mbit/s", radio.RxMbps)
	}
	if radio.UsedMbps > 0 {
		words += fmt.Sprintf(", %.1f used", radio.UsedMbps)
	}
	words += "."
	switch {
	case radio.SignalDb > 0 && radio.SignalDb < diag.SignalWatchDb:
		check.add(id, name, Warn, words+" The signal is weak.", nearer)
	case radio.RxMbps > 0 && radio.RxMbps < cautionMbps:
		check.add(id, name, Warn, words+" The link is slow.", nearer)
	case radio.SignalDb <= 0 && radio.RxMbps <= 0:
		check.unknown(id, name, "It is linked. This field radio does not tell its signal or speed.", "")
	default:
		check.add(id, name, Ok, words, "")
	}
}

func (check *checker) delay() {
	const id, name = "delay", "Delay to the robot"
	const fix = "See the radio's line first. If the link is good, look at what fills it: camera pictures and many values. The graph " +
		"on the Robot page shows when it began."
	link := check.facts.Link
	if link.Asked < fewAnswers {
		check.unknown(id, name, "It is still being measured.", "Ask again in a few seconds.")
		return
	}
	words := fmt.Sprintf("%s there and back as a rule, %s at worst.", ms(link.Usual), ms(link.Worst))
	if link.Late > 0 {
		words += fmt.Sprintf(" %d of %d answers came late.", link.Late, link.Asked)
	}
	share := float64(link.Late) / float64(link.Asked)
	switch {
	case link.Usual > verySlowDelay || share > 0.2:
		check.add(id, name, Bad, words+" The robot will lag.", fix)
	case link.Usual > slowDelay || share > 0.02:
		check.add(id, name, Warn, words+" The driver may feel it.", fix)
	case link.Dropped > 1:
		check.add(id, name, Warn, words+" But the connection was lost "+times(link.Dropped)+" in the last 10 minutes.", fix)
	default:
		check.add(id, name, Ok, words, "")
	}
}

func (check *checker) lost() {
	const id, name = "lost", "Lost packets"
	link := check.facts.Link
	if link.Lost == nil {
		check.unknown(id, name, "In normal mode only the robot's own Driver Station counts them.",
			"Look at the Driver Station's graphs. The delay above shows most of the same trouble.")
		return
	}
	share := 0.0
	if link.Sent > 0 {
		share = min(100*float64(*link.Lost)/float64(link.Sent), 100)
	}
	words := fmt.Sprintf("About %.1f%% were lost in the last minute, says the Driver Station.", share)
	if share > diag.LossWatchPercent {
		check.add(id, name, Warn, words, "See the radio's line, and take what fills the link off the robot's network.")
		return
	}
	check.add(id, name, Ok, words, "")
}

func (check *checker) clock() {
	const id, name = "clock", "Robot's clock"
	const fix = "The robot gets its time from the Driver Station: look at that computer's clock and at this one's, then start the " +
		"robot again. Until then its own logs have a wrong time."
	facts := check.facts
	switch {
	case facts.ClockValid != nil && !*facts.ClockValid:
		check.add(id, name, Warn, "The robot says its clock was not set yet.", fix)
	case facts.ClockOff == nil:
		check.unknown(id, name, "The program does not say what time it is on the robot.", publishFix)
	case facts.ClockOff.Abs() > clockWarn:
		way := "ahead of"
		if *facts.ClockOff < 0 {
			way = "behind"
		}
		check.add(id, name, Warn, "It is "+roughly(facts.ClockOff.Abs())+" "+way+" this computer's.", fix)
	default:
		check.add(id, name, Ok, "It agrees with this computer's.", "")
	}
}

func roughly(length time.Duration) string {
	for _, unit := range []struct {
		name string
		long time.Duration
	}{{"years", 365 * 24 * time.Hour}, {"days", 24 * time.Hour}, {"hours", time.Hour}} {
		if length >= 2*unit.long {
			return fmt.Sprintf("%d %s", int(length/unit.long), unit.name)
		}
	}
	return fmt.Sprintf("%d minutes", max(int(length/time.Minute), 1))
}

func (check *checker) computer() {
	facts := check.facts
	const diskId, diskName = "disk", "Robot's disk"
	const room = "Take the old logs off the robot, then delete them there. When it is full, logs stop and code may not load."
	switch disk := facts.Disk; {
	case disk == nil:
		check.unknown(diskId, diskName, "The program does not say how full the disk is.", publishFix)
	case *disk >= diskFull:
		check.add(diskId, diskName, Bad, fmt.Sprintf("It is %.0f%% full.", *disk), room)
	case *disk >= diskWarn:
		check.add(diskId, diskName, Warn, fmt.Sprintf("It is %.0f%% full.", *disk), room)
	default:
		check.add(diskId, diskName, Ok, fmt.Sprintf("It is %.0f%% full.", *disk), "")
	}
	const id, name = "computer", "Robot controller"
	hot, busy := facts.Temp != nil && *facts.Temp >= hotDegree, facts.Cpu != nil && *facts.Cpu >= busyShare
	full := facts.Memory != nil && *facts.Memory >= busyShare
	parts := []string{}
	if facts.Temp != nil {
		parts = append(parts, fmt.Sprintf("%.0f °C", *facts.Temp))
	}
	if facts.Cpu != nil {
		parts = append(parts, fmt.Sprintf("processor %.0f%% busy", *facts.Cpu))
	}
	if facts.Memory != nil {
		parts = append(parts, fmt.Sprintf("memory %.0f%% used", *facts.Memory))
	}
	if len(parts) == 0 {
		check.unknown(id, name, "The program does not say how warm or busy the controller is.", publishFix)
		return
	}
	words := strings.Join(parts, ", ") + "."
	words = strings.ToUpper(words[:1]) + words[1:]
	switch {
	case hot:
		check.add(id, name, Warn, words+" It is hot.", "Let it cool down, and give it air. When it is too hot it gets slow.")
	case busy, full:
		check.add(id, name, Warn, words+" It has little left.",
			"Look for what the program does too often, and take other programs off the controller.")
	default:
		check.add(id, name, Ok, words, "")
	}
}

func (check *checker) alerts() {
	const id, name = "alerts", "The program's own warnings"
	errors, warnings, quotes := 0, 0, []string{}
	for _, alert := range check.facts.Alerts {
		switch alert.Level {
		case "error":
			errors++
		case "warning":
			warnings++
		default:
			continue
		}
		if len(quotes) < 5 {
			quotes = append(quotes, alert.Text)
		}
	}
	for _, limit := range check.facts.Limits {
		if warnings++; len(quotes) < 5 {
			quotes = append(quotes, limit.Name+" is beyond its limit")
		}
	}
	count := func(number int, what string) string {
		if number == 1 {
			return "1 " + what
		}
		return fmt.Sprintf("%d %ss", number, what)
	}
	state, parts := Ok, []string{}
	if errors > 0 {
		state, parts = Bad, append(parts, count(errors, "error"))
	}
	if warnings > 0 {
		parts = append(parts, count(warnings, "warning"))
		if state == Ok {
			state = Warn
		}
	}
	if state == Ok {
		check.add(id, name, Ok, "None.", "")
		return
	}
	check.add(id, name, state, strings.Join(parts, " and ")+". The Robot page shows them.",
		"Read what the program says. It is in the program's own words.").Quote = strings.Join(quotes, "\n")
}
