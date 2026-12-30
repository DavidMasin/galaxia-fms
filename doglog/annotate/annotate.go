// Package annotate writes into a copy of a robot's log what the log itself does not hold: when somebody pressed Mark,
// which code and battery were in, what was practised, and where a camera did not film. DogLog's API has no field for any of
// that, but its Studio, like AdvantageScope, shows every entry of a log.
//
// No person's name may get into Notes: the log goes to the team's storage.
package annotate

import (
	"bufio"
	"cmp"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"slices"
	"strings"
	"unicode"
)

const (
	// Prefix is what the names of all entries begin with. /Galaxia/ belongs to robot code that uses our library.
	Prefix = "/GalaxiaField/"

	// How long a moment is in the list of alerts, and how much of a film may be missing at its ends or between two files
	// without a word: a video can only begin at a whole picture.
	momentUs   = 2_000_000
	filmSlack  = 1.0
	mostText   = 200
	metadata   = `{"source":"Galaxia"}`
	maxRecord  = 64 << 20
	startBytes = 5
)

var errNotALog = errors.New("this is not a WPILib data log")

// Text is something that is so from a moment on, in seconds since the recording's start.
type Text struct {
	At   float64
	Text string
}

// Code is what the robot's program said of itself.
type Code struct {
	At      float64
	Commit  string
	Branch  string
	Changed bool // Built with changes that were not committed.
}

// Span is a time in seconds since the recording's start.
type Span struct {
	From, To float64
}

// Camera is one camera and the times that its films show.
type Camera struct {
	Name  string
	Films []Span
}

// Notes are what is written into a log.
type Notes struct {
	// StartUs is the recording's start by the log's clock.
	StartUs int64
	Seconds float64 // The recording's length.
	// Marks are the moments of the presses. The text is empty, or what somebody typed and allowed to be sent.
	Marks     []Text
	Modes     []Text
	Practice  []Text
	Match     []Text
	Batteries []Text
	Codes     []Code
	Limits    []Text // The names of values that went past a limit, and when first.
	Cameras   []Camera
}

// Fingerprint changes when, and only when, other notes would be written.
func (notes Notes) Fingerprint() string {
	data, _ := json.Marshal(notes)
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:8])
}

type sample struct {
	atUs  int64
	value any // A string, a bool or a []string.
}

type entry struct {
	name    string
	samples []sample
}

// Write copies a log and puts the notes at its end. No entry is earlier than the first value of the log: Studio counts
// from that one, so an earlier one would move every film of the run. A log that breaks off in the middle of a record, as after
// a power cut, is copied up to there. Entries that an earlier Write left are replaced.
func Write(to io.Writer, log io.Reader, notes Notes) error {
	out := bufio.NewWriterSize(to, 1<<18)
	first, last, err := copyLog(out, log)
	if err != nil {
		return err
	}
	if last > math.MaxUint32-1000 {
		return errors.New("the log is damaged")
	}
	if first != math.MaxInt64 { // Without a value there is nothing to line up with.
		for i, entry := range notes.entries(first) {
			writeEntry(out, last+1+uint32(i), entry)
		}
	}
	return out.Flush()
}

