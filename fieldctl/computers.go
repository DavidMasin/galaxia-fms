// Which computers may open which others.
//
// Computers on the field's network reach each other through the switch, without passing this one. A ProCurve 1700
// knows VLANs and nothing finer: it can cut a port off from everything (NetworkIsolated), but not one computer from
// another. So a computer keeps the others out itself, with its own firewall, set by a small program that runs on it
// (galaxia-guard, package guard). It asks this app every few seconds who may, and this app answers from the rules in
// network.go: Access.Computers and Access.ComputersFrom, on the computer that is reached.
//
// This computer, the switch, the router, the radio and the robot are always let in, so that no rule can stop a driver
// station, a stop button or a match. A computer without the guard is as open as it ever was, and says so on the map.

package fieldctl

import (
	"cmp"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/DavidMasin/galaxia-fms/guard"
	"github.com/DavidMasin/galaxia-fms/secrets"
	"log"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
)

// ComputersAccessChoices are the choices for Access.Computers.
var ComputersAccessChoices = []string{guard.Everybody, guard.Nobody, guard.Chosen}

// CamerasField stands for the field computer in Access.CamerasFrom.
const CamerasField = "field"

const (
	maxAsking        = 16
	maxAskingFromOne = 3
	maxGuards        = 64
	// How long a guard may be quiet before nobody can say that its computer is still guarded.
	guardQuiet = 30 * time.Second
	// How long the addresses of a quiet guarded computer still open others.
	guardGone = 2 * time.Minute
)

// GuardedComputer is a computer whose guard was let in, by the guard's key under NetworkSettings.Guards.
type GuardedComputer struct {
	Name string `yaml:"name" json:"name"`
	// Its network adapters when it was let in, with commas between.
	Macs string `yaml:"macs,omitempty" json:"macs"`
}

// How sure it is that a computer keeps others out.
const (
	ReachEnforced    = "enforced"
	ReachWaiting     = "waiting"
	ReachNotPossible = "not_possible"
)

// ComputerReach is who may open a computer, and whether that holds.
type ComputerReach struct {
	Name string `json:"name"`
	// The rule: "", "none" or "chosen", and the MAC addresses of those chosen.
	Computers string   `json:"computers"`
	From      []string `json:"from"`
	// ReachEnforced, ReachWaiting or ReachNotPossible. Without a rule, whether one would hold.
	State string `json:"state"`
	Why   string `json:"why"`
	// What to do on that computer first, or "".
	Setup string `json:"setup"`
	// Its guard was let in here.
	Guarded bool `json:"guarded"`
	// Its guard waits to be let in: LetGuardIn(Key), after comparing Code with the one on that computer.
	Asking bool   `json:"asking"`
	Code   string `json:"code"`
	Key    string `json:"key"`
	// Where its guard reports from, as this computer sees it, and not as it says.
	Address string `json:"address"`
	// The chosen computers that have no guard: they are known by their addresses alone, which can be copied.
	Weak []string `json:"weak"`
	// Who may look at its cameras, as in Access.CamerasFrom, and how that stands.
	Cameras    []string `json:"cameras"`
	CamerasWhy string   `json:"camerasWhy"`
	// What came of trying, from the other guarded computers.
	Tried []ReachTry `json:"tried"`
}

// ReachTry is one computer's try to open another.
type ReachTry struct {
	// The computer that tried, and when its guard told.
	Mac  string    `json:"mac"`
	Name string    `json:"name"`
	At   time.Time `json:"at"`
	// Whether it got in, and whether it should.
	In     bool `json:"in"`
	Should bool `json:"should"`
}

// seenGuard is a guard that has reported since this app started.
type seenGuard struct {
	key     ed25519.PublicKey
	report  guard.Report
	address string
	at      time.Time
	// The adapter this computer reaches it at, or "" for one behind a router.
	mac string
	// The revision of the policy it was last given.
	given string
}

func (seen *seenGuard) macs() []string {
	var macs []string
	for _, address := range seen.report.Addresses {
		if mac := NormalizeMac(address.Mac); mac != "" && !slices.Contains(macs, mac) {
			macs = append(macs, mac)
		}
	}
	slices.Sort(macs)
	return macs
}

