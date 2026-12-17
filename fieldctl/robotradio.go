// The team's own robot radio, a VH-109 in robot radio mode. It joins the 6 GHz network named after its team number
// with its key, wherever that network is: the field radio as an access point in normal mode, or the network Galaxia
// gives the field radio for the team in each match in FMS mode. So the field app keeps one team number and key
// (the profile's robot_radio), makes normal mode's field radio with them, gives Galaxia the same key for the team in
// FMS mode, and can program a robot radio plugged into the field with them: a robot radio programmed once links in
// every mode.

package fieldctl

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// DefaultRobotRadioAddress is a VH-109's fixed management address on its wired ports, whatever it is set to.
const DefaultRobotRadioAddress = "192.168.69.1"

// robotRadioKeyPattern is what a VH-109 takes as a robot radio's key: 8 to 16 letters and digits.
var robotRadioKeyPattern = regexp.MustCompile(`^[A-Za-z0-9]{8,16}$`)

// RobotRadioTeamAddress is the address a robot radio has on its team's network, 10.TE.AM.1.
func RobotRadioTeamAddress(team int) string {
	return fmt.Sprintf("10.%d.%d.1", team/100, team%100)
}

// Ready says whether the settings are enough to program a robot radio.
func (settings RobotRadioSettings) Ready() bool {
	return settings.TeamNumber > 0 && settings.WpaKey6 != ""
}

// address is where the field app looks for a robot radio to program.
func (settings RobotRadioSettings) address() string {
	return nonEmpty(strings.TrimSpace(settings.Address), DefaultRobotRadioAddress)
}

// adoptTeamAccessPoint gives a profile saved before the robot radio had a place of its own normal mode's team and
// keys, and says whether it did.
func (profile *Profile) adoptTeamAccessPoint() bool {
	robot := &profile.RobotRadio
	if robot.TeamNumber != 0 {
		return false
	}
	for _, id := range profile.ModeIds() {
		mode := profile.Modes[id]
		if teamAp := mode.Radio.TeamAccessPoint; teamAp != nil && mode.RadioFrom == "" && teamAp.TeamNumber > 0 {
			robot.TeamNumber, robot.WpaKey6, robot.WpaKey24 = teamAp.TeamNumber, teamAp.WpaKey6, teamAp.WpaKey24
			return true
		}
	}
	return false
}

// applyRobotRadio makes every access point mode use the robot radio's team and keys, so they are kept in one place.
func (profile *Profile) applyRobotRadio() {
	robot := profile.RobotRadio
	if robot.TeamNumber == 0 {
		return
	}
	for _, mode := range profile.Modes {
		if teamAp := mode.Radio.TeamAccessPoint; teamAp != nil && mode.RadioFrom == "" {
			teamAp.TeamNumber, teamAp.WpaKey6 = robot.TeamNumber, robot.WpaKey6
			// The access point's own 2.4 GHz network, for a laptop, has the robot radio's 2.4 GHz key too.
			teamAp.WpaKey24 = robot.WpaKey24
		}
	}
}

// wpaKey24 is the key for the access point's 2.4 GHz network. The radio refuses an empty one ("invalid wpaKey24
// length: 0"), and profiles saved without one are common, so the 6 GHz key serves when none was chosen.
func (config TeamAccessPoint) wpaKey24() string {
	return nonEmpty(config.WpaKey24, config.WpaKey6)
}

// usesTeamAccessPoint says whether a mode makes the field radio an access point for the robot.
func (profile *Profile) usesTeamAccessPoint() bool {
	for _, mode := range profile.Modes {
		if mode.Radio.TeamAccessPoint != nil && mode.RadioFrom == "" {
			return true
		}
	}
	return false
}

// validateRobotRadio checks the robot radio's settings as the radio would take them.
func (profile *Profile) validateRobotRadio() []string {
	problems := profile.RobotRadio.problems()
	if profile.RobotRadio.TeamNumber == 0 && profile.usesTeamAccessPoint() {
		// Normal mode's field radio would be an access point for no team.
		problems = append(problems, "enter the robot's team number on the Radio tab")
	}
	return problems
}

// Check says what the radio would refuse in the settings.
func (settings RobotRadioSettings) Check() error {
	if problems := settings.problems(); len(problems) > 0 {
		return errors.New(strings.Join(problems, "; "))
	}
	return nil
}

func (settings RobotRadioSettings) problems() []string {
	var problems []string
	if settings.TeamNumber < 0 || settings.TeamNumber > 25499 {
		problems = append(problems, fmt.Sprintf("the robot radio's team number must be 1 to 25499, not %d",
			settings.TeamNumber))
	}
	if settings.WpaKey6 != "" && !robotRadioKeyPattern.MatchString(settings.WpaKey6) {
		problems = append(problems, "the robot radio's 6 GHz key must be 8 to 16 letters and digits")
	}
	if settings.WpaKey24 != "" && !robotRadioKeyPattern.MatchString(settings.WpaKey24) {
		problems = append(problems, "the robot radio's 2.4 GHz key must be 8 to 16 letters and digits")
	}
	return problems
}

