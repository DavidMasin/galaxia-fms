// The steps of a mode change, in the order that keeps everything reachable: this computer first gets both the
// field address and the radio's management address, the switch moves its VLANs (the FMS port and the switch's own
// address stay in VLAN 100 throughout), and only then is the radio flashed, since it comes back on the other side.

package fieldctl

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"time"
)

func (controller *Controller) plan(target string) []*Step {
	profile := controller.Profile
	mode := profile.Modes[target]
	var steps []*Step

	if !isRobotMode(mode) {
		steps = append(steps, controller.leaveRobotStep())
	}

	if mode.Address.Kind == "static" || mode.Address.Kind == "dhcp" {
		steps = append(steps, &Step{
			Id: "address", Title: "This computer's address",
			Detail: describeAddress(mode.Address, profile.Adapter),
			run: func(ctx context.Context, step *Step) error {
				have, _ := controller.Hardware.AdapterAddresses(profile.Adapter)
				if mode.Address.Kind == "static" && addressesMatch(mode.Address, have) {
					controller.log(step, "Already has %s.", strings.Join(have, ", "))
					return errSkip
				}
				controller.log(step, "Setting %s.", describeAddress(mode.Address, profile.Adapter))
				if err := controller.Hardware.SetAddress(ctx, profile.Adapter, mode.Address); err != nil {
					return err
				}
				// Windows takes a moment to bring a new static address up.
				time.Sleep(2 * time.Second)
				have, _ = controller.Hardware.AdapterAddresses(profile.Adapter)
				controller.log(step, "Now %s.", strings.Join(have, ", "))
				return nil
			},
		})
	}

	if len(mode.Switch.Ports) > 0 {
		driver := controller.Hardware.Switch()
		commands := driver.Commands(target)
		step := &Step{Id: "switch", Title: "Switch VLANs", Detail: describeVlans(profile, target)}
		step.run = func(ctx context.Context, step *Step) error {
			controller.mutex.Lock()
			lastId := controller.lastSwitchMode
			controller.mutex.Unlock()
			manual, byHand := driver.(ManualSwitchDriver)
			differs := false
			if byHand {
				// A switch the app can read but not set: nothing to do when it already has the mode's VLANs. What
				// it reads counts for more than what the app remembers setting, which a change made on the
				// switch's own page since would have left wrong.
				differences, err := manual.Verify(ctx, target)
				switch {
				case err != nil:
					controller.log(step, "Could not read the switch's VLANs: %v", err)
				case differences == "":
					controller.log(step, "The switch already has this mode's VLANs (read over SNMP).")
					return controller.switchSet(target, commands)
				default:
					differs = true
				}
			}
			// Moving between two modes with the same VLANs leaves the switch alone; running a mode again sets them.
			last := profile.Modes[lastId]
			if !differs && last != nil && lastId != target && reflect.DeepEqual(last.Switch.Ports, mode.Switch.Ports) {
				controller.log(step, "The switch already has this mode's VLANs (%s).", last.Title)
				return errSkip
			}
			if !byHand {
				controller.log(step, "%d commands for the %s.", len(commands), nonEmpty(profile.Switch.Model, "switch"))
			}
			err := driver.Apply(ctx, target, func(line string) { controller.log(step, "%s", line) })
			if err == ErrManualStep {
				instructions := manualVlanInstructions(profile, target)
				if byHand {
					instructions = manual.ManualSteps(ctx, target)
				}
				controller.update(func(*FieldState) {
					step.State = StepWaiting
					step.Manual = instructions
				})
				controller.log(step, "Waiting for the VLANs to be set by hand.")
				err = controller.waitForSwitch(ctx, step, manual, target)
				controller.update(func(*FieldState) { step.State = StepRunning; step.Manual = nil })
			}
			if err != nil {
				return err
			}
			return controller.switchSet(target, commands)
		}
		steps = append(steps, step)
	}

	steps = append(steps, &Step{
		Id: "radio", Title: "Radio firmware", Detail: describeRadio(profile, mode),
		run: func(ctx context.Context, step *Step) error { return controller.flashRadio(ctx, step, target) },
	})

	if mode.Radio.TeamAccessPoint != nil {
		steps = append(steps, &Step{
			Id: "radio-config", Title: "Radio as an access point",
			Detail: fmt.Sprintf("Team %d, so the robot's radio links to it", mode.Radio.TeamAccessPoint.TeamNumber),
			run: func(ctx context.Context, step *Step) error {
				return controller.configureTeamAccessPoint(ctx, step, mode)
			},
		})
	}

	switch mode.Fms {
	case "start":
		steps = append(steps, &Step{
			Id: "fms", Title: "Start Galaxia FMS", Detail: profile.Fms.Url,
			run: func(ctx context.Context, step *Step) error {
				if controller.Hardware.FmsRunning(ctx) {
					controller.log(step, "Already running.")
					return errSkip
				}
				return controller.Hardware.StartFms(ctx)
			},
		})
	case "stop":
		steps = append(steps, &Step{
			Id: "fms", Title: "Stop Galaxia FMS", Detail: "Not needed in this mode",
			run: func(ctx context.Context, step *Step) error {
				if !controller.Hardware.FmsRunning(ctx) {
					return errSkip
				}
				return controller.Hardware.StopFms(ctx)
			},
		})
	}

	if mode.Fms == "start" && mode.Radio.TeamAccessPoint == nil {
		steps = append(steps, &Step{
			Id: "galaxia-network", Title: "Galaxia's field network",
			Detail: "The access point set up for every match; the switch left alone",
			run: func(ctx context.Context, step *Step) error {
				status, err := controller.Hardware.FieldStatus(ctx)
				if err != nil {
					return err
				}
				if status.AccessPointConfigured && status.AccessPointAddress == mode.Radio.Address &&
					!status.SwitchManaged {
					return errSkip
				}
				controller.log(step, "Setting the access point at %s, and the switch to be left alone.",
					mode.Radio.Address)
				return controller.Hardware.SetFieldNetwork(ctx, mode.Radio.Address, profile.Radio.Password)
			},
		})
	}

	if mode.Fms == "start" && mode.Radio.TeamAccessPoint == nil && profile.RobotRadio.Ready() {
		robot := profile.RobotRadio
		steps = append(steps, &Step{
			Id: "galaxia-team-key", Title: "Your robot's Wi-Fi key in Galaxia",
			Detail: fmt.Sprintf("Team %d gets the robot radio's 6 GHz key, so the robot links in matches",
				robot.TeamNumber),
			run: func(ctx context.Context, step *Step) error {
				key, _, err := controller.Hardware.TeamWpaKey(ctx, robot.TeamNumber)
				if err == nil && key == robot.WpaKey6 {
					return errSkip
				}
				if err = controller.Hardware.SetTeamWpaKey(ctx, robot.TeamNumber, robot.WpaKey6); err != nil {
					// The field works without it; the Radio tab says so and can try again.
					controller.log(step, "Galaxia did not take the key (%s): set it on the Radio tab.",
						shortError(err))
					return errSkip
				}
				controller.log(step, "Galaxia has team %d's key.", robot.TeamNumber)
				return nil
			},
		})
	}

	if mode.Fms == "start" {
		own := mode.DriverStationsInControl()
		title, detail := "The FMS enables robots", "Driver stations connect to the FMS"
		if own {
			title, detail = "Driver stations in control", "The FMS turns driver stations away; each enables its robot"
		}
		steps = append(steps, &Step{
			Id: "driver-stations", Title: title, Detail: detail,
			run: func(ctx context.Context, step *Step) error {
				// Galaxia takes a moment to answer after it starts.
				var current bool
				var err error
				for attempt := 0; attempt < 15; attempt++ {
					if current, err = controller.Hardware.DriverStationControl(ctx); err == nil {
						break
					}
					select {
					case <-ctx.Done():
						return ctx.Err()
					case <-time.After(time.Second):
					}
				}
				if err != nil {
					return err
				}
				if current == own {
					return errSkip
				}
				return controller.Hardware.SetDriverStationControl(ctx, own)
			},
		})
	}

	if mode.Fms != "start" && mode.Fms != "stop" {
		steps = append(steps, &Step{
			Id: "driver-stations", Title: "Driver stations off Galaxia",
			Detail: "Galaxia, if it is still running, turns driver stations away so none shows the FMS",
			run: func(ctx context.Context, step *Step) error {
				if !controller.Hardware.FmsRunning(ctx) {
					return errSkip
				}
				err := controller.turnDriverStationsAway(ctx, step)
				if err != nil && !errors.Is(err, errSkip) {
					// The field works in this mode all the same; closing Galaxia keeps the driver stations off it.
					controller.log(step, "Galaxia did not turn driver stations away (%s): close Galaxia FMS "+
						"while in this mode.", shortError(err))
					return errSkip
				}
				return err
			},
		})
	}

	steps = append(steps, &Step{
		Id: "verify", Title: "Check everything", Detail: "The radio answers in the new mode",
		run: func(ctx context.Context, step *Step) error {
			radio := controller.Hardware.Radio(mode.Radio.Address)
			status, err := radio.Status(ctx)
			if err != nil {
				return fmt.Errorf("the radio does not answer at %s: %w", mode.Radio.Address, err)
			}
			if err = radioMatches(mode, status); err != nil {
				return err
			}
			controller.log(step, "Radio: %s, %s.", status.Version, nonEmpty(status.Mode, "field access point"))
			if mode.Fms == "start" && !controller.Hardware.FmsRunning(ctx) {
				return fmt.Errorf("Galaxia FMS is not answering at %s", profile.Fms.Url)
			}
			if mode.Fms == "start" {
				own, err := controller.Hardware.DriverStationControl(ctx)
				if err != nil {
					return err
				}
				if own != mode.DriverStationsInControl() {
					return errors.New("Galaxia's driver station control did not change")
				}
			}
			controller.log(step, "%s is ready.", mode.Title)
			return nil
		},
	})
	for _, step := range steps {
		step.State = StepPending
		step.Progress = -1
	}
	return steps
}

