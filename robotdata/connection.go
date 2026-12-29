// The connection to the robot over the evening: how long its answers take, what the field's radio says of it, and when it
// was gone. It is what somebody asks for who wants to know why the robot lagged.

package robotdata

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log"
	"os"
	"path/filepath"
	"slices"
	"time"
)

const (
	connectionFile = "connection.jsonl"
	// PointLasts is how much time one point of the evening stands for.
	PointLasts      = 10 * time.Second
	connectionLasts = 24 * time.Hour
	connectionBytes = 4 << 20 // Above it the file is written anew without the oldest.
	saveConnection  = time.Minute

	tripsLast  = time.Minute
	radioLasts = 15 * time.Second
	// Late is an answer that a driver feels.
	Late = 100 * time.Millisecond
	// A Driver Station sends the robot this many packets a second.
	packetsASecond = 50

	measureEvery = 50 * time.Millisecond
)

// What the connection was during a point.
const (
	LinkConnected = "connected"
	LinkSilent    = "silent" // It was lost, or the robot said nothing for a while.
	LinkAway      = "away"
	LinkResting   = "resting"
)

// Radio is the robot's link as the field's radio tells it. A number that it does not tell is 0.
type Radio struct {
	Linked   bool
	SignalDb int // Above the noise.
	RxMbps   float64
	TxMbps   float64
	UsedMbps float64
	At       time.Time
}

// Station is what a driver station that talks to the FMS counts. There is none in normal mode.
type Station struct {
	Linked bool
	EStop  bool // The field holds the robot stopped.
	Lost   int  // Its running count of lost packets, which starts anew now and then.
}

// LinkNow is how the robot answered in the last while.
type LinkNow struct {
	Asked   int
	Usual   time.Duration // Half of the answers were faster.
	Worst   time.Duration
	Late    int
	Lost    *int // Packets, if a driver station counts them for the FMS, out of
	Sent    int
	Dropped int // Times that the connection was lost.
}

// Point is ten seconds of the evening. What is not known is null.
type Point struct {
	At       time.Time `json:"at"`
	Team     int       `json:"team"`
	State    string    `json:"state"`
	DelayMs  *float64  `json:"delayMs"`
	WorstMs  *float64  `json:"worstMs"`
	Asked    int       `json:"asked"`
	Late     int       `json:"late"`
	SignalDb *int      `json:"signalDb"`
	RxMbps   *float64  `json:"rxMbps"`
	TxMbps   *float64  `json:"txMbps"`
	UsedMbps *float64  `json:"usedMbps"`
	Lost     *int      `json:"lost"`
	Battery  *float64  `json:"battery"` // The lowest.
	Enabled  *bool     `json:"enabled"` // At any moment of it.
	Started  bool      `json:"started"` // The robot's program started in it.
}

type trip struct {
	at   time.Time
	took time.Duration
}

type lostAt struct {
	at   time.Time
	lost int
}

// connection guards nothing itself: the recorder's mutex does.
type connection struct {
	trips   []trip
	drops   moments
	points  []Point
	current *Point
	took    []time.Duration // Of the current point.
	unsaved []Point
	savedAt time.Time

	station   *Station
	lost      []lostAt
	countFrom int
	counting  bool // The count is the driver station's own, and not a zero that the FMS put there.
}

func (connection *connection) take(took []time.Duration, now time.Time) {
	drop := 0
	for drop < len(connection.trips) && now.Sub(connection.trips[drop].at) > tripsLast {
		drop++
	}
	connection.trips = connection.trips[drop:]
	for _, one := range took {
		connection.trips = append(connection.trips, trip{now, one})
	}
	connection.took = append(connection.took, took...)
}

// setStation takes the driver station's count. After its count began again, the first one says nothing.
func (connection *connection) setStation(station *Station, now time.Time) {
	before := connection.station
	connection.station = station
	connection.lost = slices.DeleteFunc(connection.lost, func(one lostAt) bool { return now.Sub(one.at) > tripsLast })
	if station == nil || !station.Linked {
		connection.counting = false
		return
	}
	if before == nil || !before.Linked || station.Lost < connection.countFrom {
		connection.countFrom, connection.counting = station.Lost, false
		return
	}
	more := station.Lost - connection.countFrom
	if more > 0 && !connection.counting && connection.countFrom == 0 {
		more = 0
	}
	connection.countFrom, connection.counting = station.Lost, true
	// More than it sent since the last time cannot be lost.
	connection.lost = append(connection.lost, lostAt{now, min(more, 2*packetsASecond)})
	if point := connection.current; point != nil {
		total := min(more, 2*packetsASecond)
		if point.Lost != nil {
			total += *point.Lost
		}
		point.Lost = &total
	}
}

