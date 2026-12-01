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
	assert.Equal(t, CheckFail, checks["firewall"].State)
	assert.Equal(t, "firewall", checks["firewall"].Fix)
	assert.False(t, preflight.Ready)

	assert.Nil(t, controller.Fix(t.Context(), "fms", "firewall"))
	_ = hardware.StartFms(t.Context())
	preflight, _ = controller.Preflight(t.Context(), "fms")
	checks = checksById(preflight)
	assert.Equal(t, CheckOk, checks["firewall"].State)
	assert.Equal(t, CheckFail, checks["galaxia-network"].State)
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