// copyLog copies whole records only. It gives the time of the first value and the highest number of an entry.
func copyLog(out *bufio.Writer, log io.Reader) (first int64, highest uint32, err error) {
	in := bufio.NewReaderSize(log, 1<<18)
	first = math.MaxInt64
	head := make([]byte, 12)
	if _, err := io.ReadFull(in, head); err != nil || string(head[:6]) != "WPILOG" {
		return first, 0, errNotALog
	}
	extra := binary.LittleEndian.Uint32(head[8:])
	if extra > maxRecord {
		return first, 0, errNotALog
	}
	_, _ = out.Write(head)
	if _, err := io.CopyN(out, in, int64(extra)); err != nil {
		return first, 0, errNotALog
	}
	ours := map[uint32]bool{}
	var record []byte
	for {
		sizes, err := in.ReadByte()
		if err != nil {
			return first, highest, ended(err)
		}
		counts := [3]int{int(sizes&3) + 1, int(sizes>>2&3) + 1, int(sizes>>4&7) + 1}
		header := 1 + counts[0] + counts[1] + counts[2]
		record = append(record[:0], sizes)
		record = append(record, make([]byte, header-1)...)
		if _, err := io.ReadFull(in, record[1:]); err != nil {
			return first, highest, ended(err)
		}
		var fields [3]uint64
		at := 1
		for i, count := range counts {
			for shift := range count {
				fields[i] |= uint64(record[at]) << (8 * shift)
				at++
			}
		}
		id, size := uint32(fields[0]), fields[1]
		if size > maxRecord {
			return first, highest, errors.New("the log is damaged")
		}
		record = slices.Grow(record, int(size))[:header+int(size)]
		if _, err := io.ReadFull(in, record[header:]); err != nil {
			return first, highest, ended(err)
		}
		payload := record[header:]
		if id == 0 {
			if len(payload) >= startBytes {
				about := binary.LittleEndian.Uint32(payload[1:])
				if payload[0] == 0 {
					ours[about] = strings.HasPrefix(nameIn(payload), Prefix)
				}
				if ours[about] {
					continue
				}
				highest = max(highest, about)
			}
		} else {
			if ours[id] {
				continue
			}
			if at := int64(fields[2]); at >= 0 { // Studio takes values from before the clock's zero for its start.
				first = min(first, at)
			}
			highest = max(highest, id)
		}
		if _, err := out.Write(record); err != nil {
			return first, highest, err
		}
	}
}

// ended tells the end of a log, whole or not, from a disk that could not be read.
func ended(err error) error {
	if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
		return nil
	}
	return err
}

func nameIn(start []byte) string {
	rest := start[startBytes:]
	if len(rest) < 4 {
		return ""
	}
	length := uint64(binary.LittleEndian.Uint32(rest))
	if uint64(len(rest)-4) < length {
		return ""
	}
	return string(rest[4 : 4+length])
}

// entries are chosen for how Studio draws them. A text is a band that lasts until the next one, so it says what is so
// from then on, and its edge is the moment. A flag is a band in two colours. And what a list named warnings in a group of WPILib
// alerts holds is drawn on Studio's time line for everybody, without a graph being set up.
func (notes Notes) entries(first int64) []entry {
	at := func(seconds float64) int64 {
		return max(notes.StartUs+int64(math.Round(seconds*1e6)), first)
	}
	var result []entry
	add := func(name string, samples []sample) {
		if len(samples) == 0 {
			return
		}
		slices.SortStableFunc(samples, func(a, b sample) int { return cmp.Compare(a.atUs, b.atUs) })
		result = append(result, entry{Prefix + name, samples})
	}
	texts := func(list []Text) (samples []sample) {
		for _, one := range list {
			if text := Clean(one.Text); text != "" {
				samples = append(samples, sample{at(one.At), text})
			}
		}
		return samples
	}

	var alerts []alert
	marks := slices.Clone(notes.Marks)
	slices.SortStableFunc(marks, func(a, b Text) int { return cmp.Compare(a.At, b.At) })
	var marked []sample
	for i, mark := range marks {
		// The number tells two marks apart: Studio joins equal values after each other into one.
		text := fmt.Sprintf("Mark %d", i+1)
		if typed := Clean(mark.Text); typed != "" {
			text += ": " + typed
		}
		marked = append(marked, sample{at(mark.At), text})
		alerts = append(alerts, alert{at(mark.At), at(mark.At) + momentUs, text})
	}
	add("Mark", marked)
	add("Mode", texts(notes.Modes))
	add("Practice", texts(notes.Practice))
	add("Match", texts(notes.Match))
	add("Battery", texts(notes.Batteries))

	var commits, branches, changed []sample
	for _, code := range notes.Codes {
		if commit := Clean(code.Commit); commit != "" {
			commits = append(commits, sample{at(code.At), commit})
			changed = append(changed, sample{at(code.At), code.Changed})
		}
		if branch := Clean(code.Branch); branch != "" {
			branches = append(branches, sample{at(code.At), branch})
		}
	}
	add("Code/Commit", commits)
	add("Code/Branch", branches)
	add("Code/NotCommitted", changed)

	for _, limit := range notes.Limits {
		alerts = append(alerts, alert{at(limit.At), at(limit.At) + momentUs, "Past its limit: " + Clean(limit.Text)})
	}
	used := map[string]bool{}
	for _, camera := range notes.Cameras {
		name := strings.ReplaceAll(cmp.Or(Clean(camera.Name), "Camera"), "/", "-")
		for base, i := name, 2; used[name]; i++ {
			name = fmt.Sprintf("%s %d", base, i)
		}
		used[name] = true
		var filming []sample
		for i, gap := range notes.gaps(camera.Films) {
			if i == 0 && at(gap.From) > first {
				filming = append(filming, sample{first, true})
			}
			filming = append(filming, sample{at(gap.From), false})
			if gap.To < notes.Seconds {
				filming = append(filming, sample{at(gap.To), true})
			}
			alerts = append(alerts, alert{at(gap.From), at(gap.To), "No film from " + name})
		}
		if len(filming) == 0 {
			filming = []sample{{first, true}}
		}
		add("Filmed/"+name, filming)
	}
	if len(alerts) > 0 {
		add("Alerts/.type", []sample{{first, "Alerts"}})
		add("Alerts/warnings", alertLists(first, alerts))
	}
	return result
}