// computerGuards is the controller's part of it.
type computerGuards struct {
	mutex sync.Mutex
	key   ed25519.PrivateKey
	// Another word at each start of this app, for the reports to carry; see guard.Report.
	session string
	seen    map[string]*seenGuard
	counts  map[string]int64
	// The last addresses of each computer, by MAC address. A computer that has not talked to this one for a while is
	// gone from its ARP table, and must not lose its way to another one for that.
	last       map[string][]string
	lastLoaded bool
	// Tests that wait for a guard, by its key, and how this computer tries itself.
	tests map[string]*askedTest
	probe func(ctx context.Context, addresses []string) []guard.Answer
}

func validateComputers(access Access) string {
	if !containsString(ComputersAccessChoices, access.Computers) {
		return fmt.Sprintf("which computers may open it %q is not none or chosen", access.Computers)
	}
	if access.ComputersFrom != "" && access.Computers != guard.Chosen {
		return "computers are chosen, but its rule does not go by them"
	}
	for _, mac := range splitMacs(access.ComputersFrom) {
		if NormalizeMac(mac) != mac {
			return fmt.Sprintf("%q is not a MAC address like aa:bb:cc:dd:ee:ff", mac)
		}
	}
	for _, mac := range splitMacs(access.CamerasFrom) {
		if mac != CamerasField && NormalizeMac(mac) != mac {
			return fmt.Sprintf("%q, who may look at the cameras, is not a MAC address like aa:bb:cc:dd:ee:ff", mac)
		}
	}
	return ""
}

func splitMacs(text string) []string {
	return strings.FieldsFunc(text, func(r rune) bool { return r == ',' || r == ' ' })
}

// tidyMacs writes a list of MAC addresses in one way, and leaves what is not one for validateComputers to tell of.
func tidyMacs(text string) string {
	macs := splitMacs(text)
	for i, mac := range macs {
		macs[i] = cmp.Or(NormalizeMac(mac), mac)
	}
	slices.Sort(macs)
	return strings.Join(slices.Compact(macs), ",")
}

// guardKey is this field's key, which the guards follow. The caller holds the guards' mutex.
func (controller *Controller) guardKey() (ed25519.PrivateKey, error) {
	guards := &controller.guards
	if guards.key != nil {
		return guards.key, nil
	}
	if controller.Simulated {
		// The simulated field is not the real one's.
		_, key, err := ed25519.GenerateKey(nil)
		guards.key = key
		return key, err
	}
	folder, err := secrets.Folder()
	if err != nil {
		return nil, err
	}
	path := filepath.Join(folder, "field-guard.key")
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		_, key, err := ed25519.GenerateKey(nil)
		if err != nil {
			return nil, err
		}
		if err = secrets.Write(path, []byte(hex.EncodeToString(key.Seed()))); err != nil {
			return nil, err
		}
		guards.key = key
		return key, nil
	}
	if err != nil {
		return nil, err
	}
	seed, err := hex.DecodeString(strings.TrimSpace(string(data)))
	if err != nil || len(seed) != ed25519.SeedSize {
		return nil, fmt.Errorf("%s is damaged: delete it, and let the guarded computers in again", path)
	}
	guards.key = ed25519.NewKeyFromSeed(seed)
	return guards.key, nil
}

// ErrGuardReport is a report that cannot be taken.
var ErrGuardReport = errors.New("the report does not read")

