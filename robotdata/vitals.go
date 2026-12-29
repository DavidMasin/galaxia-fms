// How the robot is, as far as its program says so: brownouts, the CAN bus, the length of its loop, joysticks, its clock
// and its disk. The names are those of AdvantageKit, up to 2026 and from 2027 on, in whatever folder they are.

package robotdata

import (
	"math"
	"regexp"
	"slices"
	"strings"
	"time"
)

const (
	momentsLast = 10 * time.Minute // How long something that went wrong counts, and
	loopsLast   = 30 * time.Second // how long the length of a loop does.
	mostMoments = 1000
	mostLoops   = 1000
	mostSticks  = 6
	// The robot's voltage is that of a battery at rest only some time after it was driven.
	restsAfter = 5 * time.Second
)

// vital is what a topic says about the robot as a machine.
type vital int

const (
	notVital vital = iota
	vitalBrownout
	vitalBrownoutCount
	vitalBrownoutVolts
	vitalCanUse
	vitalCanGauge // The counter of a CAN chip, which goes up with errors and down again without.
	vitalCanCount
	vitalCanDown
	vitalLoop
	vitalJoystick
	vitalAttached
	vitalClock
	vitalClockValid
	vitalDisk
	vitalTemp
	vitalCpu
	vitalMemory
	vitalConsole
)

// vitalNames are the ends of the names, in small letters. A star is one folder of any name.
var vitalNames = []struct {
	end  string
	kind vital
}{
	{"/brownedout", vitalBrownout},
	{"/systemstats/faults/brownout", vitalBrownout},
	{"/systemstats/faultcounts/brownout", vitalBrownoutCount},
	{"/systemstats/brownoutvoltage", vitalBrownoutVolts},
	{"/systemstats/canbus/utilization", vitalCanUse},
	{"/systemstats/canbus/receiveerrorcount", vitalCanGauge},
	{"/systemstats/canbus/transmiterrorcount", vitalCanGauge},
	{"/systemstats/canbus/offcount", vitalCanCount},
	{"/systemstats/canbus/txfullcount", vitalCanCount},
	{"/systemstats/network/*/utilization", vitalCanUse},
	{"/systemstats/network/*/rx/errors", vitalCanCount},
	{"/systemstats/network/*/tx/errors", vitalCanCount},
	{"/systemstats/faults/canbusdown", vitalCanDown},
	{"/fullcyclems", vitalLoop},
	{"/loopms", vitalLoop},
	{"/looptimems", vitalLoop},
	{"/driverstation/*/name", vitalJoystick},
	{"/driverstation/dsattached", vitalAttached},
	{"/systemstats/epochtimemicros", vitalClock},
	{"/systemstats/epochtime", vitalClock},
	{"/systemstats/systemtimevalid", vitalClockValid},
	{"/systemstats/epochtimevalid", vitalClockValid},
	{"/systemstats/storage/utilization", vitalDisk},
	{"/systemstats/cputempcelsius", vitalTemp},
	{"/systemstats/cpu/temperature", vitalTemp},
	{"/systemstats/cpu/utilization", vitalCpu},
	{"/systemstats/memory/utilization", vitalMemory},
	{"/console", vitalConsole},
}

var canName = regexp.MustCompile(`^can[0-9]{1,2}$`)

// vitalOf says what a topic is about, and of which bus or joystick it is.
func vitalOf(topic string) (kind vital, of string) {
	name := "/" + strings.TrimPrefix(strings.ToLower(topic), "/")
	for _, one := range vitalNames {
		before, after, folder := strings.Cut(one.end, "*")
		if !folder {
			if strings.HasSuffix(name, one.end) {
				if one.kind >= vitalCanUse && one.kind <= vitalCanDown {
					of = "CAN"
				}
				return one.kind, of
			}
			continue
		}
		rest, ok := strings.CutSuffix(name, after)
		if !ok {
			continue
		}
		slash := strings.LastIndex(rest, "/") + 1
		if !strings.HasSuffix(rest[:slash], before) {
			continue
		}
		of = rest[slash:]
		if one.kind == vitalJoystick {
			if number := strings.TrimPrefix(of, "joystick"); len(number) == 1 && number[0] >= '0' && number[0] < '0'+mostSticks {
				return one.kind, number
			}
			continue
		}
		if canName.MatchString(of) { // The others are Ethernet and Wi-Fi.
			return one.kind, strings.ToUpper(of)
		}
	}
	return notVital, ""
}

