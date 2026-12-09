// The field's health over the whole event: for everything the field keeps trying to reach (see links.go), how much
// of the time it was wanted it was connected, how often it dropped and why, with a history to draw; and for the
// switch's ports, link flaps and the error counters the switch keeps. It is kept in a file beside the profile, so
// that closing and starting the app again does not lose the day, until someone starts a new event.

package fieldctl

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"sync"
	"time"
)

const (
	// healthGap is the time the app was not running: neither up nor down.
	healthGap = "gap"
	// How much is kept: older history is merged away, but the totals keep counting.
	healthMaxSegments = 1500
	healthMaxEvents   = 1000
	healthMaxErrors   = 12
	// How often the history is written to its file, when it changed.
	healthSaveEvery = 15 * time.Second
	// How often it is written even when nothing changed: when the app stops, the time of the last write is taken
	// as when it stopped, so a steady hour (a switch set by hand gives no reads) must not look like an hour away.
	healthSaveAtLeast = time.Minute
)

// HealthSegment is a stretch of time in one state.
type HealthSegment struct {
	State string    `json:"state"`
	Start time.Time `json:"start"`
	// Zero while it is the current one.
	End time.Time `json:"end,omitempty"`
}

// HealthError is one reason something was not connected, and how often it was.
type HealthError struct {
	Text  string    `json:"text"`
	Count int       `json:"count"`
	Last  time.Time `json:"last"`
}

// HealthItem is the event so far for one link.
type HealthItem struct {
	Id     string `json:"id"`
	Kind   string `json:"kind"`
	Name   string `json:"name"`
	Target string `json:"target"`
	State  string `json:"state"`
	Detail string `json:"detail,omitempty"`
	// When the app first tried to reach it.
	FirstSeen time.Time `json:"firstSeen"`
	// Closed segments' totals, in seconds; the report adds the open one.
	UpSeconds     float64 `json:"upSeconds"`
	WantedSeconds float64 `json:"wantedSeconds"`
	// Connected, then lost.
	Drops int `json:"drops"`
	// Tries that failed, and times something it waits for was not there.
	Failures int             `json:"failures"`
	Errors   []HealthError   `json:"errors"`
	Segments []HealthSegment `json:"segments"`

	attempts int
}

// HealthPort is one switch port over the event.
type HealthPort struct {
	Port  int    `json:"port"`
	Role  string `json:"role,omitempty"`
	Label string `json:"label"`
	Up    bool   `json:"up"`
	Speed string `json:"speed,omitempty"`
	// Times the link went down.
	Flaps int `json:"flaps"`
	// Errors counted by the switch since the event started (the counters' growth, across switch restarts).
	InErrors  uint64    `json:"inErrors"`
	OutErrors uint64    `json:"outErrors"`
	LastError time.Time `json:"lastError,omitempty"`
	// The last raw counters read, to work out growth.
	RawIn  uint64 `json:"rawIn"`
	RawOut uint64 `json:"rawOut"`
	Seen   bool   `json:"seen"`

	// The app has just started: Up is not known yet, so the first read neither drops nor raises a link.
	unknown bool
}

// HealthEvent is one thing that happened, for the log.
type HealthEvent struct {
	Time  time.Time `json:"time"`
	Id    string    `json:"id"`
	Name  string    `json:"name"`
	Kind  string    `json:"kind"`
	State string    `json:"state"`
	Text  string    `json:"text"`
}

// HealthSwitch is what the switch says about itself over the event.
type HealthSwitch struct {
	// How long the switch has been up, as it last said; zero when it does not say.
	UptimeSeconds float64   `json:"uptimeSeconds"`
	Restarts      int       `json:"restarts"`
	Read          time.Time `json:"read,omitempty"`
	ReadError     string    `json:"readError,omitempty"`
}

// healthRecord is what the file holds.
type healthRecord struct {
	Started time.Time              `json:"started"`
	Saved   time.Time              `json:"saved"`
	Items   map[string]*HealthItem `json:"items"`
	Ports   map[int]*HealthPort    `json:"ports"`
	Switch  HealthSwitch           `json:"switch"`
	Events  []HealthEvent          `json:"events"`
}

// HealthReport is the event so far, as the Health tab shows it.
type HealthReport struct {
	Started   time.Time     `json:"started"`
	Now       time.Time     `json:"now"`
	Simulated bool          `json:"simulated"`
	Items     []HealthItem  `json:"items"`
	Ports     []HealthPort  `json:"ports"`
	Switch    HealthSwitch  `json:"switch"`
	Events    []HealthEvent `json:"events"`
	// Seconds connected over seconds wanted, per item id, the open segment included; -1 when never wanted.
	Uptime map[string]float64 `json:"uptime"`
}

