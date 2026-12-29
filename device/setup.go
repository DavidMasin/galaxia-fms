// Setting devices up from the Field electronics page: giving a channel a job, giving a device the jobs another one
// has, and letting a new board take over from a broken one. Everything ends up in the binding set, which the
// Bindings page edits too. What concerns the Lighting page is done by the arena, which knows both.

package device

import (
	"errors"
	"fmt"
	"github.com/DavidMasin/galaxia-fms/model"
	"log"
	"maps"
	"slices"
	"strconv"
	"strings"
)

// UpdateBindings changes the binding set in force and saves it, in one step, so that nothing saved meanwhile is
// lost. Unlike SaveBindings it accepts a set that has errors, as long as the change adds none: a binding that has
// stopped fitting its device must not keep every other device from being set up.
func (m *Manager) UpdateBindings(edit func(set *BindingSet, env Environment) error) error {
	m.storeMu.Lock()
	work, err := m.updateBindings(edit)
	m.storeMu.Unlock()
	m.run(work)
	return err
}

func (m *Manager) updateBindings(edit func(set *BindingSet, env Environment) error) (deferredWork, error) {
	m.mu.Lock()
	game, profile, db, env, loadError := m.game, m.profile, m.db, m.environment(), m.loadError
	set := m.source.Clone()
	m.mu.Unlock()
	switch {
	case game == nil:
		return deferredWork{}, fmt.Errorf("there is no active game")
	case loadError != "":
		// Saving now would replace a set that somebody may still want to repair.
		return deferredWork{}, fmt.Errorf("%s; repair them on the Bindings page first", loadError)
	}
	before := compile(set, env, nil).problems.Errors()
	if err := edit(set, env); err != nil {
		return deferredWork{}, err
	}
	var added Problems
	for _, problem := range compile(set, env, nil).problems.Errors() {
		if !slices.Contains(before, problem) {
			added = append(added, problem)
		}
	}
	if len(added) > 0 {
		messages := make([]string, len(added))
		for i, problem := range added {
			messages[i] = problem.Message
		}
		return deferredWork{}, errors.New(strings.Join(messages, "; "))
	}
	return m.storeBindings(db, game, profile, set)
}

// removeChannel takes every binding of a channel out of the set.
func (set *BindingSet) removeChannel(ref ChannelRef) {
	set.Inputs = slices.DeleteFunc(set.Inputs, func(input *InputBinding) bool {
		return input.Device == ref.Device && input.Channel == ref.Channel
	})
	set.Outputs = slices.DeleteFunc(set.Outputs, func(output *OutputBinding) bool {
		return output.Device == ref.Device && output.Channel == ref.Channel
	})
}

// freeID returns an id no binding of the set has: the device and the channel, with a number if that is taken.
func (set *BindingSet) freeID(ref ChannelRef) string {
	taken := make(map[string]bool)
	for _, input := range set.Inputs {
		taken[input.ID] = true
	}
	for _, output := range set.Outputs {
		taken[output.ID] = true
	}
	base := ref.Device + "." + ref.Channel
	if len(base) > 60 {
		base = base[:60]
	}
	id := base
	for n := 2; taken[id]; n++ {
		id = base + "-" + strconv.Itoa(n)
	}
	return id
}

// JobsFor lists the jobs a channel of a device can have now.
func (m *Manager) JobsFor(ref ChannelRef) ([]Job, error) {
	m.mu.Lock()
	dev, place := m.devices[ref.Device], ""
	if dev != nil {
		place = dev.record.Place
	}
	env := m.environment()
	m.mu.Unlock()
	switch {
	case dev == nil:
		return nil, fmt.Errorf("there is no device %q", ref.Device)
	case dev.builtIn:
		return nil, fmt.Errorf("the PLC is set up in Settings and on the Bindings page")
	case env.Manifests[ref.Device] == nil:
		return nil, fmt.Errorf("device %q has not said yet what it has", ref.Device)
	}
	manifest := *env.Manifests[ref.Device]
	if known := placeID(place, env); known != "" {
		manifest.Place = known // People know better than the device where they put it.
	}
	return JobsFor(&manifest, ref.Channel, env)
}

// placeID finds the station or the alliance that a place in people's words names, such as "Station R2" or "Red
// side", or returns nothing.
func placeID(place string, env Environment) string {
	words := strings.Fields(strings.ToLower(place))
	for _, station := range env.Stations {
		if slices.Contains(words, strings.ToLower(station)) {
			return station
		}
	}
	if env.Game != nil {
		for _, alliance := range env.Game.Alliances.List {
			if slices.Contains(words, strings.ToLower(alliance.Name)) || slices.Contains(words, alliance.ID) {
				return alliance.ID
			}
		}
	}
	return ""
}

