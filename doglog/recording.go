package doglog

import "time"

// Recording is one recording of the field cameras, as the packages under doglog/ see it. They cannot use the camera
// program's own type, as the camera program uses them. It fills this in (camera/doglog_parts.go).
//
// No driver, no account and no note is in here, so that none of them gets into DogLog's Cloud by a slip. Only ID and
// Title can hold what a person typed.
type Recording struct {
	// ID is its folder's name on this computer. A recording by hand has the name that somebody typed in it: never use it in
	// a path, a key or anything else that leaves this computer.
	ID   string
	Kind string // match, enable, hand or clip, as the constants Kind... of package camera.
	// Title is for people on this computer: a match's name, or what somebody typed. TitleTyped says that it is the latter.
	Title      string
	TitleTyped bool
	Match      *Match       // Nil when it is not of a match of the FMS.
	Run        *PracticeRun // Nil when it is not of a practice run.
	Started    time.Time    // By this computer's clock.
	Seconds    float64
	ClockAhead *float64 // How many seconds the FMS's clock was ahead of this computer's; nil when nobody knew.
	Kept       bool     // Somebody marked it, or made it on purpose.
	Follows    string   // The ID of the recording that this one goes on from, in the same enable.
	Films      []Film
	Robots     []Robot   // The FMS's recordings of the robot that fall into it, the oldest first.
	Logs       []LogFile // The log files that there are.
}

// Match is the match of the FMS that a recording is of.
type Match struct {
	ID    int
	Name  string
	Teams []int
}

// PracticeRun is the practice run that a recording is of.
type PracticeRun struct {
	ID       int
	Part     string  // Which part of a match was practised.
	StartsAt float64 // Seconds since the recording's start.
}

// Film is one video of a recording. A camera that stopped and came back has several.
type Film struct {
	Name     string // Unique in the recording, and never changes: field-pc, field-pc_2.
	Camera   string
	File     string // On this computer.
	Bytes    int64
	StartsAt float64 // Seconds since the recording's start, of the first picture; can be less than zero.
	Seconds  float64
}

// Robot is one recording that the FMS made of the robot, while a film was made.
type Robot struct {
	ID       string
	StartsAt float64 // Seconds since the recording's start; can be less than zero.
	Seconds  float64
	StartUs  int64 // Its start by the robot's own clock, in which the times in its log are.
	Team     int
	Modes    []Mode
}

// Mode is a mode that the robot went into: auto, teleop, test or disabled, in seconds since the robot recording's start.
type Mode struct {
	Mode string
	At   float64
}

// LogFile is a log file of a recording.
type LogFile struct {
	Name   string // Unique in the recording, and never changes: field, own; with -2 and so on for more than one.
	Own    bool   // The robot's program wrote it itself. Otherwise it is what the FMS heard the robot publish.
	File   string // On this computer; empty when it was sent before and is not here any more.
	Robots []string
	// StartUs is the time of its first record, by the robot's clock.
	StartUs int64
}