// flashRadio finds the radio wherever it is, and flashes it if it is not on this mode's firmware.
func (controller *Controller) flashRadio(ctx context.Context, step *Step, target string) error {
	profile := controller.Profile
	mode := profile.Modes[target]
	if err := controller.waitForEarlierFlash(ctx, step); err != nil {
		return err
	}
	current, currentAddress := controller.findRadio(ctx)
	if current == nil {
		// It may be rebooting: from a change a moment ago (back at the new mode's address) or from one cancelled
		// while it took its settings (back at the old one). Every mode's address is asked until it answers.
		controller.setDetail(step, "Looking for the radio", -1)
		deadline := time.Now().Add(radioLookTime)
		for current == nil && time.Now().Before(deadline) {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(radioPollInterval):
			}
			current, currentAddress = controller.findRadio(ctx)
		}
		if current == nil {
			return fmt.Errorf("the radio does not answer at any mode's address (%s); is it powered, and its "+
				"cable in %s?", radioAddresses(profile), radioPortText(profile))
		}
	}
	if currentAddress == mode.Radio.Address && radioMatches(mode, current) == nil {
		controller.log(step, "The radio already runs %s at %s.", current.Version, currentAddress)
		return errSkip
	}
	controller.log(step, "Found the radio at %s, running %s.", currentAddress, current.Version)
	path, checksum, err := profile.Firmware(target)
	if err != nil && !controller.Simulated {
		return err
	}
	controller.log(step, "Uploading %s.", filepath.Base(path))
	lastPercent := -1
	err = controller.Hardware.Radio(currentAddress).UploadFirmware(ctx, path, checksum, func(sent, total int64) {
		if total <= 0 {
			return
		}
		fraction := float64(sent) / float64(total)
		if percent := int(fraction * 100); percent/5 != lastPercent/5 {
			lastPercent = percent
			controller.setDetail(step, fmt.Sprintf("Uploading, %d%%", percent), fraction*0.3)
		}
	})
	if err != nil {
		return fmt.Errorf("the upload failed: %w", err)
	}
	controller.log(step, "The radio took the firmware. It flashes and reboots now: two to three minutes. Do not "+
		"unplug it.")
	start := time.Now()
	controller.mutex.Lock()
	controller.flashTarget, controller.flashStarted = target, start
	controller.mutex.Unlock()
	status, err := WaitForRadio(ctx, controller.Hardware.Radio(mode.Radio.Address), flashTime,
		func(status *RadioStatus) error { return radioMatches(mode, status) },
		func(elapsed time.Duration, err error) {
			fraction := 0.3 + 0.65*min(1, elapsed.Seconds()/150)
			controller.setDetail(step, fmt.Sprintf("Flashing and rebooting, %s", elapsed.Round(time.Second)),
				fraction)
		})
	if err != nil {
		if ctx.Err() != nil {
			// The radio has the image and goes on flashing whatever happens here.
			return errFlashingOn
		}
		return err
	}
	controller.log(step, "Back after %s, running %s.", time.Since(start).Round(time.Second), status.Version)
	controller.mutex.Lock()
	controller.flashTarget = ""
	controller.mutex.Unlock()
	return nil
}

