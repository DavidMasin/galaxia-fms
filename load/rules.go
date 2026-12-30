package load

import "time"

const (
	// Bytes a second for uploads while nothing else needs the connection and nobody has measured it.
	freeRate = 2_000_000
	// Of a connection that was measured, uploads take this much, so that people can still use it.
	freeShare = 0.6
	// While a robot may be moving, the rest is for whoever drives it from elsewhere, or watches.
	enabledShare = 0.25

	// During a stream uploads begin slowly, and only after a while in which the stream shows how it does alone.
	streamAlone  = time.Minute
	leastRate    = 30_000
	firstRate    = 60_000
	mostInStream = 250_000
	growEvery    = 10 * time.Second
	growBy       = 1.1
	// After trouble the uploads stop for this long, and twice as long when it comes back soon.
	pauseAfterTrouble = time.Minute
	longestPause      = 15 * time.Minute
	troubleIsBack     = 5 * time.Minute
	// They stay below the rate at which the trouble came, for the rest of the stream.
	belowTrouble = 0.7

	// Enables follow each other quickly, and work that begins between two of them is seldom finished.
	quietBeforeCopy = 10 * time.Second
)

// facts is what is known at one moment.
type facts struct {
	recording, enabled bool

	live       bool
	unknown    bool // OBS is open, and nothing says whether it streams.
	obsRecords bool
	testing    bool    // The livestream program measures the connection, or tries everything.
	trouble    string  // What the stream suffers from now; empty when it is well.
	wantedBits float64 // What the stream sends a second.
	lineBits   float64 // What the connection was measured to take; 0 when nobody measured.
}

// rules turns facts into what may run. It remembers how the stream took the uploads so far.
type rules struct {
	busyAt time.Time // When something last kept copying from running.

	// Of the stream that goes on. A rate of 0: none does.
	rate    float64
	most    float64
	grown   time.Time
	until   time.Time // Nothing is uploaded before then.
	pause   time.Duration
	suffers bool
}

func (rules *rules) next(now time.Time, facts facts) State {
	state := State{Streaming: facts.live || facts.unknown, Recording: facts.recording, Enabled: facts.enabled}
	if state.Streaming || facts.recording || facts.enabled || facts.obsRecords || facts.testing {
		rules.busyAt = now
	}
	state.MayCopy = rules.busyAt.IsZero() || now.Sub(rules.busyAt) >= quietBeforeCopy

	free := float64(freeRate)
	if facts.lineBits > 0 {
		free = max(leastRate, freeShare*facts.lineBits/8)
	}
	rate := free
	if facts.enabled {
		rate *= enabledShare
	}
	switch {
	case facts.live:
		inStream, why := rules.inStream(now, facts)
		rate, state.Why = min(rate, inStream), why
	case facts.unknown:
		rate = min(rate, leastRate)
		state.Why = "OBS is open, and only the livestream program can say whether it streams. Until it runs, films are not " +
			"made smaller, and uploads are slow. Start it, or close OBS."
	case facts.testing:
		rate, state.Why = 0, "The livestream is being tested. Uploads go on afterwards."
	case facts.recording || facts.enabled:
		state.Why = "Films are made smaller after the recording."
	case facts.obsRecords:
		state.Why = "OBS records. Films are made smaller afterwards."
	}
	if !facts.live && !facts.unknown {
		// The next stream may be on another connection, so it begins anew. One that nobody can see now may still go on.
		*rules = newRules(rules.busyAt)
	}
	state.BytesPerSecond = int64(rate)
	return state
}

func newRules(busyAt time.Time) rules { return rules{busyAt: busyAt} }

// inStream is how fast uploads may be beside a stream, and what to say of it.
func (rules *rules) inStream(now time.Time, facts facts) (float64, string) {
	if rules.rate == 0 {
		rules.rate, rules.most, rules.until = firstRate, mostInStream, now.Add(streamAlone)
	}
	if facts.trouble != "" {
		if !rules.suffers {
			if rules.pause > 0 && now.Sub(rules.until) < troubleIsBack {
				rules.pause = min(longestPause, 2*rules.pause)
			} else {
				rules.pause = pauseAfterTrouble
			}
			if now.After(rules.until) {
				// Whether or not the uploads were the reason, less of them cannot hurt.
				rules.most = max(leastRate, belowTrouble*rules.rate)
				rules.rate = max(leastRate, rules.rate/2)
			}
		}
		rules.suffers, rules.until = true, now.Add(rules.pause)
		return 0, "The livestream has trouble: " + facts.trouble + " Uploads wait until it is well again."
	}
	rules.suffers = false
	const smaller = " Films are made smaller after it."
	if now.Before(rules.until) {
		rules.grown = now
		return 0, "The livestream goes first. Uploads wait a little." + smaller
	}
	most := rules.most
	if facts.lineBits > 0 {
		spare := (facts.lineBits - 1.5*facts.wantedBits) / 8 / 2
		if spare < leastRate {
			return 0, "The internet carries the livestream and little more, so uploads wait until it ends." + smaller
		}
		most = min(most, spare)
	}
	if now.Sub(rules.grown) >= growEvery {
		rules.rate, rules.grown = min(most, growBy*rules.rate), now
	}
	return min(rules.rate, most), "Uploads are slow during the livestream." + smaller
}