// SetJob gives a channel a job, in place of whatever its bindings did before. The job lights is not made of
// bindings; the arena gives it.
func (m *Manager) SetJob(ref ChannelRef, jobID string, answers JobAnswers) error {
	answers = maps.Clone(answers)
	if answers == nil {
		answers = JobAnswers{}
	}
	err := m.UpdateBindings(func(set *BindingSet, env Environment) error {
		manifest := env.Manifests[ref.Device]
		channel := manifest.Channel(ref.Channel)
		if channel == nil {
			return fmt.Errorf("device %q has no channel %q", ref.Device, ref.Channel)
		}
		builder := &jobBuilder{env: env, game: env.Game, manifest: manifest, channel: channel}
		inputs, outputs, err := builder.build(jobID, answers)
		if err != nil {
			return err
		}
		set.removeChannel(ref)
		for _, input := range inputs {
			input.Device, input.ID = ref.Device, set.freeID(ref)
			set.Inputs = append(set.Inputs, input)
		}
		for _, output := range outputs {
			output.Device, output.ID = ref.Device, set.freeID(ref)
			set.Outputs = append(set.Outputs, output)
		}
		return nil
	})
	if err == nil {
		m.noteJob(ref)
	}
	return err
}

// ClearJob removes every binding of a channel.
func (m *Manager) ClearJob(ref ChannelRef) error {
	return m.UpdateBindings(func(set *BindingSet, env Environment) error {
		set.removeChannel(ref)
		return nil
	})
}

// ClearJobs removes every binding of a device, of the game and field profile in use.
func (m *Manager) ClearJobs(deviceID string) error {
	return m.UpdateBindings(func(set *BindingSet, env Environment) error {
		set.Inputs = slices.DeleteFunc(set.Inputs, func(input *InputBinding) bool { return input.Device == deviceID })
		set.Outputs = slices.DeleteFunc(set.Outputs, func(output *OutputBinding) bool {
			return output.Device == deviceID
		})
		return nil
	})
}

// noteJob writes the new job of a channel in the device's history.
func (m *Manager) noteJob(ref ChannelRef) {
	jobs := m.Jobs()[ref.Device]
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, job := range jobs {
		if job.Channel == ref.Channel {
			name := ref.Channel
			if dev := m.devices[ref.Device]; dev != nil && dev.manifest.Channel(ref.Channel) != nil {
				name = dev.manifest.Channel(ref.Channel).DisplayName()
			}
			m.note(ref.Device, "job", name+": "+job.Text)
		}
	}
}

// Jobs returns the job of every channel that has bindings, by device.
func (m *Manager) Jobs() map[string][]InstalledJob {
	m.mu.Lock()
	set, env, problems := m.source.Clone(), m.environment(), slices.Clone(m.set.problems)
	m.mu.Unlock()

	type bound struct {
		inputs  []*InputBinding
		outputs []*OutputBinding
	}
	channels := make(map[ChannelRef]*bound)
	var order []ChannelRef
	at := func(ref ChannelRef) *bound {
		if channels[ref] == nil {
			channels[ref] = &bound{}
			order = append(order, ref)
		}
		return channels[ref]
	}
	for _, input := range set.Inputs {
		entry := at(ChannelRef{Device: input.Device, Channel: input.Channel})
		entry.inputs = append(entry.inputs, input)
	}
	for _, output := range set.Outputs {
		entry := at(ChannelRef{Device: output.Device, Channel: output.Channel})
		entry.outputs = append(entry.outputs, output)
	}
	jobs := make(map[string][]InstalledJob)
	for _, ref := range order {
		manifest := env.Manifests[ref.Device]
		builder := &jobBuilder{env: env, game: env.Game, manifest: manifest, channel: manifest.Channel(ref.Channel)}
		job := builder.describe(channels[ref].inputs, channels[ref].outputs)
		for _, problem := range problems.Errors() {
			if slices.Contains(job.Bindings, problem.Binding) {
				job.Problems = append(job.Problems, problem.Message)
			}
		}
		jobs[ref.Device] = append(jobs[ref.Device], job)
	}
	return jobs
}

// Mirror turns what belongs to one side of the field into what belongs to the other. Only a game with two alliances
// has another side.
type Mirror struct {
	alliances, stations map[string]string
}

