// Trying whether one computer can open another now, and saying in words what came of it.
//
// Only the computer that wants in can tell for sure, so its guard is asked to try (guard.Probe), or this computer tries
// itself. A computer without a guard cannot be asked: the answer is then worked out from the rules, and says so.

package fieldctl

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"github.com/DavidMasin/galaxia-fms/guard"
	"slices"
	"strings"
	"time"
)

// How long a guard has to try and tell. It asks every five seconds and tries for three.
const testPatience = 15 * time.Second

// What a test says.
const (
	TestYes     = "yes"
	TestNo      = "no"
	TestUnknown = "unknown"
)

// ComputerTest is whether one computer can open another.
type ComputerTest struct {
	Answer string `json:"answer"`
	// It was really tried. Otherwise it was worked out from the rules.
	Tried bool `json:"tried"`
	// The answer agrees with the rule, or there is no rule or no answer.
	AsChosen bool   `json:"asChosen"`
	Text     string `json:"text"`
}

// ErrTest is a test that cannot be asked for as it was.
var ErrTest = errors.New("choose two different computers that are on the map")

// askedTest is a test that waits for a guard.
type askedTest struct {
	test guard.Test
	done chan []guard.Answer
}

// takeTest hands a guard the test that waits for it, and takes what came of it. The caller holds the mutex.
func (guards *computerGuards) takeTest(id string, report guard.Report) *guard.Test {
	asked := guards.tests[id]
	if asked == nil {
		return nil
	}
	if report.Tested != nil && report.Tested.Id == asked.test.Id {
		asked.done <- report.Tested.Answers // It has room for the one answer it gets.
		delete(guards.tests, id)
		return nil
	}
	return &asked.test
}

// guardOf is the guard that was let in on a computer, and its last report when that is not old. The caller holds the
// mutex.
func (guards *computerGuards) guardOf(mac string, rules NetworkSettings) (id string, seen *seenGuard) {
	for other := range rules.Guards {
		if slices.Contains(guards.macsOf(other, rules), mac) {
			if seen = guards.seen[other]; seen != nil && time.Since(seen.at) > guardQuiet {
				seen = nil
			}
			return other, seen
		}
	}
	return "", nil
}

// addressesOf are where to try a computer.
func (controller *Controller) addressesOf(node *MapNode, seen *seenGuard) []string {
	var addresses []string
	if seen != nil {
		for _, address := range seen.report.Addresses {
			if controller.onGuardedNetwork(address.Ip) {
				addresses = append(addresses, address.Ip)
			}
		}
	}
	if node.Ip != "" && !slices.Contains(addresses, node.Ip) {
		addresses = append(addresses, node.Ip)
	}
	return addresses
}