// Guard answers a guard's report, which came from an address: whether its computer was let in, and who may open it.
func (controller *Controller) Guard(signed guard.Signed, address string) (guard.Signed, error) {
	report, err := guard.OpenReport(signed)
	if err != nil {
		return guard.Signed{}, ErrGuardReport
	}
	id := guard.KeyId(report.Key)
	report.Name = guardName(report.Name)
	report.Addresses = report.Addresses[:min(len(report.Addresses), 32)]
	rules := controller.Profile.NetworkRules()
	known := rules.Guards[id]
	controller.mutex.Lock()
	networkMap := controller.network.current
	controller.mutex.Unlock()
	mac := controller.Access.macOf(address)

	guards := &controller.guards
	guards.mutex.Lock()
	defer guards.mutex.Unlock()
	key, err := controller.guardKey()
	if err != nil {
		return guard.Signed{}, err
	}
	if guards.seen == nil {
		guards.seen, guards.session = map[string]*seenGuard{}, rand.Text()
	}
	verdict := guard.Verdict{Session: guards.session}
	previous := guards.seen[id]
	if previous != nil {
		verdict.Count = previous.report.Count
	}
	if report.Session != guards.session || report.Count <= verdict.Count {
		// It may be an old report that somebody recorded, so nothing is learned from it.
		return guard.SignVerdict(key, report, verdict), nil
	}
	if known == nil && !guards.roomFor(id, address, rules) {
		return guard.Signed{}, errors.New("too many computers are asking to be let in")
	}
	seen := &seenGuard{key: report.Key, report: report, address: address, mac: mac, at: time.Now()}
	guards.seen[id] = seen
	if known == nil {
		verdict.State = guard.Asking
		if string(report.Field) == string(key.Public().(ed25519.PublicKey)) {
			// It was let in here once, so it was taken off the list since.
			verdict.State = guard.Out
		}
		return guard.SignVerdict(key, report, verdict), nil
	}
	verdict.State, verdict.Test = guard.In, guards.takeTest(id, report)
	if networkMap != nil {
		// Before the first map the addresses are not known, and the guard keeps the list it has.
		policy := controller.guardPolicy(id, rules, networkMap)
		seen.given, verdict.Policy = policy.Revision(), &policy
		verdict.Viewers = controller.cameraViewers(guards.macsOf(id, rules), rules, networkMap)
	} else if previous != nil {
		seen.given = previous.given
	}
	for other := range rules.Guards {
		if there := guards.seen[other]; other != id && there != nil && time.Since(there.at) < guardQuiet {
			for _, address := range there.report.Addresses {
				if controller.onGuardedNetwork(address.Ip) {
					verdict.Try = append(verdict.Try, address.Ip)
				}
			}
		}
	}
	slices.Sort(verdict.Try)
	return guard.SignVerdict(key, report, verdict), nil
}

// roomFor says whether one more computer may ask, and forgets those that stopped. The caller holds the mutex.
func (guards *computerGuards) roomFor(id, address string, rules NetworkSettings) bool {
	asking, fromOne := 0, 0
	for other, seen := range guards.seen {
		switch {
		case rules.Guards[other] != nil || other == id:
		case time.Since(seen.at) > 5*time.Minute:
			delete(guards.seen, other)
		default:
			asking++
			if seen.address == address {
				fromOne++
			}
		}
	}
	return asking < maxAsking && fromOne < maxAskingFromOne
}

// macsOf are the adapters of a computer that was let in: those it had then, and those it has now, but none that
// another one was let in with. A rule on any of them is a rule on the computer. The caller holds the mutex.
func (guards *computerGuards) macsOf(id string, rules NetworkSettings) []string {
	macs := splitMacs(rules.Guards[id].Macs)
	if seen := guards.seen[id]; seen != nil {
		for _, mac := range seen.macs() {
			taken := false
			for other, known := range rules.Guards {
				taken = taken || other != id && slices.Contains(splitMacs(known.Macs), mac)
			}
			if !taken {
				macs = append(macs, mac)
			}
		}
	}
	slices.Sort(macs)
	return slices.Compact(macs)
}

// guardName keeps a computer's own name to what a page can show on a line.
func guardName(name string) string {
	name = strings.Map(func(r rune) rune {
		if r < 32 || r == 127 {
			return -1
		}
		return r
	}, name)
	if runes := []rune(name); len(runes) > 40 {
		name = string(runes[:40])
	}
	return cmp.Or(strings.TrimSpace(name), "Computer")
}

// ruleFor is the rule of a computer, which may have more than one adapter with one: the strictest holds.
func ruleFor(macs []string, rules NetworkSettings) (rule string, from []string) {
	for _, mac := range macs {
		access := rules.Devices[mac]
		if access == nil {
			continue
		}
		switch {
		case access.Computers == guard.Nobody:
			return guard.Nobody, nil
		case access.Computers == guard.Chosen:
			rule = guard.Chosen
			from = append(from, splitMacs(access.ComputersFrom)...)
		}
	}
	slices.Sort(from)
	return rule, slices.Compact(from)
}