// NewMirror returns the mirror of the field a binding set applies to, or an error if there are not two sides.
func NewMirror(env Environment) (*Mirror, error) {
	if env.Game == nil || len(env.Game.Alliances.List) != 2 {
		return nil, fmt.Errorf("only a game with two alliances has another side")
	}
	list := env.Game.Alliances.List
	mirror := &Mirror{
		alliances: map[string]string{list[0].ID: list[1].ID, list[1].ID: list[0].ID}, stations: map[string]string{},
	}
	half := len(env.Stations) / 2
	for i := range half {
		mirror.stations[env.Stations[i]], mirror.stations[env.Stations[i+half]] = env.Stations[i+half], env.Stations[i]
	}
	return mirror, nil
}

// Alliance returns the other alliance; an empty id, or one the game does not have, stays as it is. A nil mirror
// changes nothing.
func (mirror *Mirror) Alliance(id string) string {
	if mirror != nil && mirror.alliances[id] != "" {
		return mirror.alliances[id]
	}
	return id
}

func (mirror *Mirror) station(id string) string {
	if mirror != nil && mirror.stations[id] != "" {
		return mirror.stations[id]
	}
	return id
}

// expression mirrors the stations an expression names.
func (mirror *Mirror) expression(source string) string {
	if mirror == nil {
		return source
	}
	var pairs []string
	for _, station := range sortedKeys(mirror.stations) {
		pairs = append(pairs, "stations."+station+".", "stations."+mirror.stations[station]+".")
	}
	return strings.NewReplacer(pairs...).Replace(source)
}

// CopyJobs gives a device the jobs another one has, for the channels both have; with a mirror, those of the other
// side of the field. Jobs the device had on those channels are replaced. It returns the channels that got a job.
func (m *Manager) CopyJobs(from, to string, mirror *Mirror) ([]string, error) {
	var copied []string
	err := m.UpdateBindings(func(set *BindingSet, env Environment) error {
		source, target := env.Manifests[from], env.Manifests[to]
		if source == nil || target == nil {
			return fmt.Errorf("both devices must have connected once")
		}
		inputs, outputs := slices.Clone(set.Inputs), slices.Clone(set.Outputs)
		fits := func(id string) bool {
			return channelsMatch(source.Channel(id), target.Channel(id))
		}
		place := func(id string) ChannelRef {
			ref := ChannelRef{Device: to, Channel: id}
			if !slices.Contains(copied, id) {
				set.removeChannel(ref)
				copied = append(copied, id)
			}
			return ref
		}
		for _, input := range inputs {
			if input.Device != from || !fits(input.Channel) {
				continue
			}
			ref := place(input.Channel)
			copied := *input
			copied.Device, copied.ID = to, set.freeID(ref)
			copied.Action.Alliance = mirror.Alliance(input.Action.Alliance)
			copied.Action.Station = mirror.station(input.Action.Station)
			set.Inputs = append(set.Inputs, &copied)
		}
		for _, output := range outputs {
			if output.Device != from || !fits(output.Channel) {
				continue
			}
			ref := place(output.Channel)
			copied := *output
			copied.Device, copied.ID, copied.Alliance = to, set.freeID(ref), mirror.Alliance(output.Alliance)
			copied.When, copied.Value = mirror.expression(output.When), mirror.expression(output.Value)
			set.Outputs = append(set.Outputs, &copied)
		}
		return nil
	})
	return copied, err
}

// channelsMatch reports whether one channel can do what the other does: the same kind, a stop circuit only for a stop
// circuit, and something that moves only for something that moves.
func channelsMatch(a, b *Channel) bool {
	return a != nil && b != nil && a.Dir == b.Dir && a.Type == b.Type && a.Safety == b.Safety &&
		a.Moving == b.Moving
}

// ChannelSwap is one channel of a device that is being replaced, and the channel of the new one that takes over.
type ChannelSwap struct {
	Channel string   `json:"channel"`
	Name    string   `json:"name"`
	Type    string   `json:"type"`
	To      string   `json:"to"`      // Empty if nothing fits.
	Choices []string `json:"choices"` // The channels of the new device that could.
}

// PlanReplacement says which channel of the new device would take over from each channel of the old one that has
// something to do. used names channels with a use the manager does not know about (the Lighting page's).
func (m *Manager) PlanReplacement(oldID, newID string, used []string) ([]ChannelSwap, error) {
	m.storeMu.Lock()
	defer m.storeMu.Unlock()
	return m.planReplacement(oldID, newID, used)
}

