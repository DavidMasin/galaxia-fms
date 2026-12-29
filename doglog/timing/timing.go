// Package timing lays films beside the robot's logs. DogLog wants one number for each film, its offset: a moment in the
// film is the moment in the log plus the offset. It counts a log from its earliest value, and when several logs of a run
// are open from the earliest of all of them. So the logs of a run are written anew to begin at the same moment, Plan.Zero,
// and the offset of a film depends on nothing but when the film began.
package timing

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"slices"
	"time"
)

const (
	// Films begin this long before their recording's start, and so do the logs.
	before = 3 * time.Second
	// Of a robot that was enabled earlier than that, this much is kept from before the recording.
	mostBefore = 30 * time.Second
	after      = 10 * time.Second
	// Two recordings of one run of the robot's program find its clock's zero at the same moment, but for errors of the
	// comparison. A program that started again has it seconds later.
	sameClock = 500 * time.Millisecond

	pictureMs = 40  // How exactly a film's start is known: about half of what is between two pictures.
	heardMs   = 200 // For an FMS from before it measured when the robot was enabled, and knew when it heard of it.
	sureMs    = 100
	// What a camera's clock may drift from the computer's in a second of film.
	driftMs = 0.05

	wallClock  = "systemTime" // WPILib's name for it.
	clockEntry = "/Galaxia/Clock"
)

// ErrNoLog means that there was no log to join.
var ErrNoLog = errors.New("there is no log of the robot for this recording")

// Recording is what has to be known of one. All its times are by the clock of the computer with the films.
type Recording struct {
	Started time.Time
	Seconds float64
	// Clip: a part of another recording. Its logs are cut to it.
	Clip bool
	// ClockUnknown: nobody compared this clock with the FMS's while it was recorded.
	ClockUnknown bool
	ClockMs      int // How far off the comparison can be.
	Robots       []Robot
	Films        []Film
}

// Robot is one of the FMS's recordings of the robot.
type Robot struct {
	Id       string
	StartUs  int64     // The start by the robot's clock, and
	Started  time.Time // by the clock of the computer with the films.
	WithinMs int       // How far off the comparison can be; 0 when it was not measured.
}

// Film is one camera's film. StartsAt is in seconds since the recording's start.
type Film struct {
	File     string
	StartsAt float64
	Seconds  float64
	Checked  bool // A person compared this camera with the robot.
}

// Offset is where a film lies beside the log.
type Offset struct {
	Seconds  float64 `json:"seconds"`
	WithinMs int     `json:"within_ms"` // Without what a camera needs before its computer has the picture, unless Checked.
	Sure     bool    `json:"sure"`
	Checked  bool    `json:"checked"`
	Why      string  `json:"why"` // One sentence, when it is not sure.
}

// Part is one of the robot's recordings in the joined log.
type Part struct {
	Robot string `json:"robot"`
	// What is added to its times. 0 for those on the clock of the first, unless that was younger than the log's zero.
	ShiftUs int64 `json:"shift_us"`
	// Only what is in here goes in, by the joined log's clock. What was set before is there once, at the beginning.
	FromUs    int64 `json:"from_us"`
	ToUs      int64 `json:"to_us"`
	Restarted bool  `json:"restarted"` // The robot's program started again before it.
}

// Plan is how a recording's logs and films lie beside each other.
type Plan struct {
	Zero   time.Time         `json:"zero"`    // The moment that DogLog Studio counts from.
	ZeroUs int64             `json:"zero_us"` // The same by the joined log's clock.
	Parts  []Part            `json:"parts"`
	Films  map[string]Offset `json:"films"` // By the file's name.
}

// LineUp works it out.
func LineUp(recording Recording) Plan {
	robots := slices.Clone(recording.Robots)
	slices.SortStableFunc(robots, func(a, b Robot) int { return a.Started.Compare(b.Started) })
	plan := Plan{Zero: recording.Started.Add(-before), Parts: []Part{}, Films: map[string]Offset{}}
	if recording.Clip {
		plan.Zero = recording.Started
	} else if len(robots) > 0 && robots[0].Started.Before(plan.Zero) {
		plan.Zero = robots[0].Started
		if earliest := recording.Started.Add(-mostBefore); plan.Zero.Before(earliest) {
			plan.Zero = earliest
		}
	}
	plan.Zero = plan.Zero.Truncate(time.Microsecond)
	last := recording.Seconds
	for _, film := range recording.Films {
		last = max(last, film.StartsAt+film.Seconds)
	}
	end := recording.Started.Add(seconds(last))
	if !recording.Clip {
		end = end.Add(after)
	}
	plan.join(robots, end)

	robotMs, measured := 0, true
	for _, robot := range robots {
		if measured = measured && robot.WithinMs > 0; robot.WithinMs > 0 {
			robotMs = max(robotMs, robot.WithinMs)
		} else {
			robotMs = max(robotMs, heardMs)
		}
	}
	for _, film := range recording.Films {
		began := recording.Started.Add(seconds(film.StartsAt))
		offset := Offset{Seconds: math.Round(plan.Zero.Sub(began).Seconds()*1000) / 1000, Checked: film.Checked,
			WithinMs: pictureMs + recording.ClockMs + robotMs + int(driftMs*film.Seconds)}
		switch {
		case recording.ClockUnknown:
			offset.Why = "The clocks of this computer and the FMS were not compared while this was recorded."
		case !measured:
			offset.Why = "The FMS is from before it measured when exactly the robot was enabled."
		case offset.WithinMs > sureMs:
			offset.Why = fmt.Sprintf("The clocks could only be compared to within %.1f seconds.", float64(offset.WithinMs)/1000)
		}
		offset.Sure = offset.Why == ""
		plan.Films[film.File] = offset
	}
	return plan
}

