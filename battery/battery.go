// Package battery keeps the robot's batteries: which one is in the robot, what each did in every recording, how tired it
// seems, and which to take next. It knows the robot only through package robotdata, and it only advises: nothing here stops
// or enables a robot, and nothing that moves may go by it.
package battery

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
)

const (
	mostBatteries = 200
	mostUses      = 20000 // The oldest go first; that is years of practice.
	mostStints    = 20000
)

var (
	// ErrNoBattery means that there is none by that id.
	ErrNoBattery = errors.New("there is no such battery")
	// ErrNoUse means that nothing is known about a recording.
	ErrNoUse     = errors.New("nothing is known about this recording's battery")
	errNameTaken = errors.New("there is a battery with this name already")
)

// Battery is one battery as people know it.
type Battery struct {
	Id      string     `json:"id"`
	Name    string     `json:"name"`
	Note    string     `json:"note"`
	Bought  string     `json:"bought"` // The month, as 2025-01, or empty.
	Team    int        `json:"team"`   // Whose robot was read when it was added; 0 if none.
	Aside   bool       `json:"aside"`  // Not to be taken for now, as it is being looked at.
	Retired bool       `json:"retired"`
	Charged *time.Time `json:"chargedAt"` // When somebody last said that it is full.
}

// stint is a time that a battery was in the robot. To is nil while it still is.
type stint struct {
	Battery string     `json:"battery"`
	Team    int        `json:"team"`
	From    time.Time  `json:"from"`
	To      *time.Time `json:"to"`
	By      string     `json:"by"`
}

// Use is what a battery did in one recording. What the recording does not say is null.
type Use struct {
	Recording string    `json:"recording"`
	Battery   string    `json:"battery"` // Empty if nobody said which one it was.
	ByHand    bool      `json:"byHand"`  // Somebody said it of this very recording.
	Team      int       `json:"team"`
	Started   time.Time `json:"started"`
	Seconds   float64   `json:"seconds"` // That the robot was enabled.
	Start     *float64  `json:"start"`   // The voltage before the robot drew much.
	Low       *float64  `json:"low"`
	Load      *float64  `json:"load"` // It was at or below this for a twentieth of the time.
	MilliOhm  *float64  `json:"milliOhm"`
}

// drop is how far the voltage went down under load.
func (use *Use) drop() (float64, bool) {
	if use.Start == nil || use.Load == nil {
		return 0, false
	}
	return max(*use.Start-*use.Load, 0), true
}

// kept is what is in the file.
type kept struct {
	Next      int        `json:"next"` // The next battery's id. An id is on a printed label, so it is never given twice.
	Batteries []*Battery `json:"batteries"`
	Stints    []*stint   `json:"stints"` // Oldest first.
	Uses      []*Use     `json:"uses"`   // Oldest first.
	// The last voltage of the robot at rest, to notice another battery after Galaxia was closed too.
	Rest map[int]rest `json:"rest"`
}

type rest struct {
	Volts float64   `json:"volts"`
	At    time.Time `json:"at"`
	Long  bool      `json:"long"` // It had rested for a while, so it will not rise much more by itself.
}

func (keeper *Keeper) load() {
	keeper.kept = kept{Next: 1, Rest: map[int]rest{}}
	data, err := os.ReadFile(keeper.path)
	if errors.Is(err, os.ErrNotExist) {
		return
	}
	read := kept{Next: 1, Rest: map[int]rest{}}
	if err == nil {
		err = json.Unmarshal(data, &read)
	}
	if err != nil {
		// What people entered must not be written over because one byte of it is wrong.
		aside := keeper.path + "." + keeper.now().Format("20060102-150405") + ".broken"
		log.Printf("The batteries cannot be read, so they start empty. The file is kept as %s: %v", aside, err)
		if err = os.Rename(keeper.path, aside); err != nil {
			log.Printf("The file of the batteries cannot be set aside, so changes are not saved: %v", err)
			keeper.path = ""
		}
		return
	}
	if read.Rest == nil {
		read.Rest = map[int]rest{}
	}
	keeper.kept = read
}