// radioLookTime is how long a radio that does not answer is looked for: long enough for it to finish a reboot.
const radioLookTime = 90 * time.Second

// flashTime is the longest a radio takes to flash a firmware image and come back.
const flashTime = 6 * time.Minute

// findRadio looks for the radio at each mode's address, and says what it runs and where.
func (controller *Controller) findRadio(ctx context.Context) (*RadioStatus, string) {
	profile := controller.Profile
	for _, id := range profile.ModeIds() {
		address := profile.Modes[id].Radio.Address
		if address == "" {
			continue
		}
		if status, err := controller.Hardware.Radio(address).Status(ctx); err == nil {
			return status, address
		}
	}
	return nil, ""
}

// waitForEarlierFlash waits, after a change that was cancelled while the radio flashed, until the radio comes back
// with the firmware it took. Until then it answers with its old firmware or not at all, and a change that looked at
// it would skip the flash (and see it come back in the other firmware later) or say it is not plugged in.
func (controller *Controller) waitForEarlierFlash(ctx context.Context, step *Step) error {
	controller.mutex.Lock()
	target, started := controller.flashTarget, controller.flashStarted
	controller.mutex.Unlock()
	mode := controller.Profile.Modes[target]
	if target == "" || mode == nil || time.Since(started) > flashTime {
		return nil
	}
	controller.log(step, "The radio is still flashing the firmware for %s from the change that was cancelled; "+
		"waiting for it to come back.", mode.Title)
	for time.Since(started) < flashTime {
		if status, err := controller.Hardware.Radio(mode.Radio.Address).Status(ctx); err == nil &&
			radioMatches(mode, status) == nil {
			controller.log(step, "The radio is back, running %s.", status.Version)
			break
		}
		controller.setDetail(step, fmt.Sprintf("Waiting for the radio to finish flashing, %s",
			time.Since(started).Round(time.Second)), -1)
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(radioPollInterval):
		}
	}
	controller.mutex.Lock()
	if controller.flashStarted.Equal(started) {
		controller.flashTarget = ""
	}
	controller.mutex.Unlock()
	return nil
}