func seconds(value float64) time.Duration { return time.Duration(value * float64(time.Second)) }

// join puts the robot's recordings after each other on one clock.
func (plan *Plan) join(robots []Robot, end time.Time) {
	if len(robots) == 0 {
		return
	}
	// When each run of the program had its clock at zero, by the surest of its recordings.
	type clock struct {
		zero     time.Time
		withinMs int
	}
	var clocks []clock
	ofRobot := make([]int, len(robots))
	for i, robot := range robots {
		zero, within := robot.Started.Add(-time.Duration(robot.StartUs)*time.Microsecond), robot.WithinMs
		if within == 0 {
			within = heardMs
		}
		newest := len(clocks) - 1
		if newest < 0 || zero.Sub(clocks[newest].zero).Abs() > sameClock {
			clocks = append(clocks, clock{zero, within})
			newest++
		} else if within < clocks[newest].withinMs {
			clocks[newest] = clock{zero, within}
		}
		ofRobot[i] = newest
	}
	base := clocks[0].zero
	if plan.Zero.Before(base) {
		// The program is younger than the log is to begin, and a log has no times below zero. By whole seconds, so that
		// the robot's own times are still easy to see in it.
		base = base.Add(-(base.Sub(plan.Zero) + time.Second - 1).Truncate(time.Second))
	}
	us := func(at time.Time) int64 { return at.Sub(base).Microseconds() }
	plan.ZeroUs = us(plan.Zero)
	for i, robot := range robots {
		part := Part{Robot: robot.Id, ShiftUs: us(clocks[ofRobot[i]].zero), ToUs: us(end),
			Restarted: i > 0 && ofRobot[i] != ofRobot[i-1]}
		part.FromUs = max(plan.ZeroUs, robot.StartUs+part.ShiftUs)
		if i > 0 {
			plan.Parts[i-1].ToUs = min(plan.Parts[i-1].ToUs, part.FromUs-1)
		}
		plan.Parts = append(plan.Parts, part)
	}
}

// Film is the offset of a film, by its file's name without a folder. Of one that is not in the recording it is not sure.
func (plan Plan) Film(file string) Offset {
	if offset, ok := plan.Films[file]; ok {
		return offset
	}
	return Offset{Why: "There is no such film in this recording."}
}

// Join writes the logs of all the robot's recordings as one, whose earliest value is at Zero. open gives the log of one
// of them; os.ErrNotExist leaves that one out. Without any it is ErrNoLog, and nothing was written.
func (plan Plan) Join(to io.Writer, open func(robot string) (io.ReadCloser, error)) error {
	var writer *logWriter
	for _, part := range plan.Parts {
		log, err := open(part.Robot)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		if writer == nil {
			writer = newLogWriter(to)
			zero := binary.LittleEndian.AppendUint64(nil, uint64(plan.Zero.UnixMicro()))
			writer.write(writer.entry(entry{wallClock, "int64", ""}, plan.ZeroUs), plan.ZeroUs, zero)
		}
		if part.Restarted {
			text := fmt.Sprintf("The robot's program started again. Its own clock from here on is this one %+.6f seconds.",
				-float64(part.ShiftUs)/1e6)
			writer.write(writer.entry(entry{clockEntry, "string", ""}, part.FromUs), part.FromUs, []byte(text))
		}
		err = part.copy(writer, log)
		_ = log.Close()
		if err != nil {
			return fmt.Errorf("the log %s: %w", part.Robot, err)
		}
	}
	if writer == nil {
		return ErrNoLog
	}
	return writer.to.Flush()
}

func (part Part) copy(writer *logWriter, log io.Reader) error {
	reader, err := newLogReader(log)
	if err != nil {
		return err
	}
	entries, ids := map[uint32]entry{}, map[uint32]uint32{}
	put := func(from uint32, atUs int64, payload []byte) {
		id, known := ids[from]
		if !known {
			id = writer.entry(entries[from], atUs)
			ids[from] = id
		}
		writer.write(id, atUs, payload)
	}
	// What was last set before the part begins, in the order of the names' first values.
	earlier, order, begun := map[uint32][]byte{}, []uint32{}, false
	begin := func() {
		for _, id := range order {
			if payload, there := earlier[id]; there {
				put(id, part.FromUs, payload)
			}
		}
		begun = true
	}
	for {
		one, err := reader.next()
		if errors.Is(err, io.EOF) {
			if !begun {
				begin()
			}
			return nil
		}
		if err != nil {
			return err
		}
		if one.entry == 0 {
			if id, begun, ok := started(one.payload); ok {
				entries[id] = begun
				delete(ids, id)
				delete(earlier, id)
			}
			continue
		}
		if _, known := entries[one.entry]; !known {
			continue
		}
		at := one.atUs + part.ShiftUs
		switch {
		case at > part.ToUs:
		case at >= part.FromUs:
			if !begun {
				begin()
			}
			put(one.entry, at, one.payload)
		case !begun:
			if _, seen := earlier[one.entry]; !seen {
				order = append(order, one.entry)
			}
			earlier[one.entry] = append([]byte(nil), one.payload...)
		}
	}
}