// save writes the file as a whole, so that a power cut leaves the old one or the new one. The mutex is held.
func (keeper *Keeper) save() error {
	if keeper.path == "" {
		return errors.New("the batteries cannot be saved; Galaxia's log says why")
	}
	if extra := len(keeper.kept.Uses) - mostUses; extra > 0 {
		keeper.kept.Uses = slices.Clone(keeper.kept.Uses[extra:])
	}
	if extra := len(keeper.kept.Stints) - mostStints; extra > 0 {
		keeper.kept.Stints = slices.Clone(keeper.kept.Stints[extra:])
	}
	data, err := json.Marshal(keeper.kept)
	if err == nil {
		err = os.MkdirAll(filepath.Dir(keeper.path), 0o755)
	}
	if err == nil {
		err = os.WriteFile(keeper.path+".new", data, 0o644)
	}
	if err == nil {
		err = os.Rename(keeper.path+".new", keeper.path)
	}
	if err != nil {
		return fmt.Errorf("the batteries cannot be saved: %w", err)
	}
	return nil
}

func (keeper *Keeper) find(id string) *Battery {
	for _, battery := range keeper.kept.Batteries {
		if battery.Id == id {
			return battery
		}
	}
	return nil
}

func (keeper *Keeper) nameOf(id string) string {
	if battery := keeper.find(id); battery != nil {
		return battery.Name
	}
	return ""
}

// open is the stint that goes on in a team's robot, or nil.
func (keeper *Keeper) open(team int) *stint {
	for _, stint := range slices.Backward(keeper.kept.Stints) {
		if stint.Team == team && stint.To == nil {
			return stint
		}
	}
	return nil
}

func (keeper *Keeper) checkName(name, except string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" || len([]rune(name)) > 30 {
		return "", errors.New("a battery needs a name or a number of at most 30 letters")
	}
	for _, battery := range keeper.kept.Batteries {
		if battery.Id != except && strings.EqualFold(battery.Name, name) {
			return "", errNameTaken
		}
	}
	return name, nil
}

// Add adds a battery.
func (keeper *Keeper) Add(name string) (Battery, error) {
	keeper.mutex.Lock()
	defer keeper.mutex.Unlock()
	name, err := keeper.checkName(name, "")
	if err != nil {
		return Battery{}, err
	}
	if len(keeper.kept.Batteries) >= mostBatteries {
		return Battery{}, fmt.Errorf("at most %d batteries can be kept", mostBatteries)
	}
	battery := &Battery{Id: strconv.Itoa(keeper.kept.Next), Name: name, Team: keeper.robot.Team()}
	keeper.kept.Next++
	keeper.kept.Batteries = append(keeper.kept.Batteries, battery)
	return *battery, keeper.save()
}

// Change is what is to change about a battery; what is nil stays.
type Change struct {
	Name    *string `json:"name"`
	Note    *string `json:"note"`
	Bought  *string `json:"bought"`
	Aside   *bool   `json:"aside"`
	Retired *bool   `json:"retired"`
	Charged *bool   `json:"charged"` // It is full now, or nobody knows.
}

// Change changes what people say about a battery.
func (keeper *Keeper) Change(id string, change Change) error {
	keeper.mutex.Lock()
	defer keeper.mutex.Unlock()
	battery := keeper.find(id)
	if battery == nil {
		return ErrNoBattery
	}
	next := *battery
	if change.Name != nil {
		name, err := keeper.checkName(*change.Name, id)
		if err != nil {
			return err
		}
		next.Name = name
	}
	if change.Note != nil {
		if next.Note = strings.TrimSpace(*change.Note); len([]rune(next.Note)) > 500 {
			return errors.New("a note has at most 500 letters")
		}
	}
	if change.Bought != nil {
		if next.Bought = strings.TrimSpace(*change.Bought); next.Bought != "" {
			if _, err := time.Parse("2006-01", next.Bought); err != nil {
				return errors.New("the month it was bought is written as 2025-01")
			}
		}
	}
	if change.Aside != nil {
		next.Aside = *change.Aside
	}
	if change.Retired != nil {
		next.Retired = *change.Retired
	}
	if change.Charged != nil {
		next.Charged = nil
		if *change.Charged {
			now := keeper.now().UTC()
			next.Charged = &now
		}
	}
	*battery = next
	return keeper.save()
}

