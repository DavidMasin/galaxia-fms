// The self-serve practice queue: teams put themselves in line from a phone, and the operator turns the front of the
// line into the next practice match. The matches it makes are ordinary practice matches, appended after any
// practice schedule there is, so match play, the queueing display and the logs treat them like any other.

package field

import (
	"fmt"
	"github.com/DavidMasin/galaxia-fms/model"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	// MaxQueueEntries keeps a page anyone on the network can open from filling the queue without end.
	MaxQueueEntries = 60
	// MaxQueueNoteLength is how long a note on an entry may be, in characters.
	MaxQueueNoteLength = 40
	// maxTeamNumber is the largest team number the queue accepts.
	maxTeamNumber = 99999
)

// QueueEntries returns the queue in the order it will be played.
func (arena *Arena) QueueEntries() ([]model.QueueEntry, error) {
	return arena.Database.GetQueueEntries()
}

// JoinQueue puts a team at the back of the queue. A team can be in the queue once.
func (arena *Arena) JoinQueue(teamId int, note string) (*model.QueueEntry, error) {
	if teamId < 1 || teamId > maxTeamNumber {
		return nil, fmt.Errorf("%d is not a team number", teamId)
	}
	note = strings.Join(strings.Fields(note), " ")
	if utf8.RuneCountInString(note) > MaxQueueNoteLength {
		note = string([]rune(note)[:MaxQueueNoteLength])
	}
	entries, err := arena.QueueEntries()
	if err != nil {
		return nil, err
	}
	for i, entry := range entries {
		if entry.TeamId == teamId {
			return nil, fmt.Errorf("team %d is already in the queue, number %d in line", teamId, i+1)
		}
	}
	if len(entries) >= MaxQueueEntries {
		return nil, fmt.Errorf("the queue is full (%d teams)", MaxQueueEntries)
	}
	entry := &model.QueueEntry{TeamId: teamId, Note: note, JoinedAt: time.Now(), Position: nextQueuePosition(entries)}
	if err = arena.Database.CreateQueueEntry(entry); err != nil {
		return nil, err
	}
	arena.PracticeQueueNotifier.Notify()
	return entry, nil
}

// LeaveQueue takes an entry out of the queue.
func (arena *Arena) LeaveQueue(id int) error {
	entry, err := arena.Database.GetQueueEntryById(id)
	if err != nil {
		return err
	}
	if entry == nil {
		return fmt.Errorf("that entry is no longer in the queue")
	}
	if err = arena.Database.DeleteQueueEntry(id); err != nil {
		return err
	}
	arena.PracticeQueueNotifier.Notify()
	return nil
}

// MoveQueueEntry moves an entry one place towards the front (up) or the back of the queue.
func (arena *Arena) MoveQueueEntry(id int, up bool) error {
	entries, err := arena.QueueEntries()
	if err != nil {
		return err
	}
	for i := range entries {
		if entries[i].Id != id {
			continue
		}
		j := i + 1
		if up {
			j = i - 1
		}
		if j < 0 || j >= len(entries) {
			return nil
		}
		// Positions are renumbered so that a swap always changes the order, even if two entries shared one.
		entries[i], entries[j] = entries[j], entries[i]
		return arena.saveQueueOrder(entries)
	}
	return fmt.Errorf("that entry is no longer in the queue")
}

// QueueMatchSize is how many teams a match of the active game takes: one per station it uses.
func (arena *Arena) QueueMatchSize() int {
	return len(arena.activeStationIds())
}

// MakeQueueMatch makes a practice match from the first teams in the queue, at most one per station of the active
// game, and takes them out of the queue; with rejoin they go to the back of it instead. Teams are spread across the
// alliances: the first to the first alliance's first station, the second to the second alliance's, and so on. If
// nothing but the test match is on the field, the new match is loaded.
func (arena *Arena) MakeQueueMatch(teamCount int, rejoin bool) (*model.Match, error) {
	stations := arena.queueStationOrder()
	if len(stations) == 0 {
		return nil, fmt.Errorf("the active game has no stations")
	}
	if teamCount < 1 || teamCount > len(stations) {
		teamCount = len(stations)
	}
	entries, err := arena.QueueEntries()
	if err != nil {
		return nil, err
	}
	if len(entries) == 0 {
		return nil, fmt.Errorf("no teams are waiting in the queue")
	}
	teamCount = min(teamCount, len(entries))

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
	for i := 0; i < teamCount; i++ {
		setMatchTeam(match, stations[i], entries[i].TeamId)
	}
	if err = arena.Database.CreateMatch(match); err != nil {
		return nil, err
	}

	played, waiting := entries[:teamCount], entries[teamCount:]
	if rejoin {
		err = arena.saveQueueOrder(append(append([]model.QueueEntry{}, waiting...), played...))
	} else {
		for _, entry := range played {
			if err = arena.Database.DeleteQueueEntry(entry.Id); err != nil {
				break
			}
		}
		arena.PracticeQueueNotifier.Notify()
	}
	if err != nil {
		return match, err
	}

	if arena.CurrentMatch.Type == model.Test && arena.MatchState == PreMatch {
		if err = arena.LoadMatch(match); err != nil {
			return match, err
		}
	}
	return match, nil
}

// queueStationOrder returns the stations of the active game in the order queued teams fill them: the first station of
// each alliance, then the second of each, and so on.
func (arena *Arena) queueStationOrder() []string {
	var byAlliance [][]string
	for allianceIndex := range fieldStationIds {
		byAlliance = append(byAlliance, arena.AllianceStationIds(allianceIndex))
	}
	var stations []string
	for position := 0; position < fieldAllianceMaxSize; position++ {
		for _, ids := range byAlliance {
			if position < len(ids) {
				stations = append(stations, ids[position])
			}
		}
	}
	return stations
}

// saveQueueOrder numbers the entries' positions in the order given and notifies the queue's listeners.
func (arena *Arena) saveQueueOrder(entries []model.QueueEntry) error {
	for i := range entries {
		if entries[i].Position == i+1 {
			continue
		}
		entries[i].Position = i + 1
		if err := arena.Database.UpdateQueueEntry(&entries[i]); err != nil {
			return err
		}
	}
	arena.PracticeQueueNotifier.Notify()
	return nil
}

func nextQueuePosition(entries []model.QueueEntry) int {
	if len(entries) == 0 {
		return 1
	}
	return entries[len(entries)-1].Position + 1
}

// setMatchTeam puts a team in the given station of a stored match.
func setMatchTeam(match *model.Match, stationId string, teamId int) {
	switch stationId {
	case "R1":
		match.Red1 = teamId
	case "R2":
		match.Red2 = teamId
	case "R3":
		match.Red3 = teamId
	case "B1":
		match.Blue1 = teamId
	case "B2":
		match.Blue2 = teamId
	case "B3":
		match.Blue3 = teamId
	}
}

// practiceQueueMessage is what the queue's listeners are sent: the entries in order, and how many teams a match of the
// active game takes, so that a screen can say which match a waiting team is likely to be in.
type practiceQueueMessage struct {
	Entries   []model.QueueEntry
	MatchSize int
}

func (arena *Arena) generatePracticeQueueMessage() any {
	entries, err := arena.QueueEntries()
	if err != nil || entries == nil {
		entries = []model.QueueEntry{}
	}
	return &practiceQueueMessage{Entries: entries, MatchSize: arena.QueueMatchSize()}
}
