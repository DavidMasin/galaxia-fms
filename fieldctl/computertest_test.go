package fieldctl

import (
	"context"
	"github.com/DavidMasin/galaxia-fms/guard"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"testing"
	"time"
)

func said(result ComputerTest) []any { return []any{result.Answer, result.Tried, result.AsChosen} }

func TestComputersTest(t *testing.T) {
	controller := newComputersField(t)
	profile, ctx := controller.Profile, context.Background()
	controller.RefreshNetwork(ctx)
	test := func(from, to string) ComputerTest {
		result, err := controller.TestComputers(ctx, from, to)
		require.NoError(t, err)
		return result
	}
	for _, pair := range [][2]string{{dsMac, dsMac}, {dsMac, ""}, {"02:00:00:00:00:99", dsMac}} {
		_, err := controller.TestComputers(ctx, pair[0], pair[1])
		assert.ErrorIs(t, err, ErrTest)
	}
	assert.Equal(t, []any{TestYes, false, true}, said(test(laptopMac, dsMac)))
	require.NoError(t, profile.SetDeviceAccess(dsMac, &Access{Computers: "none"}))
	assert.Equal(t, []any{TestYes, false, false}, said(test(laptopMac, dsMac)), "no guard holds it")

	ds := newPretendGuard(t, controller, "DS", "10.0.100.20", dsMac)
	laptop := newPretendGuard(t, controller, "Laptop", "10.0.100.30", laptopMac)
	for _, computer := range []*pretendGuard{ds, laptop} {
		computer.ask()
		require.NoError(t, controller.LetGuardIn(computer.id()))
		computer.ask()
		computer.ask()
	}
	// The laptop answers what it is told to, once it is asked.
	answers := []guard.Answer{}
	try := func() ComputerTest {
		done := make(chan ComputerTest)
		go func() { done <- test(laptopMac, dsMac) }()
		for {
			select {
			case result := <-done:
				return result
			case <-time.After(10 * time.Millisecond):
				if asked := laptop.ask().Test; asked != nil {
					assert.Equal(t, []string{"10.0.100.20"}, asked.Addresses)
					laptop.report.Tested = &guard.Tested{Id: asked.Id, Answers: answers}
				}
			}
		}
	}
	assert.Equal(t, []any{TestNo, true, true}, said(try()))
	answers = []guard.Answer{{Port: 445, Open: true}}
	result := try()
	assert.Equal(t, []any{TestYes, true, false}, said(result))
	assert.Contains(t, result.Text, "should not have")
	assert.Contains(t, result.Text, "shared folders")
}

func TestComputersTestWords(t *testing.T) {
	silent, answered := []guard.Answer(nil), []guard.Answer{{Port: 445}}
	for name, one := range map[string]struct {
		facts testFacts
		said  []any
	}{
		"off":                    {testFacts{tried: true, should: true}, []any{TestUnknown, true, true}},
		"a closed port":          {testFacts{tried: true, should: true, answers: answered}, []any{TestYes, true, true}},
		"chosen, but cut off":    {testFacts{tried: true, ruled: true, should: true, guarded: true, alive: true}, []any{TestNo, true, false}},
		"a rule without a guard": {testFacts{tried: true, ruled: true, field: answered, answers: silent}, []any{TestNo, true, true}},
		"isolated in the switch": {testFacts{cut: true, should: true, kind: "computer"}, []any{TestNo, false, true}},
		"a robot":                {testFacts{should: true, kind: "robot"}, []any{TestUnknown, false, true}},
	} {
		assert.Equal(t, one.said, said(one.facts.say()), name)
	}
}