// guardedNetworks are the networks the rules are about: the field's, and the team's robot's, where a computer can give
// itself a second address.
func (controller *Controller) guardedNetworks() []*net.IPNet {
	var networks []*net.IPNet
	if network := controller.Profile.fieldNetwork(); network != nil {
		networks = append(networks, network)
	}
	if team := controller.Profile.RobotRadio.TeamNumber; team > 0 {
		networks = append(networks, &net.IPNet{IP: net.ParseIP(robotAddress(team, 0)).To4(), Mask: net.CIDRMask(24, 32)})
	}
	return networks
}

func (controller *Controller) onGuardedNetwork(ip string) bool {
	return onNets(controller.guardedNetworks(), ip)
}

// guardPolicy is who may open a computer, by address. The caller holds the guards' mutex.
func (controller *Controller) guardPolicy(id string, rules NetworkSettings, networkMap *NetworkMap) guard.Policy {
	rule, from := ruleFor(controller.guards.macsOf(id, rules), rules)
	if rule == guard.Everybody {
		return guard.Policy{}
	}
	policy := guard.Policy{Rule: rule}
	for _, network := range controller.guardedNetworks() {
		policy.Networks = append(policy.Networks, network.String())
	}
	profile := controller.Profile
	allow := func(ip, mac string) {
		if entry := (guard.Address{Ip: ip, Mac: mac}); ip != "" && !slices.Contains(policy.Allow, entry) {
			policy.Allow = append(policy.Allow, entry)
		}
	}
	own, _, gateway := profile.fieldAddressing()
	for _, ip := range []string{own, gateway, profile.Switch.Address, profile.Internet.Router} {
		allow(ip, "")
	}
	for _, mode := range profile.Modes {
		if mode != nil {
			allow(mode.Radio.Address, "")
			if mode.Address.Kind == "static" {
				allow(mode.Address.Ip, "")
			}
		}
	}
	settings := profile.AccessSettings()
	if team := profile.RobotRadio.TeamNumber; team > 0 {
		// The radio, the robot, the field's gateway of the team, and this computer while the way to the robot is open.
		for _, host := range append([]int{1, 2, 4, settings.ownHost()}, settings.MoreHosts...) {
			allow(robotAddress(team, host), "")
		}
	}
	addresses := controller.computerAddresses(rules, networkMap)
	for _, mac := range from {
		for _, ip := range addresses[mac] {
			allow(ip, mac)
		}
	}
	slices.SortFunc(policy.Allow, func(a, b guard.Address) int {
		return cmp.Or(strings.Compare(a.Ip, b.Ip), strings.Compare(a.Mac, b.Mac))
	})
	return policy
}

// cameraViewers are the addresses that may look at the cameras of a computer, sorted and never nil. The caller holds the
// guards' mutex.
func (controller *Controller) cameraViewers(macs []string, rules NetworkSettings, networkMap *NetworkMap) []string {
	viewers := []string{}
	var addresses map[string][]string
	for _, mac := range macs {
		if rules.Devices[mac] == nil {
			continue
		}
		for _, viewer := range splitMacs(rules.Devices[mac].CamerasFrom) {
			if viewer == CamerasField {
				own, _, _ := controller.Profile.fieldAddressing()
				viewers = append(viewers, own)
				continue
			}
			if addresses == nil {
				addresses = controller.computerAddresses(rules, networkMap)
			}
			for _, ip := range addresses[viewer] {
				if controller.onGuardedNetwork(ip) {
					viewers = append(viewers, ip)
				}
			}
		}
	}
	slices.Sort(viewers)
	return slices.Compact(viewers)
}