func usualOf(took []time.Duration) time.Duration {
	if len(took) == 0 {
		return 0
	}
	sorted := slices.Sorted(slices.Values(took))
	return sorted[len(sorted)/2]
}

func lateOf(took []time.Duration) int {
	late := 0
	for _, one := range took {
		if one > Late {
			late++
		}
	}
	return late
}

func (connection *connection) now(window time.Duration, now time.Time) LinkNow {
	took := []time.Duration{}
	for _, one := range connection.trips {
		if now.Sub(one.at) <= window {
			took = append(took, one.took)
		}
	}
	link := LinkNow{Asked: len(took), Usual: usualOf(took), Late: lateOf(took),
		Dropped: connection.drops.since(now.Add(-momentsLast))}
	if len(took) > 0 {
		link.Worst = slices.Max(took)
	}
	if connection.counting {
		total, first := 0, now
		for _, one := range connection.lost {
			total += one.lost
			if one.at.Before(first) {
				first = one.at
			}
		}
		link.Lost, link.Sent = &total, int((now.Sub(first).Seconds()+1)*packetsASecond)
	}
	return link
}

func pointer[T any](value T) *T { return &value }

func milliseconds(length time.Duration) *float64 {
	return pointer(round(float64(length)/float64(time.Millisecond), 10))
}

// drainTrips takes the answers that came. The mutex is held.
func (recorder *Recorder) drainTrips(now time.Time) {
	if recorder.client != nil {
		recorder.connection.take(recorder.client.TakeRoundTrips(), now)
	}
}

// sample looks at the connection, once a second.
func (recorder *Recorder) sample() {
	recorder.mutex.Lock()
	defer recorder.mutex.Unlock()
	now, connection := recorder.now(), &recorder.connection
	recorder.drainTrips(now)
	team := recorder.team()
	if point := connection.current; point != nil && (now.Sub(point.At) >= PointLasts || point.Team != team) {
		recorder.endPoint(now)
	}
	if team == 0 && recorder.settings.Address == "" {
		return
	}
	state := LinkAway
	switch {
	case recorder.resting.Load():
		state = LinkResting
	case recorder.client != nil && now.Sub(recorder.client.HeardAt()) > Stale:
		state = LinkSilent
	case recorder.client != nil:
		state = LinkConnected
	}
	point := connection.current
	if point == nil {
		point = &Point{At: now.UTC(), Team: team, State: state}
		connection.current = point
	}
	if point.State != state && point.State != LinkSilent {
		if state == LinkSilent || state == LinkAway {
			point.State = LinkSilent // It was there in the same ten seconds.
		} else {
			point.State = state
		}
	}
	if state != LinkConnected {
		return
	}
	if recorder.control.known {
		point.Enabled = pointer(recorder.control.enabled || point.Enabled != nil && *point.Enabled)
	}
	if recorder.rank > 0 && (point.Battery == nil || recorder.battery < *point.Battery) {
		point.Battery = pointer(round(recorder.battery, 100))
	}
	if radio := recorder.radio; radio != nil && radio.Linked && now.Sub(radio.At) <= radioLasts {
		if radio.SignalDb > 0 && (point.SignalDb == nil || radio.SignalDb < *point.SignalDb) {
			point.SignalDb = pointer(radio.SignalDb)
		}
		for _, one := range []struct {
			into **float64
			from float64
		}{{&point.RxMbps, radio.RxMbps}, {&point.TxMbps, radio.TxMbps}, {&point.UsedMbps, radio.UsedMbps}} {
			if one.from > 0 {
				*one.into = pointer(round(one.from, 10))
			}
		}
	}
}

// endPoint keeps the current point. Of a robot that is away only the first one is kept. The mutex is held.
func (recorder *Recorder) endPoint(now time.Time) {
	connection := &recorder.connection
	point := connection.current
	if point == nil {
		return
	}
	if len(connection.took) > 0 {
		point.DelayMs, point.WorstMs = milliseconds(usualOf(connection.took)), milliseconds(slices.Max(connection.took))
		point.Asked, point.Late = len(connection.took), lateOf(connection.took)
	}
	connection.current, connection.took = nil, nil
	last := len(connection.points) - 1
	still := point.State == LinkAway || point.State == LinkResting
	if still && last >= 0 && connection.points[last].State == point.State && connection.points[last].Team == point.Team {
		return
	}
	drop := 0
	for drop < len(connection.points) && now.Sub(connection.points[drop].At) > connectionLasts {
		drop++
	}
	connection.points = append(connection.points[drop:], *point)
	connection.unsaved = append(connection.unsaved, *point)
}

