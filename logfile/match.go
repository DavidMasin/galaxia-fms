package logfile

import (
	"cmp"
	"math"
	"slices"
	"time"
)

// Which film shows an enable of a log. The time of day in a log is the robot's, and that clock can be wrong by seconds or
// by years. But it is wrong by the same for all of the log, and how long the robot was enabled is known on both sides. So
// the time that brings the most enables of the log onto films of the same length is taken to be the right one.

const (
	shortest = 1.0 // Seconds. The camera program makes no film of less.
	// By how much two lengths, or two starts, of the same enable can differ. The camera program asks twice a second
	// whether the robot is enabled; what the FMS heard from the robot itself is better.
	roughly   = 1.5
	precisely = 0.3
	// A robot's clock that is set is right within this.
	clockSet = 120.0
	// And without anything that confirms it, a film can be off by this against the log.
	clockAlone = 5.0
)

// Sure is how much a match is to be believed.
type Sure string

const (
	NoFilm Sure = ""
	Guess  Sure = "guess"
	Likely Sure = "likely"
	Yes    Sure = "sure"
)

// Span is a time that the robot was enabled in a film, in seconds since the film's start.
type Span struct {
	From, To float64
}

// Film is a recording that a log can belong to.
type Film struct {
	Id      string
	Started time.Time
	Seconds float64
	Enables []Span
}

// Place is where an enable of a log is in the films.
type Place struct {
	Film string
	// StartsAt is when the enable begins, in seconds since the film's start.
	StartsAt float64
	Sure     Sure
	Within   float64 // How many seconds it can be off.
}

// Join makes one of the times that are so close together that they are one film.
func Join(spans []Span) []Span {
	slices.SortFunc(spans, func(a, b Span) int { return cmp.Compare(a.From, b.From) })
	var joined []Span
	for _, span := range spans {
		if last := len(joined) - 1; last >= 0 && span.From-joined[last].To <= sameEnable.Seconds() {
			joined[last].To = max(joined[last].To, span.To)
			continue
		}
		joined = append(joined, span)
	}
	return joined
}

type pair struct {
	enable int
	off    float64 // The film's time less the log's, in seconds.
}

func seconds(at time.Time) float64 { return float64(at.UnixMicro()) / 1e6 }

// Match gives a place for every enable of a log.
func Match(found *Log, films []Film) []Place {
	places := make([]Place, len(found.Enables))
	start := func(enable Enable) float64 {
		if found.Clock == ClockNone {
			return float64(enable.StartUs) / 1e6
		}
		return seconds(found.Wall(enable.StartUs))
	}
	var pairs []pair
	for i, enable := range found.Enables {
		if enable.Seconds() < shortest || len(enable.Modes) == 0 {
			continue
		}
		for _, film := range films {
			for _, span := range film.Enables {
				if math.Abs(span.To-span.From-enable.Seconds()) <= roughly {
					pairs = append(pairs, pair{i, seconds(film.Started) + span.From - start(enable)})
				}
			}
		}
	}
	off, sure := found.vote(pairs)
	for i, enable := range found.Enables {
		at := start(enable) + off
		if sure == NoFilm {
			// Nothing has the same length. Only a clock that the robot was told can still say something.
			if found.Clock != ClockRobot && found.Clock != ClockField {
				continue
			}
		}
		nearest := math.Inf(1)
		for _, film := range films {
			from := at - seconds(film.Started) // In the film.
			for _, span := range film.Enables {
				if away := math.Abs(span.From - from); sure != NoFilm && away <= roughly && away < nearest {
					nearest = away
					places[i] = Place{film.Id, span.From, sure, roughly / 2}
					if math.Abs(span.To-span.From-enable.Seconds()) > roughly && sure == Yes {
						places[i].Sure = Likely
					}
				}
			}
			if places[i].Sure == NoFilm && from >= 0 && from < film.Seconds {
				places[i] = Place{film.Id, from, Guess, clockAlone}
				if sure != NoFilm {
					places[i].Sure, places[i].Within = weaker(sure), roughly
				}
			}
		}
	}
	return places
}

// vote finds by how much a log's clock is off: the time that most enables agree on.
func (found *Log) vote(pairs []pair) (off float64, sure Sure) {
	slices.SortFunc(pairs, func(a, b pair) int { return cmp.Compare(a.off, b.off) })
	near := func(off float64) bool {
		return (found.Clock == ClockRobot || found.Clock == ClockField) && math.Abs(off) <= clockSet
	}
	best, bestCount, candidates := 0.0, 0, 0
	in := map[int]int{}
	from := 0
	for to, last := range pairs {
		for in[last.enable]++; last.off-pairs[from].off > roughly; from++ {
			if in[pairs[from].enable]--; in[pairs[from].enable] == 0 {
				delete(in, pairs[from].enable)
			}
		}
		middle := pairs[(from+to)/2].off
		score := float64(len(in))
		if near(middle) {
			score += 1.5 // One that agrees with the clock is worth more than two that do not.
		}
		switch {
		case score > best || score == best && found.Clock != ClockNone && math.Abs(middle) < math.Abs(off):
			if math.Abs(middle-off) > roughly || best == 0 {
				candidates = 1
			}
			best, bestCount, off = score, len(in), middle
		case score == best && math.Abs(middle-off) > roughly:
			candidates++
		}
	}
	switch {
	case bestCount == 0:
		return 0, NoFilm
	// By chance some lengths agree when there are many films, but not many at the same time.
	case near(off) && (bestCount >= 2 || math.Abs(off) <= clockAlone):
		return off, Yes
	case near(off):
		return off, Likely
	case candidates > 1: // Two times fit as well as each other.
		return 0, NoFilm
	case bestCount >= 4:
		return off, Yes
	case bestCount == 3:
		return off, Likely
	}
	return off, Guess
}

// Refine makes a place better with what the robot itself said while the film was made.
func (place Place) Refine(enable Enable, spans []Span) Place {
	nearest := math.Max(place.Within, roughly)
	refined := place
	for _, span := range spans {
		away := math.Abs(span.From - place.StartsAt)
		if away > nearest {
			continue
		}
		differs := math.Abs(span.To - span.From - enable.Seconds())
		if differs > roughly {
			continue
		}
		nearest = away
		refined.StartsAt, refined.Within = span.From, 0.1
		if refined.Sure = place.Sure; differs <= precisely && place.Sure == Guess {
			refined.Sure = Likely
		}
	}
	return refined
}

// weaker is for a film that shows the time, without an enable in it that begins with the log's.
func weaker(sure Sure) Sure {
	if sure == Yes {
		return Likely
	}
	return Guess
}