// computerAddresses are the addresses of the computers named in a rule, by MAC address. For one with a guard they are
// what its guard says and signs, and nothing once it is gone, so that another computer cannot step into its place. For
// the others they are the map's, and otherwise the last that were known, until another computer has them. The caller
// holds the guards' mutex.
func (controller *Controller) computerAddresses(rules NetworkSettings, networkMap *NetworkMap) map[string][]string {
	guards := &controller.guards
	path := controller.statePath + ".computers"
	if !guards.lastLoaded {
		guards.lastLoaded, guards.last = true, map[string][]string{}
		if data, err := os.ReadFile(path); err == nil {
			_ = json.Unmarshal(data, &guards.last)
		}
	}
	owner := map[string][]string{} // Who has an address now.
	now := map[string][]string{}
	add := func(mac, ip string) {
		if mac == "" || net.ParseIP(ip) == nil || slices.Contains(now[mac], ip) {
			return
		}
		now[mac] = append(now[mac], ip)
		owner[ip] = append(owner[ip], mac)
	}
	for _, node := range networkMap.Nodes {
		switch node.Kind {
		case "fms", "switch", "radio", "router":
			// Theirs stay theirs, whoever claims one.
		default:
			add(node.Mac, node.Ip)
		}
	}
	signed := map[string]bool{}
	for id := range rules.Guards {
		macs := guards.macsOf(id, rules)
		for _, mac := range macs {
			signed[mac] = true
			delete(now, mac)
		}
		seen := guards.seen[id]
		if seen == nil || time.Since(seen.at) > guardGone {
			continue
		}
		for _, address := range seen.report.Addresses {
			if slices.ContainsFunc(owner[address.Ip], func(mac string) bool { return !slices.Contains(macs, mac) }) {
				continue // The map sees another computer there.
			}
			for _, mac := range macs {
				// Any of a computer's adapters stands for the computer.
				now[mac] = append(now[mac], address.Ip)
			}
		}
	}
	changed := false
	named := map[string]bool{}
	for _, rule := range rules.Devices {
		for _, mac := range append(splitMacs(rule.ComputersFrom), splitMacs(rule.CamerasFrom)...) {
			named[mac] = true
		}
	}
	for mac := range named {
		addresses := slices.Clone(now[mac])
		if len(addresses) == 0 && !signed[mac] {
			for _, ip := range guards.last[mac] {
				if len(owner[ip]) == 0 {
					addresses = append(addresses, ip)
				}
			}
		}
		slices.Sort(addresses)
		addresses = slices.Compact(addresses)
		if !slices.Equal(addresses, guards.last[mac]) {
			guards.last[mac], changed = addresses, true
		}
	}
	for mac := range guards.last {
		if !named[mac] || len(guards.last[mac]) == 0 {
			delete(guards.last, mac)
			changed = true
		}
	}
	if changed {
		if data, err := json.Marshal(guards.last); err == nil {
			_ = WriteFileAtomic(path, data, 0o600)
		}
	}
	return guards.last
}

// LetGuardIn takes a computer whose guard asks, by its key, and keeps that.
func (controller *Controller) LetGuardIn(key string) error {
	profile := controller.Profile
	rules := profile.NetworkRules()
	controller.guards.mutex.Lock()
	seen := controller.guards.seen[key]
	controller.guards.mutex.Unlock()
	if seen == nil || rules.Guards[key] != nil || time.Since(seen.at) > guardQuiet {
		return errors.New("this computer is not asking any more: see whether it is on, and its guard runs")
	}
	// Adapters of a computer that was let in before stay that one's.
	macs := slices.DeleteFunc(seen.macs(), func(mac string) bool {
		for _, known := range rules.Guards {
			if slices.Contains(splitMacs(known.Macs), mac) {
				return true
			}
		}
		return false
	})
	if len(macs) == 0 {
		return errors.New("this computer is on the list already with another key: remove that one first")
	}
	networkMutex.Lock()
	if len(profile.Network.Guards) >= maxGuards {
		networkMutex.Unlock()
		return fmt.Errorf("there are %d guarded computers already: remove one first", maxGuards)
	}
	if profile.Network.Guards == nil {
		profile.Network.Guards = map[string]*GuardedComputer{}
	}
	profile.Network.Guards[key] = &GuardedComputer{Name: seen.report.Name, Macs: strings.Join(macs, ",")}
	networkMutex.Unlock()
	log.Printf("The guard of %s was let in", seen.report.Name)
	return profile.Save()
}

// RemoveGuard takes a computer off the list. Its guard then undoes what it did, at its next question, and the computer
// is as open as without one. The rule stays, for when it is let in again.
func (controller *Controller) RemoveGuard(key string) error {
	profile := controller.Profile
	networkMutex.Lock()
	known := profile.Network.Guards[key]
	delete(profile.Network.Guards, key)
	networkMutex.Unlock()
	if known == nil {
		return errors.New("this computer is not on the list")
	}
	log.Printf("The guard of %s was taken off the list", known.Name)
	return profile.Save()
}

