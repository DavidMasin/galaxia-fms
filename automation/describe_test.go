package automation

import (
	"github.com/DavidMasin/galaxia-fms/device"
	"github.com/DavidMasin/galaxia-fms/model"
	"github.com/stretchr/testify/assert"
	"testing"
)

func TestExpressionsInWords(t *testing.T) {
	words := Describer{
		Game: model.TestGame("ball-count"), Manifests: map[string]*device.Manifest{"field-box": testManifest()},
		DeviceNames: map[string]string{"field-box": "Field box"},
	}
	for source, expected := range map[string]string{
		"stopped": "a stop is pressed",
		"match_state == 'running' && !(inputs['field-box'].button == 1)": "a match is running and " +
			"Field box, button is off",
		"phase == 'teleop' || inputs['field-box'].home == 0": "it is Teleop or Field box, home is off",
		"inputs['field-box'].balls > 10":                     "Field box, balls > 10",
		"own.score >= 100":                                   "the alliance's score >= 100",
	} {
		assert.Equal(t, expected, words.Expression(source))
	}
}