// SetRadio takes what the field's radio says of the robot's link, or nil if there is nobody to ask.
func (recorder *Recorder) SetRadio(radio *Radio) {
	recorder.mutex.Lock()
	defer recorder.mutex.Unlock()
	if recorder.radio = radio; radio != nil && radio.At.IsZero() {
		radio.At = recorder.now()
	}
}

// SetStation takes what the robot's driver station counts, once a second, or nil if none talks to the FMS.
func (recorder *Recorder) SetStation(station *Station) {
	recorder.mutex.Lock()
	defer recorder.mutex.Unlock()
	recorder.connection.setStation(station, recorder.now())
}

// Measure asks the robot for its time over and over for some seconds, so that Facts for as long knows its answers well.
// It is all that is asked: nothing is written to the robot.
func (recorder *Recorder) Measure(ctx context.Context, length time.Duration) error {
	recorder.mutex.Lock()
	client := recorder.client
	recorder.mutex.Unlock()
	if client == nil {
		return ErrNotConnected
	}
	ticker := time.NewTicker(measureEvery)
	defer ticker.Stop()
	for end := time.Now().Add(length); time.Now().Before(end); {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-client.Done():
			return ErrNotConnected
		case <-ticker.C:
			if client.AskTime() != nil {
				return ErrNotConnected
			}
		}
	}
	return nil
}

// Connection gives the evening's points of the robot that is read now, oldest first.
func (recorder *Recorder) Connection(length time.Duration) []Point {
	recorder.mutex.Lock()
	defer recorder.mutex.Unlock()
	from, team := recorder.now().Add(-length), recorder.team()
	points := []Point{}
	for _, point := range recorder.connection.points {
		if point.Team == team && !point.At.Before(from) {
			points = append(points, point)
		}
	}
	return points
}

func (recorder *Recorder) connectionPath() string {
	return filepath.Join(recorder.folder, connectionFile)
}

// loadConnection reads the points of an earlier start of the program. A line that a power cut spoiled is left out.
func (recorder *Recorder) loadConnection() {
	data, err := os.ReadFile(recorder.connectionPath())
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			log.Printf("The robot's connection of before cannot be read: %v", err)
		}
		return
	}
	points := []Point{}
	oldest := recorder.now().Add(-connectionLasts)
	lines := bufio.NewScanner(bytes.NewReader(data))
	for lines.Scan() {
		var point Point
		if json.Unmarshal(lines.Bytes(), &point) == nil && point.At.After(oldest) && !point.At.After(recorder.now()) {
			points = append(points, point)
		}
	}
	recorder.mutex.Lock()
	recorder.connection.points = append(points, recorder.connection.points...)
	recorder.mutex.Unlock()
}

// writeConnection brings the points to the disk now and then. files is held.
func (recorder *Recorder) writeConnection(all bool) {
	recorder.mutex.Lock()
	now, connection := recorder.now(), &recorder.connection
	if all {
		recorder.endPoint(now)
	}
	if len(connection.unsaved) == 0 || recorder.fullDisk || !all && now.Sub(connection.savedAt) < saveConnection {
		if recorder.fullDisk {
			connection.unsaved = nil
		}
		recorder.mutex.Unlock()
		return
	}
	points := connection.unsaved
	connection.unsaved, connection.savedAt = nil, now
	info, err := os.Stat(recorder.connectionPath())
	anew := err == nil && info.Size() > connectionBytes
	if anew {
		points = slices.Clone(connection.points)
	}
	recorder.mutex.Unlock()

	var lines bytes.Buffer
	encoder := json.NewEncoder(&lines)
	for _, point := range points {
		_ = encoder.Encode(point)
	}
	if err = os.MkdirAll(recorder.folder, 0o755); err == nil && anew {
		if err = os.WriteFile(recorder.connectionPath()+".new", lines.Bytes(), 0o644); err == nil {
			err = os.Rename(recorder.connectionPath()+".new", recorder.connectionPath())
		}
	} else if err == nil {
		var file *os.File
		if file, err = os.OpenFile(recorder.connectionPath(), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644); err == nil {
			_, err = file.Write(lines.Bytes())
			err = errors.Join(err, file.Close())
		}
	}
	if err != nil {
		log.Printf("The robot's connection cannot be kept: %v", err)
	}
}