const guardSetup = "Run galaxia-guard.exe on that computer once (Windows asks for an administrator), then let it in " +
	"here when it asks."

// ComputerReach is who may open each computer on the map, by MAC address, and whether that holds.
func (controller *Controller) ComputerReach(networkMap *NetworkMap) map[string]ComputerReach {
	rules := controller.Profile.NetworkRules()
	guards := &controller.guards
	guards.mutex.Lock()
	defer guards.mutex.Unlock()
	addresses := map[string][]string{}
	if networkMap != nil {
		addresses = controller.computerAddresses(rules, networkMap)
	}
	names := map[string]string{}
	nameOf := func(mac string) string {
		if rule := rules.Devices[mac]; rule != nil && rule.Name != "" {
			return rule.Name
		}
		return cmp.Or(names[mac], mac)
	}
	reaches := map[string]ComputerReach{}
	if networkMap != nil {
		for _, node := range networkMap.Nodes {
			if node.Mac == "" {
				continue
			}
			names[node.Mac] = node.Name
			switch node.Kind {
			case "fms", "switch", "radio", "router", "robot":
				continue
			}
			reach := ComputerReach{State: ReachNotPossible, Setup: guardSetup,
				Why: "Nothing on this computer keeps others out, and the switch cannot."}
			if node.Kind == "phone" || node.Kind == "device" {
				reach.Setup, reach.Why = "", "A phone or a field device cannot run the guard. A Raspberry Pi can."
			}
			reaches[node.Mac] = reach
		}
	}
	if len(rules.Guards) > 0 || len(guards.seen) > 0 {
		if _, err := controller.guardKey(); err != nil {
			log.Printf("The guards' key: %v", err)
			return reaches
		}
	}
	signed := map[string]bool{}
	for id := range rules.Guards {
		for _, mac := range guards.macsOf(id, rules) {
			signed[mac] = true
		}
	}
	for id, known := range rules.Guards {
		macs := guards.macsOf(id, rules)
		for _, mac := range macs {
			names[mac] = cmp.Or(names[mac], known.Name)
			reach := ComputerReach{State: ReachWaiting, Guarded: true, Key: id}
			seen := guards.seen[id]
			if seen != nil {
				reach.Address = seen.address
			}
			_, from := ruleFor(macs, rules)
			var missing []string
			for _, other := range from {
				if len(addresses[other]) == 0 {
					missing = append(missing, nameOf(other))
				}
			}
			switch {
			case seen == nil || time.Since(seen.at) > guardQuiet:
				reach.Why = "The computer is off, or its guard does not run. It keeps the last list it was given."
			case string(seen.report.Field) != string(guards.key.Public().(ed25519.PublicKey)) && len(seen.report.Field) > 0:
				reach.Why = "It follows the field computer that let it in before, not this one."
				reach.Setup = "Run galaxia-guard.exe on that computer again."
			case seen.report.Problem != "":
				reach.Why = "It does not keep others out: " + seen.report.Problem + "."
			case seen.given == "" || seen.report.Applied != seen.given:
				reach.Why = "The computer is taking the new list."
			case len(missing) > 0:
				reach.State = ReachEnforced
				reach.Why = "Its own firewall keeps the others out. Not let in yet, because the field has not seen its " +
					"address: " + strings.Join(missing, ", ") + "."
			default:
				reach.State, reach.Why = ReachEnforced, "Its own firewall keeps the others out."
			}
			for _, other := range from {
				if !signed[other] {
					reach.Weak = append(reach.Weak, nameOf(other))
				}
			}
			if reach.State == ReachEnforced && len(reach.Weak) > 0 {
				reach.Why += " Known by address only, which another computer can copy: " + strings.Join(reach.Weak, ", ") +
					". Put the guard on it as well to be sure."
			}
			if networkMap != nil && seen != nil && time.Since(seen.at) <= guardQuiet {
				if viewers := controller.cameraViewers(macs, rules, networkMap); slices.Equal(viewers, seen.report.Viewers) {
					reach.CamerasWhy = "That computer has the list. A camera program from before galaxia-guard does not read it."
				} else {
					reach.CamerasWhy = "That computer is taking the new list."
				}
			}
			reach.Tried = controller.tries(id, seen, from, rules, nameOf)
			if reach.State == ReachEnforced {
				for _, try := range reach.Tried {
					if try.In && !try.Should {
						reach.State = ReachWaiting
						reach.Why = fmt.Sprintf("%s still got in when it tried. Another program on that computer may be "+
							"in charge of its firewall.", try.Name)
					}
				}
			}
			reaches[mac] = reach
		}
	}
	for id, seen := range guards.seen {
		if rules.Guards[id] != nil || time.Since(seen.at) > guardQuiet {
			continue
		}
		// Where this computer sees it counts, not what it says, except behind a router.
		macs := seen.macs()
		if seen.mac != "" {
			macs = []string{seen.mac}
		}
		for _, mac := range macs[:min(len(macs), 1)] {
			reach := reaches[mac]
			if reach.Guarded || reach.Asking {
				// Somebody else's key does not take the place of the one that was let in.
				continue
			}
			reach.Address = seen.address
			names[mac] = cmp.Or(names[mac], seen.report.Name)
			reach.State, reach.Asking, reach.Key = ReachWaiting, true, id
			reach.Code = guard.Code(seen.key, guards.key.Public().(ed25519.PublicKey))
			reach.Why = "Its guard runs and waits to be let in."
			reach.Setup = "Let it in if the same code is on that computer: " + reach.Code + ". Then answer Yes there."
			reaches[mac] = reach
		}
	}
	for mac, rule := range rules.Devices {
		if _, there := reaches[mac]; !there && rule.Computers != "" {
			reaches[mac] = ComputerReach{State: ReachNotPossible, Setup: guardSetup,
				Why: "The field has not seen this computer since the app started, and it has no guard."}
		}
	}
	for mac, reach := range reaches {
		reach.Name = nameOf(mac)
		reach.From, reach.Tried, reach.Weak = []string{}, orEmpty(reach.Tried), orEmpty(reach.Weak)
		if rule := rules.Devices[mac]; rule != nil {
			reach.Computers, reach.From = rule.Computers, orEmpty(splitMacs(rule.ComputersFrom))
			reach.Cameras = splitMacs(rule.CamerasFrom)
		}
		if reach.Cameras = orEmpty(reach.Cameras); len(reach.Cameras) == 0 {
			reach.CamerasWhy = ""
		} else if reach.CamerasWhy == "" {
			reach.CamerasWhy = "The camera program there does not have the list yet: that computer needs galaxia-guard, " +
				"let in here and running."
		}
		reaches[mac] = reach
	}
	return reaches
}