// errFlashingOn is a change stopped after the radio took its firmware, which it flashes all the same.
var errFlashingOn = errors.New("Cancelled, but the radio had already taken the new firmware and is flashing it: " +
	"leave it powered and plugged in. The next mode change waits for it to come back (two to three minutes)")

func (controller *Controller) configureTeamAccessPoint(ctx context.Context, step *Step, mode *ModeConfig) error {
	config := *mode.Radio.TeamAccessPoint
	if config.WpaKey6 == "" {
		return errors.New("no Wi-Fi key is saved for the robot: enter the robot radio's 6 GHz key on the Radio tab " +
			"(8 to 16 letters and digits, the same one the robot radio has), save, and try again")
	}
	config.WpaKey24 = config.wpaKey24()
	radio := controller.Hardware.Radio(mode.Radio.Address)
	status, err := radio.Status(ctx)
	if err != nil {
		return err
	}
	// A radio that says which key it has is given the saved one when it has another; an older one is not asked.
	sameKey := true
	if config.WpaKey6 != "" {
		if same := status.NetworkStatus6.KeyIs(config.WpaKey6); same != nil {
			sameKey = *same
		}
	}
	if status.Mode == "TEAM_ACCESS_POINT" && status.TeamNumber == config.TeamNumber && sameKey {
		controller.log(step, "Already an access point for team %d.", config.TeamNumber)
		return errSkip
	}
	controller.log(step, "Configuring access point mode for team %d.", config.TeamNumber)
	if err = radio.ConfigureTeamAccessPoint(ctx, config); err != nil {
		return err
	}
	_, err = WaitForRadio(ctx, radio, 2*time.Minute, func(status *RadioStatus) error {
		if status.Mode != "TEAM_ACCESS_POINT" || status.Status != "ACTIVE" {
			return fmt.Errorf("still %s", strings.ToLower(nonEmpty(status.Status, "configuring")))
		}
		return nil
	}, func(elapsed time.Duration, err error) {
		controller.setDetail(step, fmt.Sprintf("Applying, %s", elapsed.Round(time.Second)), -1)
	})
	return err
}

func radioAddresses(profile *Profile) string {
	var addresses []string
	for _, id := range profile.ModeIds() {
		if address := profile.Modes[id].Radio.Address; address != "" {
			addresses = append(addresses, address)
		}
	}
	return strings.Join(addresses, ", ")
}