// Delete forgets a battery. What its recordings showed stays, as that of a battery nobody named.
func (keeper *Keeper) Delete(id string) error {
	keeper.mutex.Lock()
	defer keeper.mutex.Unlock()
	if keeper.find(id) == nil {
		return ErrNoBattery
	}
	keeper.kept.Batteries = slices.DeleteFunc(keeper.kept.Batteries, func(one *Battery) bool { return one.Id == id })
	keeper.kept.Stints = slices.DeleteFunc(keeper.kept.Stints, func(one *stint) bool { return one.Battery == id })
	for _, use := range keeper.kept.Uses {
		if use.Battery == id {
			use.Battery, use.ByHand = "", false
		}
	}
	return keeper.save()
}

// PutIn says which battery is in the robot, or with an empty id that none is. Without a time it is since the question about
// it came up, or since now.
func (keeper *Keeper) PutIn(id, by string, since time.Time) error {
	now := keeper.now().UTC()
	status := keeper.robot.Status()
	keeper.mutex.Lock()
	defer keeper.mutex.Unlock()
	if id != "" && keeper.find(id) == nil {
		return ErrNoBattery
	}
	if since.After(now) {
		return errors.New("a battery cannot be put in later than now")
	}
	team := status.Team
	open := keeper.open(team)
	if open != nil && open.Battery == id {
		// It was not changed, or came back from the charger.
		return keeper.same()
	}
	if since.IsZero() {
		since = now
		if question := keeper.question; question != nil && question.team == team {
			since = question.At
		} else if open == nil && status.Recording != nil {
			since = status.Recording.Started // It was in there already when somebody thought of saying so.
		}
	}
	since = since.UTC()
	// A battery is in one place: it leaves whatever robot it was in. And no stint goes back over the one before.
	for _, one := range keeper.kept.Stints {
		if one.Team == team && one.To != nil && since.Before(*one.To) {
			since = *one.To
		}
	}
	for _, one := range keeper.kept.Stints {
		if one.To == nil && (one.Team == team || one.Battery == id) {
			if since.Before(one.From) {
				since = one.From
			}
			end := since
			one.To = &end
		}
	}
	keeper.kept.Stints = slices.DeleteFunc(keeper.kept.Stints, func(one *stint) bool {
		return one.To != nil && !one.To.After(one.From) // Nothing was done in it; the last word counts.
	})
	if id != "" {
		if battery := keeper.find(id); battery.Team == 0 {
			battery.Team = team // It was added before anybody knew whose robot this is.
		}
		keeper.kept.Stints = append(keeper.kept.Stints, &stint{Battery: id, Team: team, From: since, By: by})
	}
	for _, use := range keeper.kept.Uses {
		if use.Team == team && !use.ByHand && !use.Started.Before(since) {
			use.Battery = id
		}
	}
	keeper.settle()
	if keeper.bus != nil {
		keeper.bus.Publish("robot.battery_changed", map[string]any{
			"team": team, "battery": id, "name": keeper.nameOf(id),
		})
	}
	return keeper.save()
}

// Same says that the battery in the robot was not changed, and that the advice about it was heard.
func (keeper *Keeper) Same() error {
	keeper.mutex.Lock()
	defer keeper.mutex.Unlock()
	return keeper.same()
}

func (keeper *Keeper) same() error {
	keeper.settle()
	return keeper.save()
}

// settle ends the question and the advice, which are about the battery before. The mutex is held.
func (keeper *Keeper) settle() {
	keeper.question = nil
	keeper.watched.settle()
	keeper.setAdvice(Advice{})
}

// Assign says which battery a recording was made with.
func (keeper *Keeper) Assign(recording, id string) error {
	keeper.mutex.Lock()
	defer keeper.mutex.Unlock()
	if id != "" && keeper.find(id) == nil {
		return ErrNoBattery
	}
	for _, use := range keeper.kept.Uses {
		if use.Recording == recording {
			use.Battery, use.ByHand = id, true
			return keeper.save()
		}
	}
	return ErrNoUse
}

// batteryAt is the battery that was in a team's robot at a time, or empty. The mutex is held.
func (keeper *Keeper) batteryAt(team int, at time.Time) string {
	for _, one := range slices.Backward(keeper.kept.Stints) {
		if one.Team == team && !at.Before(one.From) && (one.To == nil || at.Before(*one.To)) {
			return one.Battery
		}
	}
	return ""
}