// tries are what the other guarded computers told of trying to open this one. The caller holds the guards' mutex.
func (controller *Controller) tries(id string, seen *seenGuard, from []string, rules NetworkSettings,
	nameOf func(string) string) []ReachTry {
	if seen == nil || time.Since(seen.at) > guardQuiet {
		return nil
	}
	rule, _ := ruleFor(controller.guards.macsOf(id, rules), rules)
	var tries []ReachTry
	for other, tried := range controller.guards.seen {
		if other == id || rules.Guards[other] == nil || time.Since(tried.at) > guardQuiet || len(tried.macs()) == 0 {
			continue
		}
		macs := tried.macs()
		try := ReachTry{Mac: macs[0], Name: nameOf(macs[0]), At: tried.at, Should: rule == guard.Everybody}
		asked := false
		for _, mac := range macs {
			try.Should = try.Should || rule == guard.Chosen && slices.Contains(from, mac)
		}
		for _, address := range seen.report.Addresses {
			if in, there := tried.report.Tried[address.Ip]; there {
				asked, try.In = true, try.In || in
			}
		}
		if asked {
			tries = append(tries, try)
		}
	}
	slices.SortFunc(tries, func(a, b ReachTry) int { return strings.Compare(a.Mac, b.Mac) })
	return tries
}

// RefreshComputers makes the map new after a rule changed, so that the guards get the right addresses at once.
func (controller *Controller) RefreshComputers(ctx context.Context) map[string]ComputerReach {
	return controller.ComputerReach(controller.NetworkMap(ctx))
}