// What a robot program prints when something is wrong, by WPILib and the makers of motor controllers.
var consoleTroubles = []struct {
	kind    vital
	pattern *regexp.Regexp
}{
	{vitalLoop, regexp.MustCompile(`(?i)loop time of .* overrun`)},
	{vitalJoystick, regexp.MustCompile(`(?i)joystick .*(missing|not available)`)},
	{vitalCanCount, regexp.MustCompile(`(?i)\bCAN\b.*(time[d ]*out|error|not received|stale|not found)`)},
}

// moments are when something went wrong, and how many times each.
type moments []struct {
	at    time.Time
	count int
}

func (list *moments) add(count int, now time.Time) {
	kept := slices.DeleteFunc(*list, func(one struct {
		at    time.Time
		count int
	}) bool {
		return now.Sub(one.at) > momentsLast
	})
	if last := len(kept) - 1; last >= 0 && (now.Sub(kept[last].at) < time.Second || last+1 >= mostMoments) {
		kept[last].count += count
	} else {
		kept = append(kept, struct {
			at    time.Time
			count int
		}{now, count})
	}
	*list = kept
}

func (list moments) since(at time.Time) int {
	total := 0
	for _, one := range list {
		if !one.at.Before(at) {
			total += one.count
		}
	}
	return total
}

type vitalTopic struct {
	kind vital
	of   string
	seen bool
	last float64
}

// vitals is what was heard. What went wrong stays known when the connection breaks, because that is often why.
type vitals struct {
	topics      map[string]*vitalTopic
	brownedOut  bool
	brownVolts  float64
	saysBrown   bool
	canUse      map[string]float64 // Percent, by bus.
	canGauge    map[string]float64 // By topic.
	canDown     bool
	saysCan     bool
	loops       []point
	sticks      map[string]string
	attached    *bool
	clockOff    *time.Duration // The robot's clock is ahead by this much.
	clockValid  *bool
	disk        *float64
	temp        *float64
	cpu         *float64
	memory      *float64
	saysConsole bool

	brownouts    moments
	canErrors    moments
	canLine      string // The last that the program printed about it.
	overruns     moments
	stickMissing moments
	starts       moments // Of the robot's program.
	volts        []point // The lowest of each second of the last minutes.
	restVolts    float64
	restAt       time.Time
	disabledAt   time.Time
}

// forget drops what holds only while the connection does.
func (known *vitals) forget() {
	*known = vitals{
		topics: map[string]*vitalTopic{}, canUse: map[string]float64{}, canGauge: map[string]float64{},
		sticks: map[string]string{}, brownouts: known.brownouts, canErrors: known.canErrors, canLine: known.canLine,
		overruns: known.overruns, stickMissing: known.stickMissing, starts: known.starts, volts: known.volts,
		restVolts: known.restVolts, restAt: known.restAt,
	}
}