func describeAddress(address AddressMode, adapter string) string {
	switch address.Kind {
	case "dhcp":
		return fmt.Sprintf("%s takes an address by DHCP", adapter)
	case "static":
		text := fmt.Sprintf("%s: %s", adapter, address.Ip)
		for _, extra := range address.Extra {
			ip, _, _ := SplitAddress(extra)
			text += " and " + ip
		}
		return text
	}
	return "Left as it is"
}

func describeVlans(profile *Profile, modeId string) string {
	vlans := map[int]bool{}
	for _, ports := range profile.Modes[modeId].Switch.Ports {
		vlans[ports.Untagged] = true
	}
	if len(vlans) == 1 {
		for vlan := range vlans {
			return fmt.Sprintf("Every port in VLAN %d", vlan)
		}
	}
	return fmt.Sprintf("Stations on their own VLANs, the access point on a trunk (%d VLANs)", len(vlans))
}

func describeRadio(profile *Profile, mode *ModeConfig) string {
	if mode.Radio.TeamAccessPoint != nil {
		return "Vivid-Hosting radio firmware, at " + mode.Radio.Address
	}
	return "Field access point firmware, at " + mode.Radio.Address
}

// switchPollInterval is how often a switch set by hand is read while the app waits for it.
var switchPollInterval = 5 * time.Second

// switchSet records that the switch has a mode's VLANs.
func (controller *Controller) switchSet(target string, commands []string) error {
	controller.mutex.Lock()
	controller.lastSwitchMode = target
	controller.network.applied = strings.Join(commands, "\n")
	controller.mutex.Unlock()
	_ = os.WriteFile(controller.statePath, []byte(target), 0o600)
	_ = os.WriteFile(controller.statePath+".network", []byte(strings.Join(commands, "\n")), 0o600)
	return nil
}

// waitForSwitch waits for David to set the VLANs by hand: until he says so, or, on a switch the app can read,
// until it has them.
func (controller *Controller) waitForSwitch(ctx context.Context, step *Step, manual ManualSwitchDriver,
	target string) error {
	lastReport := ""
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-controller.manualDone:
			if manual != nil {
				// David says it is done; the change goes on, but he is told if the switch says otherwise.
				if differences, err := manual.Verify(ctx, target); err == nil && differences != "" {
					controller.log(step, "Done was pressed, but the switch still reads differently: %s. Going on; "+
						"if robots do not link, set these and run the mode again.", differences)
				}
			}
			return nil
		case <-time.After(switchPollInterval):
		}
		if manual == nil {
			continue
		}
		differences, err := manual.Verify(ctx, target)
		if err != nil {
			// Without SNMP the app cannot see the clicks land, so only Done goes on: say so once.
			if report := "unreadable"; lastReport != report {
				lastReport = report
				controller.log(step, "Cannot read the switch over SNMP (%v): press Done once the VLANs are set.",
					err)
			}
			continue
		}
		if differences == "" {
			controller.log(step, "The switch has the mode's VLANs now (read over SNMP).")
			return nil
		}
		if differences != lastReport {
			lastReport = differences
			controller.log(step, "Still to do: %s.", differences)
		}
	}
}

// manualVlanInstructions is the layout as a person sets it on a switch's web page.
func manualVlanInstructions(profile *Profile, modeId string) []string {
	var lines []string
	for _, plan := range PlanVlans(profile, modeId) {
		var parts []string
		if len(plan.Untagged) > 0 {
			parts = append(parts, "untagged on ports "+PortList(plan.Untagged))
		}
		if len(plan.Tagged) > 0 {
			parts = append(parts, "tagged on ports "+PortList(plan.Tagged))
		}
		if len(plan.Untag) > 0 {
			parts = append(parts, "no longer tagged on ports "+PortList(plan.Untag))
		}
		if len(parts) > 0 {
			lines = append(lines, fmt.Sprintf("VLAN %d (%s): %s", plan.Vlan, plan.Name, strings.Join(parts, "; ")))
		}
	}
	return lines
}

func nonEmpty(value, fallback string) string {
	if value == "" {
		return fallback
	}
	return value
}

// radioPortText is where the field radio's cable goes, for messages: "switch port 7".
func radioPortText(profile *Profile) string {
	if port := profile.Switch.Ports["ap"]; port > 0 {
		return fmt.Sprintf("switch port %d", port)
	}
	return "its switch port"
}