// Health records the field's health; it has its own lock, taken after the Controller's when both are.
type Health struct {
	mutex  sync.Mutex
	path   string
	record healthRecord
	saved  time.Time
	dirty  bool
}

// NewHealth reads the history at path, closing what was open when the app stopped with a gap up to now.
func NewHealth(path string, now time.Time) *Health {
	health := &Health{path: path}
	health.record = healthRecord{Started: now, Items: map[string]*HealthItem{}, Ports: map[int]*HealthPort{}}
	if path == "" {
		return health
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return health
	}
	var record healthRecord
	if json.Unmarshal(data, &record) != nil || record.Started.IsZero() {
		return health
	}
	if record.Items == nil {
		record.Items = map[string]*HealthItem{}
	}
	if record.Ports == nil {
		record.Ports = map[int]*HealthPort{}
	}
	stopped := record.Saved
	if stopped.IsZero() || stopped.After(now) {
		stopped = now
	}
	for _, item := range record.Items {
		item.closeAt(stopped)
		if now.Sub(stopped) > time.Second {
			item.Segments = append(item.Segments, HealthSegment{State: healthGap, Start: stopped, End: now})
		}
		item.State = healthGap
	}
	for _, port := range record.Ports {
		port.Up, port.unknown = false, true
	}
	if now.Sub(stopped) > time.Minute {
		record.Events = append(record.Events, HealthEvent{Time: stopped, Kind: "app", State: healthGap,
			Name: "Field app", Text: fmt.Sprintf("The field app was not running for %s", roughDuration(now.Sub(stopped)))})
	}
	health.record = record
	return health
}

// closeAt ends the open segment, adding it to the totals.
func (item *HealthItem) closeAt(now time.Time) {
	if len(item.Segments) == 0 {
		return
	}
	last := &item.Segments[len(item.Segments)-1]
	if !last.End.IsZero() {
		return
	}
	last.End = now
	seconds := now.Sub(last.Start).Seconds()
	if seconds < 0 {
		seconds = 0
	}
	if counted(last.State) {
		item.WantedSeconds += seconds
		if last.State == LinkConnected {
			item.UpSeconds += seconds
		}
	}
}

// counted says whether time in a state counts towards uptime: only time when something wanted it.
func counted(state string) bool {
	return state == LinkConnected || state == LinkTrying || state == LinkLost
}

// enter starts a segment in a state.
func (item *HealthItem) enter(state string, now time.Time) {
	item.closeAt(now)
	item.State = state
	item.Segments = append(item.Segments, HealthSegment{State: state, Start: now})
	if len(item.Segments) > healthMaxSegments {
		// The two oldest become one, in the state that was not connected, so that a drop is never hidden.
		first, second := item.Segments[0], item.Segments[1]
		merged := HealthSegment{State: first.State, Start: first.Start, End: second.End}
		if first.State == LinkConnected {
			merged.State = second.State
		}
		item.Segments = append([]HealthSegment{merged}, item.Segments[2:]...)
	}
}

func (item *HealthItem) noteError(text string, now time.Time) {
	if text == "" {
		return
	}
	item.Failures++
	for i := range item.Errors {
		if item.Errors[i].Text == text {
			item.Errors[i].Count++
			item.Errors[i].Last = now
			return
		}
	}
	item.Errors = append(item.Errors, HealthError{Text: text, Count: 1, Last: now})
	if len(item.Errors) > healthMaxErrors {
		// The one seen longest ago goes.
		oldest := 0
		for i := range item.Errors {
			if item.Errors[i].Last.Before(item.Errors[oldest].Last) {
				oldest = i
			}
		}
		item.Errors = append(item.Errors[:oldest], item.Errors[oldest+1:]...)
	}
}

func (health *Health) event(event HealthEvent) {
	health.record.Events = append(health.record.Events, event)
	if len(health.record.Events) > healthMaxEvents {
		health.record.Events = append([]HealthEvent(nil), health.record.Events[len(health.record.Events)-healthMaxEvents:]...)
	}
}