// RobotRadioReport is what a radio at the robot radio address said, for the Radio tab.
type RobotRadioReport struct {
	Address   string `json:"address"`
	Reachable bool   `json:"reachable"`
	Version   string `json:"version,omitempty"`
	// "robot radio", "access point" or "field access point firmware".
	Kind       string `json:"kind,omitempty"`
	TeamNumber int    `json:"teamNumber,omitempty"`
	// Its 6 GHz network: whether it has joined one, and whether its key is the saved one (nil when it cannot tell).
	Linked     bool  `json:"linked"`
	KeyMatches *bool `json:"keyMatches,omitempty"`
	// Programmed with the saved team number and key.
	Ready  bool   `json:"ready"`
	Detail string `json:"detail"`
}

// CheckRobotRadio asks the radio at the address what it is and whether it has the saved team number and key.
func CheckRobotRadio(ctx context.Context, hardware Hardware, address, password string,
	settings RobotRadioSettings) *RobotRadioReport {
	report := &RobotRadioReport{Address: address}
	checkCtx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	status, err := radioAt(hardware, address, password).Status(checkCtx)
	if err != nil {
		report.Detail = "No radio answers at " + address + ". Is it powered, with its DS or RIO port cabled to " +
			"the switch, and is this computer on the radio's management network (192.168.69.x)? " + shortError(err)
		return report
	}
	describeRobotRadio(report, status, settings)
	return report
}

func describeRobotRadio(report *RobotRadioReport, status *RadioStatus, settings RobotRadioSettings) {
	report.Reachable, report.Version, report.TeamNumber = true, status.Version, status.TeamNumber
	switch {
	case status.IsAccessPointFirmware():
		report.Kind, report.TeamNumber = "field access point firmware", 0
		report.Detail = "This radio runs the field access point firmware: it is the field radio, not a robot radio."
		return
	case status.Mode == "TEAM_ACCESS_POINT":
		report.Kind = "access point"
		report.Detail = fmt.Sprintf("This radio is an access point for team %d: most likely the field radio in "+
			"normal mode, which has the same address. Unplug the field radio's cable, or program the robot radio "+
			"with the field in FMS mode.", status.TeamNumber)
		return
	}
	report.Kind = "robot radio"
	if link := status.NetworkStatus6; link != nil {
		report.Linked = link.IsLinked
		if settings.WpaKey6 != "" {
			report.KeyMatches = link.KeyIs(settings.WpaKey6)
		}
	}
	keyOk := report.KeyMatches == nil || *report.KeyMatches
	report.Ready = settings.Ready() && status.TeamNumber == settings.TeamNumber && keyOk
	switch {
	case !settings.Ready():
		report.Detail = fmt.Sprintf("A robot radio for team %d. Save a team number and 6 GHz key above to program it.",
			status.TeamNumber)
	case status.TeamNumber != settings.TeamNumber:
		report.Detail = fmt.Sprintf("A robot radio for team %d, not %d. Program it to make it this field's robot.",
			status.TeamNumber, settings.TeamNumber)
	case !keyOk:
		report.Detail = fmt.Sprintf("A robot radio for team %d, with another 6 GHz key. Program it to give it the "+
			"saved key.", status.TeamNumber)
	case report.KeyMatches == nil:
		report.Detail = fmt.Sprintf("A robot radio for team %d. Its firmware does not say which key it has: program "+
			"it to be sure.", status.TeamNumber)
	case report.Linked:
		report.Detail = fmt.Sprintf("Programmed for team %d with the saved key, and linked to the field.",
			status.TeamNumber)
	default:
		report.Detail = fmt.Sprintf("Programmed for team %d with the saved key. It links once the field radio has "+
			"the team's network (normal mode, or a match in FMS mode with the team in it).", status.TeamNumber)
	}
}

