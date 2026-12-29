// The checks before a mode change: everything a change needs, looked at without changing anything, each one green,
// amber or red, with a fix where the app can make one itself.

package fieldctl

import (
	"context"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
)

const (
	CheckOk   = "ok"
	CheckWarn = "warn"
	CheckFail = "fail"
)

// Check is one line of a preflight.
type Check struct {
	Id     string `json:"id"`
	Title  string `json:"title"`
	State  string `json:"state"`
	Detail string `json:"detail"`
	// A fix the app can make: "network", "firewall" or "lock" (which needs a password from the person).
	Fix      string `json:"fix,omitempty"`
	FixLabel string `json:"fixLabel,omitempty"`
	// What the person does when the app cannot fix it, in order, and a page that helps (the internet's guide).
	Steps     []string `json:"steps,omitempty"`
	Link      string   `json:"link,omitempty"`
	LinkLabel string   `json:"linkLabel,omitempty"`
}

// Preflight is every check for one mode.
type Preflight struct {
	Mode   string   `json:"mode"`
	Title  string   `json:"title"`
	Checks []*Check `json:"checks"`
	// Ready is false when a check failed: the change would stop at that step.
	Ready bool `json:"ready"`
}

// Preflight looks at everything a change to the mode needs. The checks run side by side and take a few seconds at
// most.
func (controller *Controller) Preflight(ctx context.Context, modeId string) (*Preflight, error) {
	profile := controller.Profile
	mode := profile.Modes[modeId]
	if mode == nil {
		return nil, fmt.Errorf("there is no mode %q", modeId)
	}
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	hardware := controller.Hardware
	checks := []func() *Check{
		func() *Check { return controller.checkFirmware(modeId) },
		func() *Check { return controller.checkRadio(ctx) },
		func() *Check { return controller.checkSwitch(ctx, mode) },
		func() *Check { return controller.checkAdapter(mode) },
	}
	if mode.Fms == "start" {
		checks = append(checks, func() *Check { return controller.checkFmsProgram(ctx) })
		var status *FieldStatus
		var statusErr error
		var once sync.Once
		fieldStatus := func() (*FieldStatus, error) {
			once.Do(func() {
				if !hardware.FmsRunning(ctx) {
					statusErr = errFmsNotRunning
					return
				}
				status, statusErr = hardware.FieldStatus(ctx)
			})
			return status, statusErr
		}
		checks = append(checks,
			func() *Check { return checkGalaxiaNetwork(mode, fieldStatus) },
			func() *Check { return checkLogins(fieldStatus) })
	}
	checks = append(checks, func() *Check { return checkFirewall(ctx, hardware) })

	results := make([]*Check, len(checks))
	var group sync.WaitGroup
	for i, check := range checks {
		group.Add(1)
		go func() {
			defer group.Done()
			results[i] = check()
		}()
	}
	group.Wait()
	preflight := &Preflight{Mode: modeId, Title: mode.Title, Checks: results, Ready: true}
	for _, check := range results {
		if check.State == CheckFail {
			preflight.Ready = false
		}
	}
	return preflight, nil
}

var errFmsNotRunning = fmt.Errorf("Galaxia FMS is not running")

func (controller *Controller) checkFirmware(modeId string) *Check {
	check := &Check{Id: "firmware", Title: "Radio firmware file"}
	if controller.Simulated {
		check.State, check.Detail = CheckOk, "Pretend firmware (simulated field)"
		return check
	}
	path, checksum, err := controller.Profile.Firmware(modeId)
	controller.mutex.Lock()
	ready := controller.radioReady[modeId]
	controller.mutex.Unlock()
	if err != nil && ready {
		// The change only flashes a radio that runs other firmware, so no file is needed now.
		check.State, check.Detail = CheckOk, "The radio already runs this mode's firmware, so none is needed now"
		return check
	}
	if err != nil {
		check.State, check.Detail = CheckFail, capitalize(err.Error())+"."
		return check
	}
	check.State, check.Detail = CheckOk, fmt.Sprintf("%s, checksum %s…", filepath.Base(path), checksum[:8])
	return check
}