// planReplacement does what PlanReplacement says. The caller holds storeMu.
func (m *Manager) planReplacement(oldID, newID string, used []string) ([]ChannelSwap, error) {
	sets, err := m.storedSets()
	if err != nil {
		return nil, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	oldDevice, newDevice := m.devices[oldID], m.devices[newID]
	switch {
	case oldID == newID:
		return nil, fmt.Errorf("a device cannot replace itself")
	case oldDevice == nil:
		return nil, fmt.Errorf("there is no device %q", oldID)
	case newDevice == nil:
		return nil, fmt.Errorf("there is no device %q", newID)
	case oldDevice.builtIn || newDevice.builtIn:
		return nil, fmt.Errorf("the PLC cannot be replaced here")
	case newDevice.record.State == model.DeviceBlocked:
		return nil, fmt.Errorf("the new device is blocked")
	case newDevice.manifest == nil:
		return nil, fmt.Errorf("the new device has not said yet what it has; let it connect first")
	}
	uses := make(map[string]bool)
	for _, id := range used {
		uses[id] = true
	}
	for _, stored := range sets {
		for _, input := range stored.set.Inputs {
			if input.Device == newID {
				return nil, fmt.Errorf("the new device has jobs of its own; take them away first")
			}
			uses[input.Channel] = uses[input.Channel] || input.Device == oldID
		}
		for _, output := range stored.set.Outputs {
			if output.Device == newID {
				return nil, fmt.Errorf("the new device has jobs of its own; take them away first")
			}
			uses[output.Channel] = uses[output.Channel] || output.Device == oldID
		}
	}
	swaps := []ChannelSwap{}
	taken := make(map[string]bool)
	for _, id := range sortedKeys(uses) {
		if !uses[id] {
			continue
		}
		channel := oldDevice.manifest.Channel(id)
		swap := ChannelSwap{Channel: id, Name: id, Choices: []string{}}
		if channel != nil {
			swap.Name, swap.Type = channel.DisplayName(), channel.Type
			for _, candidate := range newDevice.manifest.Channels {
				if channelsMatch(channel, candidate) {
					swap.Choices = append(swap.Choices, candidate.ID)
				}
			}
		} else if newDevice.manifest.Channel(id) != nil {
			// The old device never said what it has: the same name is all there is to go by.
			swap.Choices = append(swap.Choices, id)
		}
		if slices.Contains(swap.Choices, id) {
			swap.To, taken[id] = id, true
		}
		swaps = append(swaps, swap)
	}
	for i := range swaps {
		for _, choice := range swaps[i].Choices {
			if swaps[i].To == "" && !taken[choice] {
				swaps[i].To, taken[choice] = choice, true
			}
		}
	}
	return swaps, nil
}

// storedSet is a binding set of any game and field profile.
type storedSet struct {
	game, profile string
	set           *BindingSet
}

// storedSets reads every binding set that can be read. The caller holds storeMu.
func (m *Manager) storedSets() ([]storedSet, error) {
	if m.db == nil {
		m.mu.Lock()
		defer m.mu.Unlock()
		if m.game == nil {
			return nil, nil
		}
		return []storedSet{{m.game.ID, m.profile, m.source.Clone()}}, nil
	}
	records, err := m.db.GetAllBindingSets()
	if err != nil {
		return nil, err
	}
	var sets []storedSet
	for _, record := range records {
		set, err := ParseBindings([]byte(record.Yaml))
		if err != nil {
			log.Printf("The bindings of %q in field profile %q could not be read: %v", record.GameId, record.Profile, err)
			continue
		}
		sets = append(sets, storedSet{record.GameId, record.Profile, set})
	}
	return sets, nil
}

// Replace lets a new device take over from an old one: its name, place and notes, whether a match needs it, and its
// jobs in every game and field profile. channels says which channel of the new device does what each one of the old
// did. The new device is approved if it was waiting for it. A stop that a fault of the old device holds stays held
// until somebody clears it. The old device stays, without jobs, for the caller to delete once the Lighting page has
// moved too.
func (m *Manager) Replace(oldID, newID string, channels map[string]string, used []string) error {
	m.storeMu.Lock()
	work, err := m.replace(oldID, newID, channels, used)
	m.storeMu.Unlock()
	m.run(work)
	if err != nil {
		return err
	}
	return errors.Join(m.save(oldID), m.save(newID))
}

func (m *Manager) replace(oldID, newID string, channels map[string]string, used []string) (deferredWork, error) {
	swaps, err := m.planReplacement(oldID, newID, used)
	if err != nil {
		return deferredWork{}, err
	}
	to := make(map[string]string)
	taken := make(map[string]bool)
	for _, swap := range swaps {
		target := channels[swap.Channel]
		if target == "" {
			target = swap.To
		}
		switch {
		case !slices.Contains(swap.Choices, target):
			return deferredWork{}, fmt.Errorf("the new device has nothing that can take over from %s", swap.Name)
		case taken[target]:
			return deferredWork{}, fmt.Errorf("%s of the new device was chosen twice", target)
		}
		to[swap.Channel], taken[target] = target, true
	}
	sets, err := m.storedSets()
	if err != nil {
		return deferredWork{}, err
	}

	m.mu.Lock()
	game, profile := "", m.profile
	if m.game != nil {
		game = m.game.ID
	}
	m.mu.Unlock()
	var current *BindingSet
	for _, stored := range sets {
		changed := false
		for _, input := range stored.set.Inputs {
			if input.Device == oldID {
				input.Device, input.Channel, changed = newID, to[input.Channel], true
			}
		}
		for _, output := range stored.set.Outputs {
			if output.Device == oldID {
				output.Device, output.Channel, changed = newID, to[output.Channel], true
			}
		}
		if !changed {
			continue
		}
		if m.db != nil {
			data, err := stored.set.YAML()
			if err != nil {
				return deferredWork{}, err
			}
			if err = m.db.SaveBindingSet(stored.game, stored.profile, string(data)); err != nil {
				return deferredWork{}, err
			}
		}
		if stored.game == game && stored.profile == profile {
			current = stored.set
		}
	}

	m.mu.Lock()
	oldDevice, newDevice := m.devices[oldID], m.devices[newID]
	if oldDevice == nil || newDevice == nil {
		m.mu.Unlock()
		return deferredWork{}, fmt.Errorf("a device was deleted meanwhile")
	}
	record := &newDevice.record
	record.Name, record.Place, record.Notes = oldDevice.name(), oldDevice.record.Place, oldDevice.record.Notes
	record.Required, oldDevice.record.Required = oldDevice.record.Required, false
	record.MapX, record.MapY = clonePointer(oldDevice.record.MapX), clonePointer(oldDevice.record.MapY)
	record.Checks, record.NothingMoves = nil, nil // It is another board and other wires.
	if record.State == model.DevicePending {
		if newDevice.online() {
			newDevice.approvedAt = m.now()
		}
		record.State = model.DeviceApproved
		m.broadcast(func(transport Transport) { transport.AccessChanged(newID) })
	}
	for _, fault := range m.faults {
		if fault.Device == oldID {
			fault.Device = newID
		}
	}
	if current != nil {
		m.source = current
	}
	m.recompile()
	m.note(newID, "replaced", "Took over from "+oldID)
	work := m.work
	m.work = deferredWork{}
	m.mu.Unlock()
	return work, nil
}

// SetPlace stores where on the field a device is, in words.
func (m *Manager) SetPlace(id, place string) error {
	return m.edit(id, func(dev *device) { dev.record.Place = place })
}

// SetMapPosition puts a device on the field map, as fractions of the field's length and width, or takes it off it.
func (m *Manager) SetMapPosition(id string, x, y *float64) error {
	if (x == nil) != (y == nil) {
		return fmt.Errorf("a place on the map needs both x and y")
	}
	if x != nil && !(*x >= 0 && *x <= 1 && *y >= 0 && *y <= 1) {
		return fmt.Errorf("x and y are from 0 to 1")
	}
	return m.edit(id, func(dev *device) { dev.record.MapX, dev.record.MapY = clonePointer(x), clonePointer(y) })
}

// TrustNewToken takes the token that an approved device was last refused with as its own: a board that was erased
// makes a new one. Only a person who knows that it is the same board may ask for it.
func (m *Manager) TrustNewToken(id string) error {
	m.mu.Lock()
	dev, err := m.editable(id)
	if err == nil && (dev.refusedToken == "" || !dev.approved()) {
		err = fmt.Errorf("device %q has not been refused for its token", id)
	}
	if err != nil {
		m.mu.Unlock()
		return err
	}
	dev.record.TokenHash, dev.refusedToken, dev.refusal = dev.refusedToken, "", nil
	m.note(id, "approved", "Its new token was accepted")
	m.broadcast(func(transport Transport) { transport.AccessChanged(id) })
	m.unlock()
	return m.save(id)
}