// ProgramRobotRadio makes the radio at the address a robot radio with the saved team number and keys, and waits
// for it to come back with them. It refuses the field radio.
func ProgramRobotRadio(ctx context.Context, hardware Hardware, address, password string,
	settings RobotRadioSettings) (*RobotRadioReport, error) {
	if !settings.Ready() {
		return nil, errors.New("save the robot's team number and 6 GHz key first")
	}
	if settings.WpaKey24 == "" {
		// The radio needs a 2.4 GHz key too; the 6 GHz one serves when none was chosen.
		settings.WpaKey24 = settings.WpaKey6
	}
	report := CheckRobotRadio(ctx, hardware, address, password, settings)
	if !report.Reachable || report.Kind != "robot radio" {
		return report, errors.New(report.Detail)
	}
	radio := radioAt(hardware, address, password)
	if err := radio.ConfigureRobotRadio(ctx, settings); err != nil {
		return report, err
	}
	// A radio reached at its old team's address moves to the new team's; its management address stays.
	if address == RobotRadioTeamAddress(report.TeamNumber) {
		address = RobotRadioTeamAddress(settings.TeamNumber)
		radio = radioAt(hardware, address, password)
	}
	status, err := WaitForRadio(ctx, radio, 2*time.Minute, func(status *RadioStatus) error {
		if status.Mode != "TEAM_ROBOT_RADIO" || status.TeamNumber != settings.TeamNumber {
			return fmt.Errorf("still team %d", status.TeamNumber)
		}
		if status.Status != "" && status.Status != "ACTIVE" {
			return fmt.Errorf("still %s", strings.ToLower(status.Status))
		}
		return nil
	}, nil)
	if err != nil {
		return report, err
	}
	report = &RobotRadioReport{Address: address}
	describeRobotRadio(report, status, settings)
	return report, nil
}

// radioAt is a radio's API at an address, with a password when one is given.
func radioAt(hardware Hardware, address, password string) RadioApi {
	radio := hardware.Radio(address)
	if real, ok := radio.(*Radio); ok && password != "" {
		real.Password = password
	}
	return radio
}

// RadioSetupView is what the Radio tab shows about the team's network in each place it is kept.
type RadioSetupView struct {
	TeamNumber int    `json:"teamNumber"`
	Ssid       string `json:"ssid"`
	KeySet     bool   `json:"keySet"`
	// The robot radio's address on its team's network, and where the field app looks for one to program.
	TeamAddress  string `json:"teamAddress"`
	RobotAddress string `json:"robotAddress"`
	// The field radio now: which mode's firmware it runs, and whether it has the team's network with the key.
	FieldRadio RadioPlace `json:"fieldRadio"`
	// Galaxia's WPA key for the team, which it gives the field radio in FMS mode.
	Galaxia RadioPlace `json:"galaxia"`
}

// RadioPlace is one place the team's network is kept, and whether it matches the saved one.
type RadioPlace struct {
	// ok, warn, bad or off (nothing to say, such as Galaxia not running).
	Level  string `json:"level"`
	Detail string `json:"detail"`
	// Galaxia's key can be set from here.
	CanFix bool `json:"canFix,omitempty"`
}

// RadioSetup looks at the field radio and Galaxia for the Radio tab.
func (controller *Controller) RadioSetup(ctx context.Context) *RadioSetupView {
	profile := controller.Profile
	robot := profile.RobotRadio
	view := &RadioSetupView{TeamNumber: robot.TeamNumber, KeySet: robot.WpaKey6 != "",
		RobotAddress: robot.address()}
	if robot.TeamNumber > 0 {
		view.Ssid, view.TeamAddress = strconv.Itoa(robot.TeamNumber), RobotRadioTeamAddress(robot.TeamNumber)
	}
	view.FieldRadio = controller.fieldRadioPlace(ctx, robot)
	view.Galaxia = controller.galaxiaPlace(ctx, robot)
	return view
}

func (controller *Controller) fieldRadioPlace(ctx context.Context, robot RobotRadioSettings) RadioPlace {
	if !robot.Ready() {
		return RadioPlace{Level: "warn", Detail: "No team number and 6 GHz key are saved yet: enter them above and " +
			"Save. The field radio and the robot radio need the same ones."}
	}
	state := controller.State()
	if !state.Radio.Reachable {
		return RadioPlace{Level: "bad", Detail: "The field radio does not answer, so it cannot be checked."}
	}
	checkCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	status, err := controller.Hardware.Radio(state.Radio.Address).Status(checkCtx)
	if err != nil {
		return RadioPlace{Level: "bad", Detail: "The field radio did not answer: " + shortError(err)}
	}
	ssid := strconv.Itoa(robot.TeamNumber)
	if status.IsAccessPointFirmware() {
		for _, station := range StationRoles {
			link := status.StationStatuses[station]
			if link == nil || link.Ssid != ssid {
				continue
			}
			text := fmt.Sprintf("FMS mode: Galaxia gave the field radio team %s's network at %s", ssid,
				stationLabel(station))
			if same := link.KeyIs(robot.WpaKey6); same != nil && !*same {
				return RadioPlace{Level: "bad", Detail: text + ", with another key than the saved one. Set " +
					"Galaxia's key below, then load the match again."}
			}
			if link.IsLinked {
				return RadioPlace{Level: "ok", Detail: text + ", and the robot is linked."}
			}
			return RadioPlace{Level: "ok", Detail: text + ". The robot has not linked yet."}
		}
		return RadioPlace{Level: "off", Detail: fmt.Sprintf("FMS mode: the field radio gets team %s's network when "+
			"Galaxia loads a match with the team in it.", ssid)}
	}
	if status.Mode != "TEAM_ACCESS_POINT" {
		return RadioPlace{Level: "warn", Detail: "Normal mode, but the field radio is not an access point yet: " +
			"switch to normal mode on the Field tab to make it one."}
	}
	if status.TeamNumber != robot.TeamNumber {
		return RadioPlace{Level: "bad", CanFix: true, Detail: fmt.Sprintf("Normal mode: the field radio is an "+
			"access point for team %d, not %d.", status.TeamNumber, robot.TeamNumber)}
	}
	if same := status.NetworkStatus6.KeyIs(robot.WpaKey6); same != nil && !*same {
		return RadioPlace{Level: "bad", CanFix: true, Detail: fmt.Sprintf("Normal mode: the field radio is an "+
			"access point for team %d with another key than the saved one.", status.TeamNumber)}
	}
	text := fmt.Sprintf("Normal mode: the field radio is the access point %s with the saved key", ssid)
	if status.NetworkStatus6 != nil && status.NetworkStatus6.IsLinked {
		return RadioPlace{Level: "ok", Detail: text + ", and the robot is linked."}
	}
	return RadioPlace{Level: "ok", Detail: text + ". The robot has not linked yet."}
}

