// Getting from one match to the next with few presses: playing again with the same teams, bypassing the stations
// nobody is in, and putting a team on the field that is not in the team list yet. None of it starts a match.

package field

import (
	"errors"
	"fmt"
	"github.com/DavidMasin/galaxia-fms/model"
	"strings"
	"time"
)

// TeamsNotListedError says which teams cannot be put on the field because they are not in the team list.
type TeamsNotListedError struct {
	Teams []int
}

func (err *TeamsNotListedError) Error() string {
	if len(err.Teams) == 1 {
		return fmt.Sprintf("Team %d is not in the team list.", err.Teams[0])
	}
	return fmt.Sprintf("Teams %s are not in the team list.", joinInts(err.Teams))
}

func joinInts(numbers []int) string {
	texts := make([]string, len(numbers))
	for i, number := range numbers {
		texts[i] = fmt.Sprint(number)
	}
	return strings.Join(texts, ", ")
}

// playedMatch is what is remembered of the last test or practice match that ran, to play it again.
type playedMatch struct {
	matchType model.MatchType
	longName  string
	teams     [6]int
}

func matchTeams(match *model.Match) [6]int {
	return [6]int{match.Red1, match.Red2, match.Red3, match.Blue1, match.Blue2, match.Blue3}
}

func setMatchTeams(match *model.Match, teams [6]int) {
	match.Red1, match.Red2, match.Red3 = teams[0], teams[1], teams[2]
	match.Blue1, match.Blue2, match.Blue3 = teams[3], teams[4], teams[5]
}

// canPlayAgain reports whether matches of the type may be repeated at will: a qualification or playoff match belongs
// to a schedule and is played again by loading it.
func canPlayAgain(matchType model.MatchType) bool {
	return matchType == model.Test || matchType == model.Practice
}

// rememberPlayedMatch keeps the match that has just started, for LoadSameTeams.
func (arena *Arena) rememberPlayedMatch() {
	match := arena.CurrentMatch
	if !canPlayAgain(match.Type) {
		arena.lastPlayed = nil
		return
	}
	arena.lastPlayed = &playedMatch{matchType: match.Type, longName: match.LongName, teams: matchTeams(match)}
}

// SameTeams returns the teams that LoadSameTeams would put on the field, or nothing when there is no match to repeat.
func (arena *Arena) SameTeams() []int {
	teams := []int{}
	if arena.lastPlayed != nil {
		for _, team := range arena.lastPlayed.teams {
			if team != 0 {
				teams = append(teams, team)
			}
		}
	}
	return teams
}

// LoadSameTeams loads another match with the teams of the last test or practice match that ran, in the same stations.
// The stations nobody was in are bypassed again, as somebody did before that match; a station with a team never is,
// so its robot has to be there. A practice match is repeated as a new practice match, so both results are kept.
func (arena *Arena) LoadSameTeams() error {
	if arena.PracticeLoaded() && arena.MatchState == PreMatch {
		return arena.loadPractice()
	}
	if len(arena.SameTeams()) == 0 {
		return errors.New("there is no test or practice match to play again")
	}
	if arena.MatchState != PreMatch {
		return errors.New("cannot load a match while there is one still in progress or with results pending")
	}
	last := *arena.lastPlayed
	match := &model.Match{Type: model.Test, ShortName: "T", LongName: last.longName}
	if last.matchType == model.Practice {
		var err error
		if match, err = arena.newPracticeMatch(); err != nil {
			return err
		}
	}
	setMatchTeams(match, last.teams)
	if match.Type == model.Practice {
		if err := arena.Database.CreateMatch(match); err != nil {
			return err
		}
	}
	return arena.loadWithEmptyStationsBypassed(match)
}

// ReloadTestMatch puts the teams of the test match on the field into a new one, as after a false start.
func (arena *Arena) ReloadTestMatch() error {
	if arena.PracticeLoaded() {
		return arena.loadPractice()
	}
	current := arena.CurrentMatch
	if current.Type != model.Test {
		return errors.New("this is not a test match")
	}
	match := &model.Match{Type: model.Test, ShortName: "T", LongName: current.LongName}
	setMatchTeams(match, matchTeams(current))
	if matchTeams(current) == [6]int{} {
		return arena.LoadMatch(match)
	}
	return arena.loadWithEmptyStationsBypassed(match)
}

func (arena *Arena) loadWithEmptyStationsBypassed(match *model.Match) error {
	if err := arena.LoadMatch(match); err != nil {
		return err
	}
	return arena.BypassEmptyStations()
}

// newPracticeMatch returns a practice match without teams, numbered after every practice match there is. It is not
// stored yet.
func (arena *Arena) newPracticeMatch() (*model.Match, error) {
	practiceMatches, err := arena.Database.GetMatchesByType(model.Practice, true)
	if err != nil {
		return nil, err
	}
	typeOrder := 1
	if len(practiceMatches) > 0 {
		typeOrder = practiceMatches[len(practiceMatches)-1].TypeOrder + 1
	}
	match := &model.Match{
		Type:      model.Practice,
		TypeOrder: typeOrder,
		Time:      time.Now(),
		ShortName: fmt.Sprintf("P%d", typeOrder),
		LongName:  fmt.Sprintf("Practice %d", typeOrder),
		Status:    model.MatchScheduled,
	}
	match.TbaMatchKey.CompLevel = "p"
	match.TbaMatchKey.MatchNumber = typeOrder
	return match, nil
}

// BypassEmptyStations bypasses the stations of the game that have no team, before a match. A station with a team is
// left as it is, also when its robot is not there: leaving out a team is decided for that team.
func (arena *Arena) BypassEmptyStations() error {
	if arena.MatchState != PreMatch {
		return errors.New("empty stations are bypassed before a match")
	}
	for _, stationId := range arena.activeStationIds() {
		if station := arena.AllianceStations[stationId]; station.Team == nil {
			station.Bypass = true
		}
	}
	arena.ArenaStatusNotifier.Notify()
	return nil
}