// TestComputers says whether the computer with one MAC address can open the one with another now. An empty first one is
// this computer. It can take half a minute.
func (controller *Controller) TestComputers(ctx context.Context, from, to string) (ComputerTest, error) {
	networkMap := controller.RefreshNetwork(ctx)
	node := func(mac string) *MapNode {
		for i := range networkMap.Nodes {
			if one := &networkMap.Nodes[i]; mac != "" && one.Mac == mac {
				return one
			}
		}
		return nil
	}
	a, b := node(from), node(to)
	if b == nil || from == to || from != "" && a == nil {
		return ComputerTest{}, ErrTest
	}
	guards := &controller.guards
	guards.mutex.Lock()
	rules := controller.Profile.NetworkRules()
	reachedId, reached := guards.guardOf(to, rules)
	fromId, asking := "", (*seenGuard)(nil)
	if from != "" {
		fromId, asking = guards.guardOf(from, rules)
	}
	guards.mutex.Unlock()

	// A rule that was just saved needs a moment to get there, and trying before would tell of the old one.
	if reached != nil {
		controller.waitForPolicy(ctx, reachedId, networkMap)
	}
	addresses := controller.addressesOf(b, reached)
	if len(addresses) == 0 {
		return ComputerTest{Answer: TestUnknown, AsChosen: true, Text: "The field does not know the address of " + b.Name +
			" yet. Open any Galaxia page on it once, and try again."}, nil
	}
	own := make(chan []guard.Answer, 1)
	go func() { own <- guards.probe(ctx, addresses) }()
	var theirs []guard.Answer
	tried := from == ""
	if asking != nil {
		theirs, tried = controller.askToTry(ctx, fromId, addresses)
	}
	facts := testFacts{from: "This computer", to: b.Name, kind: b.Kind, tried: tried, answers: theirs, field: <-own,
		should: true, guarded: reachedId != "", alive: reached != nil, reach: controller.ComputerReach(networkMap)[to]}
	guards.mutex.Lock()
	defer guards.mutex.Unlock()
	macsOf := func(id, mac string) []string {
		if id == "" {
			return []string{mac}
		}
		return guards.macsOf(id, rules)
	}
	rule, chosen := ruleFor(macsOf(reachedId, to), rules)
	facts.ruled = rule != guard.Everybody
	if from == "" {
		facts.answers = facts.field
	} else {
		facts.from, facts.asked = a.Name, fromId != ""
		facts.cut = cutOff(a, rules) || cutOff(b, rules)
		// The robot and the field's own equipment are always let in.
		facts.should = !facts.ruled || slices.Contains([]string{"robot", "radio", "router", "switch", "fms"}, a.Kind) ||
			rule == guard.Chosen && slices.ContainsFunc(macsOf(fromId, from),
				func(mac string) bool { return slices.Contains(chosen, mac) })
	}
	return facts.say(), nil
}

// cutOff says whether a computer's switch port is one that reaches no other.
func cutOff(node *MapNode, rules NetworkSettings) bool {
	port := rules.Ports[node.Port]
	return port != nil && (port.Network == NetworkIsolated || port.Network == NetworkOff)
}

// waitForPolicy waits until a guard has put on what it should have now, or a little while.
func (controller *Controller) waitForPolicy(ctx context.Context, id string, networkMap *NetworkMap) {
	guards := &controller.guards
	for end := time.Now().Add(testPatience); time.Now().Before(end) && ctx.Err() == nil; {
		guards.mutex.Lock()
		policy := controller.guardPolicy(id, controller.Profile.NetworkRules(), networkMap)
		seen := guards.seen[id]
		waiting := seen != nil && seen.report.Problem == "" && seen.report.Applied != policy.Revision()
		guards.mutex.Unlock()
		if !waiting {
			return
		}
		select {
		case <-ctx.Done():
		case <-time.After(300 * time.Millisecond):
		}
	}
}

// askToTry has a guard try to open addresses, and says false when it did not tell in time.
func (controller *Controller) askToTry(ctx context.Context, id string, addresses []string) ([]guard.Answer, bool) {
	guards := &controller.guards
	asked := &askedTest{guard.Test{Id: rand.Text(), Addresses: addresses}, make(chan []guard.Answer, 1)}
	guards.mutex.Lock()
	if guards.tests == nil {
		guards.tests = map[string]*askedTest{}
	}
	guards.tests[id] = asked
	guards.mutex.Unlock()
	defer func() {
		guards.mutex.Lock()
		if guards.tests[id] == asked {
			delete(guards.tests, id)
		}
		guards.mutex.Unlock()
	}()
	select {
	case answers := <-asked.done:
		return answers, true
	case <-ctx.Done():
	case <-time.After(testPatience):
	}
	return nil, false
}

// testFacts are what is known after a test.
type testFacts struct {
	from, to string
	kind     string // Of the computer that is reached.
	// The one that wants in has tried, and what answered it.
	tried   bool
	answers []guard.Answer
	// What answered this computer, which every guard lets in.
	field []guard.Answer
	asked bool // The one that wants in has a guard.
	// There is a rule for the computer that is reached, and it lets the other one in.
	ruled, should bool
	cut           bool // The switch cuts one of them off.
	guarded       bool // The computer that is reached has a guard, which reported a moment ago.
	alive         bool
	reach         ComputerReach
}