// ObserveLinks records the links as they are now; a link that is no longer there has nothing wanting it.
func (health *Health) ObserveLinks(list []Link, now time.Time) {
	health.mutex.Lock()
	defer health.mutex.Unlock()
	present := map[string]bool{}
	for _, link := range list {
		present[link.Id] = true
		item := health.record.Items[link.Id]
		if item == nil {
			if link.State == LinkOff {
				// Never wanted yet: nothing to say about it.
				continue
			}
			item = &HealthItem{Id: link.Id, FirstSeen: now}
			health.record.Items[link.Id] = item
		}
		item.Kind, item.Name, item.Target, item.Detail = link.Kind, link.Name, link.Target, link.Detail
		previous := item.State
		if previous != link.State {
			item.enter(link.State, now)
			health.dirty = true
			text := ""
			switch link.State {
			case LinkConnected:
				text = "Connected"
				if previous == LinkLost || previous == LinkTrying {
					text = "Connected again"
				}
			case LinkLost:
				if previous == LinkConnected {
					item.Drops++
				}
				text = "Connection lost"
			case LinkTrying:
				text = "Trying to connect"
			case LinkOff:
				text = "Not watched now"
			}
			if link.Error != "" && link.State != LinkConnected {
				text += ": " + link.Error
			}
			health.event(HealthEvent{Time: now, Id: link.Id, Name: link.Name, Kind: link.Kind, State: link.State,
				Text: text})
			if link.State == LinkTrying || link.State == LinkLost {
				item.noteError(link.Error, now)
			}
		} else if (link.State == LinkTrying || link.State == LinkLost) && link.Attempts > item.attempts {
			// Another of this app's own tries failed.
			item.noteError(link.Error, now)
			health.dirty = true
		}
		item.attempts = link.Attempts
	}
	for id, item := range health.record.Items {
		// A gap stays a gap until it is back since the app started.
		if present[id] || item.State == LinkOff || item.State == healthGap {
			continue
		}
		item.enter(LinkOff, now)
		health.dirty = true
		health.event(HealthEvent{Time: now, Id: id, Name: item.Name, Kind: item.Kind, State: LinkOff,
			Text: "No longer expected"})
	}
}

// ObserveSwitch records one read of the switch: its ports' links and error counters, and its uptime. roles names
// the ports the profile gives a job.
func (health *Health) ObserveSwitch(snapshot *SwitchSnapshot, err error, roles map[int]string, now time.Time) {
	health.mutex.Lock()
	defer health.mutex.Unlock()
	health.dirty = true
	if err != nil {
		health.record.Switch.ReadError = err.Error()
		return
	}
	health.record.Switch.ReadError = ""
	health.record.Switch.Read = now
	restarted := false
	if snapshot.Uptime > 0 {
		uptime := snapshot.Uptime.Seconds()
		if health.record.Switch.UptimeSeconds > 0 && uptime+5 < health.record.Switch.UptimeSeconds {
			restarted = true
			health.record.Switch.Restarts++
			health.event(HealthEvent{Time: now, Id: "switch", Name: "Switch", Kind: "switch", State: LinkLost,
				Text: fmt.Sprintf("The switch restarted (up %s now, %s at the last read)",
					roughDuration(snapshot.Uptime),
					roughDuration(time.Duration(health.record.Switch.UptimeSeconds)*time.Second))})
		}
		health.record.Switch.UptimeSeconds = uptime
	}
	for _, read := range snapshot.Ports {
		port := health.record.Ports[read.Port]
		if port == nil {
			port = &HealthPort{Port: read.Port}
			health.record.Ports[read.Port] = port
		}
		port.Role = roles[read.Port]
		port.Label = fmt.Sprintf("Port %d", read.Port)
		if port.Role != "" {
			port.Label += " · " + roleLabel(port.Role)
		}
		port.Speed = read.Speed
		if port.unknown {
			// The first read since the app started: the link was not watched while it was closed.
			port.unknown = false
		} else if port.Seen && port.Up && !read.Up {
			port.Flaps++
			if port.Role != "" {
				health.event(HealthEvent{Time: now, Id: fmt.Sprintf("port-%d", read.Port), Name: port.Label,
					Kind: "port", State: LinkLost, Text: "The cable lost its link"})
			}
		} else if port.Seen && !port.Up && read.Up && port.Role != "" {
			health.event(HealthEvent{Time: now, Id: fmt.Sprintf("port-%d", read.Port), Name: port.Label,
				Kind: "port", State: LinkConnected, Text: "Link up at " + nonEmpty(read.Speed, "an unknown speed")})
		}
		port.Up = read.Up
		grown := func(raw, last uint64) uint64 {
			if !port.Seen {
				// The counters before the event are not the event's.
				return 0
			}
			if raw >= last && !restarted {
				return raw - last
			}
			// The switch restarted or the counter wrapped: everything it counts now is new.
			return raw
		}
		in, out := grown(read.InErrors, port.RawIn), grown(read.OutErrors, port.RawOut)
		if in+out > 0 {
			port.LastError = now
		}
		port.InErrors += in
		port.OutErrors += out
		port.RawIn, port.RawOut, port.Seen = read.InErrors, read.OutErrors, true
	}
}