// take keeps a value if it is one of these. at is when the robot set it, by this computer's clock.
func (known *vitals) take(topic string, value any, at, now time.Time) {
	entry := known.topics[topic]
	if entry == nil {
		entry = &vitalTopic{}
		entry.kind, entry.of = vitalOf(topic)
		known.topics[topic] = entry
	}
	if entry.kind == notVital {
		return
	}
	number, isNumber := asFloat(value)
	isNumber = isNumber && !math.IsNaN(number) && !math.IsInf(number, 0)
	flag, isFlag := value.(bool)
	text, isText := value.(string)
	before, first := entry.last, !entry.seen
	entry.last, entry.seen = number, true
	grown := 0
	if isNumber && !first && number > before {
		grown = int(min(number-before, 1e6))
	}
	switch {
	case entry.kind == vitalBrownout && isFlag:
		if known.saysBrown = true; flag && !known.brownedOut {
			known.brownouts.add(1, now)
		}
		known.brownedOut = flag
	case entry.kind == vitalBrownoutCount && isNumber:
		known.saysBrown = true
		// The flag of the same brownout may have come already.
		if grown > 0 && known.brownouts.since(now.Add(-time.Second)) == 0 {
			known.brownouts.add(grown, now)
		}
	case entry.kind == vitalBrownoutVolts && isNumber && number > 3 && number < 12:
		known.brownVolts = number
	case entry.kind == vitalCanUse && isNumber && number >= 0:
		if known.saysCan = true; entry.of == "CAN" && number <= 1 {
			number *= 100 // Up to 2026 it is a share, and from 2027 on percent.
		}
		known.canUse[entry.of] = min(number, 100)
	case entry.kind == vitalCanGauge && isNumber:
		known.saysCan = true
		if known.canGauge[topic] = number; grown > 0 {
			known.canErrors.add(grown, now)
		}
	case entry.kind == vitalCanCount && isNumber:
		if known.saysCan = true; grown > 0 {
			known.canErrors.add(grown, now)
		}
	case entry.kind == vitalCanDown && isFlag:
		known.saysCan, known.canDown = true, flag
	case entry.kind == vitalLoop && isNumber && number >= 0:
		drop := 0
		for drop < len(known.loops) && (now.Sub(known.loops[drop].at) > loopsLast || len(known.loops)-drop >= mostLoops) {
			drop++
		}
		known.loops = append(known.loops[drop:], point{now, number})
	case entry.kind == vitalJoystick && isText:
		known.sticks[entry.of] = short(strings.TrimSpace(text), 60)
	case entry.kind == vitalAttached && isFlag:
		known.attached = &flag
	case entry.kind == vitalClock && isNumber:
		if clock, ok := epoch(number); ok {
			off := clock.Sub(at)
			known.clockOff = &off
		}
	case entry.kind == vitalClockValid && isFlag:
		known.clockValid = &flag
	case entry.kind == vitalDisk && isNumber:
		known.disk = &number
	case entry.kind == vitalTemp && isNumber && number > 0:
		known.temp = &number
	case entry.kind == vitalCpu && isNumber:
		known.cpu = &number
	case entry.kind == vitalMemory && isNumber:
		known.memory = &number
	case entry.kind == vitalConsole && isText:
		known.saysConsole = true
		for _, line := range consoleLines(topic, text, at) {
			known.printed(line.Text, now)
		}
	}
}

func (known *vitals) printed(line string, now time.Time) {
	for _, trouble := range consoleTroubles {
		if !trouble.pattern.MatchString(line) {
			continue
		}
		switch trouble.kind {
		case vitalLoop:
			known.overruns.add(1, now)
		case vitalJoystick:
			known.stickMissing.add(1, now)
		case vitalCanCount:
			known.canErrors.add(1, now)
			known.canLine = short(line, 160)
		}
		return
	}
}

// epoch reads a clock that counts from 1970 in microseconds, or in another unit as some versions do.
func epoch(number float64) (time.Time, bool) {
	for _, perSecond := range []float64{1, 1e3, 1e6, 1e9} {
		// From 2001 on, and not after 2100. A clock that was never set is far from it, in any unit.
		if seconds := number / perSecond; seconds > 1e9 && seconds < 4.1e9 {
			return time.UnixMicro(int64(seconds * 1e6)), true
		}
	}
	return time.Time{}, false
}

// volted takes the battery's voltage.
func (known *vitals) volted(volts float64, control controlState, now time.Time) {
	if last := len(known.volts) - 1; last >= 0 && now.Sub(known.volts[last].at) < time.Second {
		known.volts[last].value = min(known.volts[last].value, volts)
	} else {
		drop := 0
		for drop < len(known.volts) && now.Sub(known.volts[drop].at) > momentsLast {
			drop++
		}
		known.volts = append(known.volts[drop:], point{now, volts})
	}
	if control.known && !control.enabled && !known.disabledAt.IsZero() && now.Sub(known.disabledAt) >= restsAfter {
		known.restVolts, known.restAt = volts, now
	}
}

// CanBus is one bus of the robot.
type CanBus struct {
	Name string
	Use  float64 // Percent.
}