func (controller *Controller) checkRadio(ctx context.Context) *Check {
	check := &Check{Id: "radio", Title: "Radio answers"}
	for _, address := range controller.radioAddresses() {
		checkCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
		status, err := controller.Hardware.Radio(address).Status(checkCtx)
		cancel()
		if err == nil {
			check.State, check.Detail = CheckOk, fmt.Sprintf("At %s, %s", address, status.Version)
			return check
		}
	}
	check.State = CheckFail
	check.Detail = "No answer at " + strings.Join(controller.radioAddresses(), " or ") + ". Is the radio on, and its cable in " +
		radioPortText(controller.Profile) + "?"
	return check
}

func (controller *Controller) radioAddresses() []string {
	var addresses []string
	for _, id := range controller.Profile.ModeIds() {
		address := controller.Profile.Modes[id].Radio.Address
		if address != "" && !slices.Contains(addresses, address) {
			addresses = append(addresses, address)
		}
	}
	return addresses
}

func (controller *Controller) checkSwitch(ctx context.Context, mode *ModeConfig) *Check {
	check := &Check{Id: "switch", Title: "Switch"}
	settings := controller.Profile.Switch
	if len(mode.Switch.Ports) == 0 {
		check.State, check.Detail = CheckOk, "This mode leaves the switch alone"
		return check
	}
	if settings.Driver == "manual" {
		check.State = CheckWarn
		check.Detail = "Set by hand: the change shows the commands and waits. Choose ProCurve on Setup to have the " +
			"app set them."
		return check
	}
	if settings.Driver == "hp1700" {
		identity, err := controller.Hardware.Switch().Identify(ctx)
		if err != nil {
			check.State = CheckWarn
			check.Detail = fmt.Sprintf("The switch did not answer over SNMP at %s, so the app cannot check its VLANs "+
				"after setting them on its page. Its address from the factory is 192.168.2.10 (this field uses "+
				"10.0.100.3), and SNMP is on from the factory.", settings.Address)
			return check
		}
		check.State = CheckOk
		check.Detail = fmt.Sprintf("%s answers over SNMP: the change sets the VLANs on its page and checks them",
			nonEmpty(identity.Model, settings.Address))
		return check
	}
	port := "23"
	if settings.Protocol == "ssh" {
		port = "22"
	}
	address := net.JoinHostPort(settings.Address, port)
	if controller.Hardware.Answers(ctx, address) {
		check.State, check.Detail = CheckOk, fmt.Sprintf("%s answers on %s", settings.Address, settings.Protocol)
	} else {
		check.State = CheckFail
		check.Detail = fmt.Sprintf("No answer at %s. Check its address on Setup, and that %s is on.", address,
			settings.Protocol)
	}
	return check
}

func (controller *Controller) checkAdapter(mode *ModeConfig) *Check {
	check := &Check{Id: "adapter", Title: "This computer's network adapter"}
	if mode.Address.Kind != "static" && mode.Address.Kind != "dhcp" {
		check.State, check.Detail = CheckOk, "This mode leaves the address alone"
		return check
	}
	adapter := controller.Profile.Adapter
	if adapter == "" {
		check.State = CheckFail
		check.Detail = "No network adapter is chosen yet. Choose the one the field's cable is in on Setup."
		return check
	}
	if !slices.Contains(controller.Hardware.Adapters(), adapter) {
		check.State = CheckFail
		check.Detail = fmt.Sprintf("There is no adapter called %q. Choose the one the field's cable is in on Setup.",
			adapter)
		return check
	}
	have, _ := controller.Hardware.AdapterAddresses(adapter)
	check.State, check.Detail = CheckOk, fmt.Sprintf("%s: %s", adapter, nonEmpty(strings.Join(have, ", "), "no address yet"))
	return check
}

func (controller *Controller) checkFmsProgram(ctx context.Context) *Check {
	check := &Check{Id: "fms", Title: "Galaxia FMS"}
	if controller.Hardware.FmsRunning(ctx) {
		if folder := controller.Profile.StrangeFms(); folder != "" && !controller.Simulated {
			check.State, check.Detail = CheckFail, capitalize(strangeFmsError(folder).Error())+"."
			return check
		}
		check.State, check.Detail = CheckOk, "Running at "+controller.Profile.Fms.Url
		return check
	}
	if controller.Simulated {
		check.State, check.Detail = CheckOk, "Starts with the change (simulated)"
		return check
	}
	exe := controller.Profile.FmsProgram()
	if _, err := os.Stat(exe); err != nil {
		check.State, check.Detail = CheckFail, fmt.Sprintf("Not found at %s. Set its place on Setup.", exe)
		return check
	}
	check.State, check.Detail = CheckOk, "Starts with the change"
	return check
}