// gaps are the times within the recording that no film shows.
func (notes Notes) gaps(films []Span) (gaps []Span) {
	films = slices.Clone(films)
	slices.SortFunc(films, func(a, b Span) int { return cmp.Compare(a.From, b.From) })
	shown := 0.0
	for _, film := range films {
		if film.From-shown > filmSlack && shown < notes.Seconds {
			gaps = append(gaps, Span{shown, min(film.From, notes.Seconds)})
		}
		shown = max(shown, film.To)
	}
	if notes.Seconds-shown > filmSlack {
		gaps = append(gaps, Span{shown, notes.Seconds})
	}
	return gaps
}

type alert struct {
	from, to int64
	text     string
}

// alertLists gives what WPILib's alerts publish: the whole list, each time it changes.
func alertLists(first int64, alerts []alert) []sample {
	times := []int64{first}
	for _, alert := range alerts {
		times = append(times, alert.from, alert.to)
	}
	slices.Sort(times)
	var samples []sample
	for _, time := range slices.Compact(times) {
		active := []string{}
		for _, alert := range alerts {
			if alert.from <= time && time < alert.to && !slices.Contains(active, alert.text) {
				active = append(active, alert.text)
			}
		}
		if len(samples) == 0 || !slices.Equal(samples[len(samples)-1].value.([]string), active) {
			samples = append(samples, sample{time, active})
		}
	}
	return samples
}

// Clean makes one short line of a text.
func Clean(text string) string {
	text = strings.Map(func(letter rune) rune {
		if unicode.IsSpace(letter) {
			return ' '
		}
		if !unicode.IsPrint(letter) {
			return -1
		}
		return letter
	}, strings.ToValidUTF8(text, ""))
	text = strings.Join(strings.Fields(text), " ")
	if letters := []rune(text); len(letters) > mostText {
		text = string(letters[:mostText])
	}
	return text
}

func writeEntry(out *bufio.Writer, id uint32, entry entry) {
	kind := "string"
	switch entry.samples[0].value.(type) {
	case bool:
		kind = "boolean"
	case []string:
		kind = "string[]"
	}
	start := binary.LittleEndian.AppendUint32([]byte{0}, id)
	for _, text := range []string{entry.name, kind, metadata} {
		start = appendText(start, text)
	}
	writeRecord(out, 0, entry.samples[0].atUs, start)
	for _, sample := range entry.samples {
		var payload []byte
		switch value := sample.value.(type) {
		case string:
			payload = []byte(value)
		case bool:
			payload = []byte{0}
			if value {
				payload[0] = 1
			}
		case []string:
			payload = binary.LittleEndian.AppendUint32(nil, uint32(len(value)))
			for _, text := range value {
				payload = appendText(payload, text)
			}
		}
		writeRecord(out, id, sample.atUs, payload)
	}
}

func appendText(b []byte, text string) []byte {
	return append(binary.LittleEndian.AppendUint32(b, uint32(len(text))), text...)
}

// writeRecord takes the widest header there is: a few bytes more, and nothing to work out. Errors stay in the writer
// until it is flushed.
func writeRecord(out *bufio.Writer, id uint32, atUs int64, payload []byte) {
	header := binary.LittleEndian.AppendUint32([]byte{3 | 3<<2 | 7<<4}, id)
	header = binary.LittleEndian.AppendUint32(header, uint32(len(payload)))
	header = binary.LittleEndian.AppendUint64(header, uint64(max(atUs, 0)))
	_, _ = out.Write(header)
	_, _ = out.Write(payload)
}