func (controller *Controller) galaxiaPlace(ctx context.Context, robot RobotRadioSettings) RadioPlace {
	if !robot.Ready() {
		return RadioPlace{Level: "off", Detail: "Save a team number and key first."}
	}
	checkCtx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	key, exists, err := controller.Hardware.TeamWpaKey(checkCtx, robot.TeamNumber)
	switch {
	case err != nil:
		return RadioPlace{Level: "off", Detail: "Galaxia did not answer (" + shortError(err) + "). Each switch " +
			"to FMS mode gives it the key."}
	case !exists:
		return RadioPlace{Level: "warn", CanFix: true, Detail: fmt.Sprintf("Team %d is not in Galaxia's team "+
			"list. Give Galaxia the key to add it.", robot.TeamNumber)}
	case key != robot.WpaKey6:
		return RadioPlace{Level: "bad", CanFix: true, Detail: fmt.Sprintf("Galaxia has another WPA key for team "+
			"%d, so the robot would not link in FMS mode.", robot.TeamNumber)}
	}
	return RadioPlace{Level: "ok", Detail: fmt.Sprintf("Galaxia has the saved key for team %d.", robot.TeamNumber)}
}

// SyncGalaxiaKey gives Galaxia the robot radio's 6 GHz key for its team, adding the team when it is missing.
func (controller *Controller) SyncGalaxiaKey(ctx context.Context) error {
	robot := controller.Profile.RobotRadio
	if !robot.Ready() {
		return errors.New("save the robot's team number and 6 GHz key first")
	}
	return controller.Hardware.SetTeamWpaKey(ctx, robot.TeamNumber, robot.WpaKey6)
}

// ApplyFieldRadio gives the field radio, as normal mode's access point, the saved team number and key now, without
// a whole mode change.
func (controller *Controller) ApplyFieldRadio(ctx context.Context) error {
	if controller.Busy() {
		return ErrBusy
	}
	state := controller.State()
	if !state.Radio.Reachable {
		return errors.New("the field radio does not answer")
	}
	for _, id := range controller.Profile.ModeIds() {
		mode := controller.Profile.Modes[id]
		if mode.Radio.TeamAccessPoint == nil || mode.RadioFrom != "" || mode.Radio.Address != state.Radio.Address {
			continue
		}
		radio := controller.Hardware.Radio(mode.Radio.Address)
		status, err := radio.Status(ctx)
		if err != nil {
			return err
		}
		if status.IsAccessPointFirmware() {
			break
		}
		if err = radio.ConfigureTeamAccessPoint(ctx, *mode.Radio.TeamAccessPoint); err != nil {
			return err
		}
		_, err = WaitForRadio(ctx, radio, 2*time.Minute, func(status *RadioStatus) error {
			if status.Mode != "TEAM_ACCESS_POINT" || status.Status != "ACTIVE" {
				return fmt.Errorf("still %s", strings.ToLower(nonEmpty(status.Status, "configuring")))
			}
			return nil
		}, nil)
		return err
	}
	return errors.New("the field radio is not in normal mode: in FMS mode Galaxia gives it the team's network")
}

// stationLabel is a station's name as people say it: red1 is Red 1.
func stationLabel(role string) string {
	if strings.HasPrefix(role, "red") {
		return "Red " + strings.TrimPrefix(role, "red")
	}
	return "Blue " + strings.TrimPrefix(role, "blue")
}