func checkGalaxiaNetwork(mode *ModeConfig, fieldStatus func() (*FieldStatus, error)) *Check {
	check := &Check{Id: "galaxia-network", Title: "Galaxia's field network settings"}
	status, err := fieldStatus()
	if err == errFmsNotRunning {
		check.State, check.Detail = CheckOk, "Set when Galaxia starts"
		return check
	}
	if err != nil {
		check.State, check.Detail = CheckFail, capitalize(err.Error())
		return check
	}
	if status.AccessPointConfigured && status.AccessPointAddress == mode.Radio.Address && !status.SwitchManaged {
		check.State, check.Detail = CheckOk, "The access point at "+status.AccessPointAddress+
			" is set up for every match; the switch is left alone"
		return check
	}
	// The change sets them itself (its "Galaxia's field network" step), so this does not stop it.
	check.State, check.Fix, check.FixLabel = CheckWarn, "network", "Set them now"
	switch {
	case status.SwitchManaged:
		check.Detail = "\"Configure the Layer 3 switch\" is on, which sends Cisco commands the ProCurve refuses."
	case !status.AccessPointConfigured:
		check.Detail = "The access point is not set up for each match, so robots cannot join their team's network."
	default:
		check.Detail = fmt.Sprintf("The access point's address is %s, not %s.", status.AccessPointAddress,
			mode.Radio.Address)
	}
	if mode.Radio.TeamAccessPoint == nil {
		check.Detail += " The change sets them."
	} else {
		check.State = CheckFail
	}
	return check
}

func checkLogins(fieldStatus func() (*FieldStatus, error)) *Check {
	check := &Check{Id: "logins", Title: "Admin password"}
	status, err := fieldStatus()
	if err != nil {
		check.State, check.Detail = CheckWarn, "Checked once Galaxia runs"
		return check
	}
	if status.AdminPasswordSet {
		check.State, check.Detail = CheckOk, "Only the admin login can start a match"
		return check
	}
	check.State, check.Fix, check.FixLabel = CheckWarn, "lock", "Set one"
	check.Detail = "There is none: anyone on the field network, a phone included, can open Match Play."
	return check
}

func checkFirewall(ctx context.Context, hardware Hardware) *Check {
	check := &Check{Id: "firewall", Title: "Firewall"}
	open, err := hardware.FirewallOpen(ctx)
	switch {
	case err != nil:
		check.State, check.Detail = CheckWarn, capitalize(err.Error())
	case open:
		check.State, check.Detail = CheckOk, "Driver stations, devices and phones can reach this computer"
	default:
		// The change goes through without it, but leaves the field unable to reach this computer.
		check.State, check.Fix, check.FixLabel = CheckWarn, "firewall", "Open it"
		check.Detail = "Windows may block driver stations, field devices and phones from this computer. The change " +
			"does not open it: press Open it."
	}
	return check
}

// Fix makes one of the fixes a preflight offers ("network" or "firewall").
func (controller *Controller) Fix(ctx context.Context, modeId, fix string) error {
	switch fix {
	case "network":
		mode := controller.Profile.Modes[modeId]
		if mode == nil {
			return fmt.Errorf("there is no mode %q", modeId)
		}
		return controller.Hardware.SetFieldNetwork(ctx, mode.Radio.Address, controller.Profile.Radio.Password)
	case "firewall":
		return controller.Hardware.OpenFirewall(ctx)
	}
	return fmt.Errorf("there is no fix %q", fix)
}

// Lock sets Galaxia's admin password, so that only the admin login can start a match, and keeps the admin API token
// Galaxia makes for this app in the profile.
func (controller *Controller) Lock(ctx context.Context, adminPassword string) error {
	token, err := controller.Hardware.LockFms(ctx, adminPassword)
	if err != nil {
		return err
	}
	controller.Profile.Fms.Token = token
	return controller.Profile.Save()
}