// Facts is everything known that says how well the robot is. What nobody said is nil, or not known.
type Facts struct {
	Team      int
	Address   string
	Resting   bool
	Problem   string // Why there is no robot, in words.
	Connected bool
	Fresh     bool // It said something in the last two seconds.
	Age       time.Duration

	Enabled *bool
	EStop   bool // Says the robot.
	// The field itself holds the robot in an emergency stop, which it can only in FMS mode.
	FieldEStop bool
	Attached   *bool // The robot has a Driver Station.
	Code       *Code
	Starts     int // Of its program in the last minutes.

	Battery       *float64
	Rest          *float64 // The newest voltage at rest,
	RestAge       time.Duration
	Lowest        *float64 // and the lowest of the last minutes.
	BrownoutKnown bool
	BrownedOut    bool
	Brownouts     int
	BrownoutVolts float64 // 0 if the robot does not say it.

	CanKnown  bool
	CanDown   bool
	CanBuses  []CanBus
	CanErrors int     // In the last minute.
	CanGauge  float64 // The highest error counter of a CAN chip; at 128 it hardly talks any more.
	CanLine   string  // What the program printed last about it, if that was in the last minute.

	LoopKnown bool
	Loops     []float64 // Milliseconds, those seen in the last half minute.
	Overruns  int       // Printed in the last minute.

	SticksKnown  bool
	Sticks       []string
	StickMissing int // Times that the program missed one in the last minute.

	ClockOff   *time.Duration
	ClockValid *bool
	Disk       *float64 // Percent used, as the next two.
	Cpu        *float64
	Memory     *float64
	Temp       *float64 // Degrees Celsius.

	Alerts []Alert
	Limits []LimitStatus // Only those that are broken.

	Radio *Radio // Nil if nobody told lately.
	Link  LinkNow
}

// Facts gives what is known now, with the link as it was during the last window.
func (recorder *Recorder) Facts(window time.Duration) Facts {
	recorder.mutex.Lock()
	defer recorder.mutex.Unlock()
	now := recorder.now()
	recorder.drainTrips(now)
	status, known := recorder.status(now), &recorder.vitals
	minute := now.Add(-time.Minute)
	facts := Facts{
		Team: status.Team, Address: status.Address, Resting: status.Resting, Problem: status.Problem,
		Connected: status.Connected, Enabled: status.Enabled, EStop: status.EStop, Code: status.Code, Battery: status.Battery,
		Starts:        known.starts.since(now.Add(-momentsLast)),
		BrownoutKnown: known.saysBrown, BrownedOut: known.brownedOut, BrownoutVolts: known.brownVolts,
		Brownouts: known.brownouts.since(now.Add(-momentsLast)),
		CanKnown:  known.saysCan, CanDown: known.canDown, CanErrors: known.canErrors.since(minute),
		LoopKnown: len(known.loops) > 0 || known.saysConsole, Overruns: known.overruns.since(minute),
		SticksKnown: len(known.sticks) > 0, StickMissing: known.stickMissing.since(minute),
		ClockOff: known.clockOff, ClockValid: known.clockValid, Disk: known.disk, Cpu: known.cpu, Memory: known.memory,
		Temp: known.temp, Alerts: status.Alerts, Link: recorder.connection.now(window, now),
	}
	if station := recorder.connection.station; station != nil {
		facts.FieldEStop = station.EStop
	}
	if status.Age != nil {
		facts.Age = time.Duration(*status.Age * float64(time.Second))
		facts.Fresh = status.Connected && facts.Age <= Stale
	}
	if facts.Fresh && recorder.direct && recorder.control.known {
		facts.Attached = pointer(recorder.control.ds)
	} else if facts.Fresh {
		facts.Attached = known.attached
	}
	if !known.restAt.IsZero() && now.Sub(known.restAt) <= momentsLast {
		rest := round(known.restVolts, 100)
		facts.Rest, facts.RestAge = &rest, now.Sub(known.restAt)
	}
	for _, one := range known.volts {
		if now.Sub(one.at) <= momentsLast && (facts.Lowest == nil || one.value < *facts.Lowest) {
			lowest := round(one.value, 100)
			facts.Lowest = &lowest
		}
	}
	for _, name := range sortedKeys(known.canUse) {
		facts.CanBuses = append(facts.CanBuses, CanBus{name, known.canUse[name]})
	}
	for _, gauge := range known.canGauge {
		facts.CanGauge = max(facts.CanGauge, gauge)
	}
	if facts.CanErrors > 0 {
		facts.CanLine = known.canLine
	}
	for _, loop := range known.loops {
		if now.Sub(loop.at) <= loopsLast {
			facts.Loops = append(facts.Loops, loop.value)
		}
	}
	for _, number := range sortedKeys(known.sticks) {
		if known.sticks[number] != "" {
			facts.Sticks = append(facts.Sticks, known.sticks[number])
		}
	}
	for _, limit := range status.Limits {
		if limit.Over {
			facts.Limits = append(facts.Limits, limit)
		}
	}
	if radio := recorder.radio; radio != nil && now.Sub(radio.At) <= radioLasts {
		copied := *radio
		facts.Radio = &copied
	}
	return facts
}