var portNames = map[int]string{guard.TryPort: "its guard", 445: "its shared folders", 3389: "its remote desktop",
	22: "SSH", 80: "a web page", 5900: "VNC"}

// say puts a test into words.
func (facts testFacts) say() ComputerTest {
	if !facts.tried {
		return facts.workOut()
	}
	say := func(answer, text string, arguments ...any) ComputerTest {
		asChosen := answer == TestUnknown || !facts.ruled || (answer == TestYes) == facts.should
		return ComputerTest{Answer: answer, Tried: true, AsChosen: asChosen, Text: fmt.Sprintf(text, arguments...)}
	}
	if len(facts.answers) > 0 {
		var open []string
		for _, answer := range facts.answers {
			if name := portNames[answer.Port]; answer.Open && name != "" {
				open = append(open, name)
			}
		}
		what := "Nothing on the usual ports runs there, but nothing stops it either."
		if len(open) > 0 {
			what = "What answered: " + strings.Join(open, ", ") + "."
		}
		switch {
		case !facts.should:
			return say(TestYes, "%s got into %s just now, and should not have. %s %s", facts.from, facts.to, what,
				facts.reach.Why)
		case facts.ruled:
			return say(TestYes, "%s got through to %s just now, as you chose. %s", facts.from, facts.to, what)
		}
		return say(TestYes, "%s got through to %s just now. %s", facts.from, facts.to, what)
	}
	there := facts.alive || len(facts.field) > 0
	switch {
	case !there:
		return say(TestUnknown, "Nothing answered on %s, not even to the field computer. It is off, or its own firewall "+
			"answers nobody on the usual ports.", facts.to)
	case facts.guarded && !facts.should:
		return say(TestNo, "%s tried just now and was kept out of %s, as you chose.", facts.from, facts.to)
	case !facts.should:
		return say(TestNo, "%s tried just now and got no answer from %s, but no guard sees to it there: it may be Windows' "+
			"own firewall, or nothing that answers on the usual ports.", facts.from, facts.to)
	case facts.ruled:
		return say(TestNo, "%s tried just now and got no answer from %s, though your rule lets it in. See whether both are "+
			"on the field's network.", facts.from, facts.to)
	}
	return say(TestNo, "%s tried just now and got no answer from %s, though nothing you chose keeps it out. Windows' own "+
		"firewall on %s may do it.", facts.from, facts.to, facts.to)
}

// workOut is the answer when the computer that wants in could not try.
func (facts testFacts) workOut() ComputerTest {
	why := fmt.Sprintf(" This was not tried: %s has no guard to try it with.", facts.from)
	if facts.asked {
		why = fmt.Sprintf(" This was not tried: the guard on %s did not answer, so that computer may be off.", facts.from)
	}
	say := func(answer, text string, arguments ...any) ComputerTest {
		return ComputerTest{Answer: answer, AsChosen: true, Text: fmt.Sprintf(text, arguments...) + why}
	}
	holds := facts.guarded && facts.reach.State == ReachEnforced
	switch {
	case facts.cut:
		return say(TestNo, "It should not: the switch cuts one of them off from everything.")
	case !slices.Contains([]string{"computer", "ds", "camera"}, facts.kind):
		return say(TestUnknown, "Nobody can tell from here whether %s can open %s.", facts.from, facts.to)
	case holds && !facts.should:
		return say(TestNo, "It should not: the firewall of %s keeps %s out, as you chose.", facts.to, facts.from)
	case facts.ruled && !facts.should:
		result := say(TestYes, "It probably can, though you chose that it should not. %s", facts.reach.Why)
		result.AsChosen = false
		return result
	}
	return say(TestYes, "It should: nothing you chose keeps %s out of %s. Only Windows' own firewall there may.",
		facts.from, facts.to)
}
