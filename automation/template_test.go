package automation

import (
	"github.com/DavidMasin/galaxia-fms/device"
	"github.com/DavidMasin/galaxia-fms/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"testing"
)

var templateAnswers = map[string]string{
	"output": "box/lamp", "input": "box/home", "switch": "box/home", "button": "box/button", "sound": "warning",
	"event": "phase.teleop.start", "alliance": "red",
}

// Every ready-made automation makes something without mistakes, in a dry run too.
func TestTemplates(t *testing.T) {
	templates, err := Templates()
	require.Nil(t, err)
	assert.GreaterOrEqual(t, len(templates), 16)
	manifests := map[string]*device.Manifest{"box": testManifest()}
	words := Describer{Game: model.TestGame("ball-count"), Manifests: manifests, DeviceNames: map[string]string{
		"box": `Tal's "big" {box}`,
	}}
	env := Environment{Game: words.Game, Stations: testStations, Manifests: manifests}
	for _, template := range templates {
		t.Run(template.ID, func(t *testing.T) {
			answers := make(map[string]string)
			for _, field := range template.Fields {
				answers[field.ID] = templateAnswers[field.ID]
			}
			if template.Moving != "" {
				answers[template.Moving] = "box/motor"
			}
			config, err := template.Fill(answers, words)
			require.Nil(t, err)
			assert.Empty(t, Validate(config, env))
			assert.NotEmpty(t, template.Description)
			assert.NotZero(t, len(config.Automations)+len(config.Checks))
			result, err := DryRun{
				Game: words.Game, Stations: testStations, Manifests: manifests, Config: config, PressAll: true,
			}.Run()
			require.Nil(t, err)
			assert.Empty(t, result.Problems)

			for _, field := range template.Fields {
				if !field.Optional && field.Default == "" {
					delete(answers, field.ID)
					_, err = template.Fill(answers, words)
					assert.NotNil(t, err, "without %s", field.ID)
					break
				}
			}
		})
	}
}

func TestAddTemplate(t *testing.T) {
	h := newHarness(t)
	add := func(id string, answers map[string]string) ([]string, error) {
		ids, _, err := h.engine.AddTemplate(h.game, model.DefaultFieldProfile, id, answers)
		return ids, err
	}
	answers := map[string]string{"output": "box/motor", "switch": "box/home", "seconds": "4"}
	ids, err := add("back-to-start", answers)
	require.Nil(t, err)
	assert.Equal(t, []string{"back"}, ids)
	answers["seconds"] = "30"
	ids, err = add("back-to-start", answers)
	require.Nil(t, err)
	assert.Equal(t, []string{"back-2"}, ids)
	parts := h.devices.MovingParts()
	require.Len(t, parts, 1)
	assert.EqualValues(t, 4000, parts[0].MaxOnMs, "how a part is guarded is not changed by adding another automation")

	for _, wrong := range []map[string]string{
		{"output": "box/motor", "switch": "box/lamp"}, {"output": "box/strip", "switch": "box/home"},
		{"output": "box/motor", "switch": "box/home", "seconds": "0"},
		{"output": "box/motor\" }", "switch": "box/home"},
	} {
		_, err = add("back-to-start", wrong)
		assert.NotNil(t, err, "%v", wrong)
	}
}