// Report is the event so far, up to now.
func (health *Health) Report(now time.Time, simulated bool) HealthReport {
	health.mutex.Lock()
	defer health.mutex.Unlock()
	report := HealthReport{Started: health.record.Started, Now: now, Simulated: simulated,
		Switch: health.record.Switch, Uptime: map[string]float64{}, Items: []HealthItem{}, Ports: []HealthPort{}}
	for _, item := range health.record.Items {
		copied := *item
		copied.Errors = append([]HealthError{}, item.Errors...)
		copied.Segments = append([]HealthSegment{}, item.Segments...)
		up, wanted := item.UpSeconds, item.WantedSeconds
		if n := len(item.Segments); n > 0 && item.Segments[n-1].End.IsZero() && counted(item.Segments[n-1].State) {
			seconds := now.Sub(item.Segments[n-1].Start).Seconds()
			wanted += seconds
			if item.Segments[n-1].State == LinkConnected {
				up += seconds
			}
		}
		copied.UpSeconds, copied.WantedSeconds = up, wanted
		report.Uptime[item.Id] = -1
		if wanted > 0 {
			report.Uptime[item.Id] = up / wanted
		}
		sort.Slice(copied.Errors, func(i, j int) bool { return copied.Errors[i].Count > copied.Errors[j].Count })
		report.Items = append(report.Items, copied)
	}
	sort.Slice(report.Items, func(i, j int) bool {
		a, b := linkOrder(report.Items[i].Id), linkOrder(report.Items[j].Id)
		if a != b {
			return a < b
		}
		return report.Items[i].Id < report.Items[j].Id
	})
	for _, port := range health.record.Ports {
		report.Ports = append(report.Ports, *port)
	}
	sort.Slice(report.Ports, func(i, j int) bool { return report.Ports[i].Port < report.Ports[j].Port })
	// Newest first.
	report.Events = make([]HealthEvent, 0, len(health.record.Events))
	for i := len(health.record.Events) - 1; i >= 0; i-- {
		report.Events = append(report.Events, health.record.Events[i])
	}
	return report
}

// Reset starts a new event, keeping what is going on now as its first state.
func (health *Health) Reset(list []Link, now time.Time) {
	health.mutex.Lock()
	health.record = healthRecord{Started: now, Items: map[string]*HealthItem{}, Ports: map[int]*HealthPort{}}
	health.record.Events = []HealthEvent{{Time: now, Kind: "app", Name: "Field app", State: LinkConnected,
		Text: "A new event started"}}
	health.dirty = true
	health.mutex.Unlock()
	health.ObserveLinks(list, now)
	health.Save(now, true)
}

// KeepSaved writes the history every little while, when something changed, until ctx ends.
func (health *Health) KeepSaved(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			health.Save(time.Now(), false)
			return
		case <-time.After(healthSaveEvery):
		}
		health.Save(time.Now(), false)
	}
}

// Save writes the history when something changed and it was not written recently, or at once when forced.
func (health *Health) Save(now time.Time, force bool) {
	health.mutex.Lock()
	if health.path == "" || !health.dirty && !force && now.Sub(health.saved) < healthSaveAtLeast {
		health.mutex.Unlock()
		return
	}
	health.record.Saved = now
	data, err := json.Marshal(health.record)
	health.saved, health.dirty = now, false
	health.mutex.Unlock()
	if err == nil {
		_ = WriteFileAtomic(health.path, data, 0o600)
	}
}

// roughDuration says a length of time the way a person would: "40 s", "12 min", "3 h 5 min", "2 days".
func roughDuration(duration time.Duration) string {
	seconds := int(duration.Seconds())
	switch {
	case seconds < 60:
		return fmt.Sprintf("%d s", seconds)
	case seconds < 3600:
		return fmt.Sprintf("%d min", seconds/60)
	case seconds < 2*86400:
		return fmt.Sprintf("%d h %d min", seconds/3600, seconds%3600/60)
	}
	return fmt.Sprintf("%d days", seconds/86400)
}
