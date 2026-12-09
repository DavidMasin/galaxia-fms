package fieldctl

import (
	"github.com/stretchr/testify/assert"
	"testing"
)

func checksById(preflight *Preflight) map[string]*Check {
	checks := map[string]*Check{}
	for _, check := range preflight.Checks {
		checks[check.Id] = check
	}
	return checks
}

func TestPreflightAndFixes(t *testing.T) {
	controller, hardware := simulatedController(t, "normal")
	preflight, err := controller.Preflight(t.Context(), "fms")
	assert.Nil(t, err)
	checks := checksById(preflight)
	assert.Equal(t, CheckOk, checks["radio"].State)
	assert.Equal(t, CheckWarn, checks["switch"].State) // set by hand
	assert.Equal(t, CheckOk, checks["galaxia-network"].State)
	assert.Equal(t, CheckWarn, checks["firewall"].State, "the change goes through without it")
	assert.Equal(t, "firewall", checks["firewall"].Fix)
	assert.True(t, preflight.Ready)

	assert.Nil(t, controller.Fix(t.Context(), "fms", "firewall"))
	_ = hardware.StartFms(t.Context())
	preflight, _ = controller.Preflight(t.Context(), "fms")
	checks = checksById(preflight)
	assert.Equal(t, CheckOk, checks["firewall"].State)
	assert.Equal(t, CheckWarn, checks["galaxia-network"].State, "the change sets them")
	assert.Contains(t, checks["galaxia-network"].Detail, "The change sets them")
	assert.Equal(t, CheckWarn, checks["logins"].State)
	assert.Equal(t, "lock", checks["logins"].Fix)

	assert.Nil(t, controller.Fix(t.Context(), "fms", "network"))
	assert.Nil(t, controller.Lock(t.Context(), "field-secret"))
	assert.Equal(t, "simulated-token", controller.Profile.Fms.Token)
	preflight, _ = controller.Preflight(t.Context(), "fms")
	checks = checksById(preflight)
	assert.Equal(t, CheckOk, checks["galaxia-network"].State)
	assert.Equal(t, CheckOk, checks["logins"].State)
	assert.True(t, preflight.Ready)

	// Normal mode does not start Galaxia, so its settings are not checked.
	preflight, _ = controller.Preflight(t.Context(), "normal")
	assert.Nil(t, checksById(preflight)["galaxia-network"])
}

func TestPreflightNeedsNoFirmwareFileForTheFirmwareTheRadioRuns(t *testing.T) {
	controller, _ := simulatedController(t, "fms")
	controller.Simulated = false // the simulated field pretends every file is there
	check := controller.checkFirmware("fms")
	assert.Equal(t, CheckFail, check.State, "no file, and the radio not known to run it")

	controller.Simulated = true
	controller.Refresh(t.Context())
	controller.Simulated = false
	check = controller.checkFirmware("fms")
	assert.Equal(t, CheckOk, check.State)
	assert.Contains(t, check.Detail, "already runs")
	assert.Equal(t, CheckFail, controller.checkFirmware("normal").State)
}

func TestPreflightSaysWhenNoAdapterIsChosen(t *testing.T) {
	controller, _ := simulatedController(t, "normal")
	controller.Profile.Adapter = ""
	check := controller.checkAdapter(controller.Profile.Modes["fms"])
	assert.Equal(t, CheckFail, check.State)
	assert.Contains(t, check.Detail, "No network adapter is chosen yet")
}
