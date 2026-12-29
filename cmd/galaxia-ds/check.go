// "Ready to drive": everything between this computer and the robot, in the order it has to work, each one looked at
// and said in words. The first that is not right says what to do; what cannot work before it is only marked as later.
// Looking changes nothing. A change to this computer happens on a press of the button beside it.

package main

import (
	"context"
	"errors"
	"fmt"
	"github.com/DavidMasin/galaxia-fms/dsctl"
	"github.com/DavidMasin/galaxia-fms/fieldctl"
	"github.com/DavidMasin/galaxia-fms/join"
	"log"
	"net"
	"net/url"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"
)

// readiness is the checks and what they come to.
type readiness struct {
	Ready bool   `json:"ready"`
	Title string `json:"title"`
	// The id of the check to put right first.
	Next   string            `json:"next,omitempty"`
	Checks []*fieldctl.Check `json:"checks"`
	// What the field app says is wrong with the field itself, which is put right on the field computer.
	Field []string `json:"field,omitempty"`
}

// checkFacts is what the checks are worked out from.
type checkFacts struct {
	settings settings
	field    fieldView
	// The field app runs on this computer.
	fieldHere bool
	conflict  string
	adapters  []dsctl.Adapter
	// Whether this computer can say if the Driver Station runs (Windows), where it is and whether it runs.
	supported     bool
	driverStation programView
	panel         dsctl.PanelState
	robot         robotProbe
	// How Galaxia Join stands on this computer.
	reach reachView
}

// robotProbe is what the robot's own address answers.
type robotProbe struct {
	team int
	// Its computer answers, and a robot program serves its values.
	computer, program bool
	at                time.Time
	// How many times in a row it has answered the same.
	same int
}

// pause is how long to leave the robot alone. One that has just been switched on is seen within seconds; one that
// runs, or that has been the same for a minute, is asked every quarter of a minute.
func (probe robotProbe) pause() time.Duration {
	if probe.program || probe.same >= 12 {
		return 15 * time.Second
	}
	return 4 * time.Second
}

// The fixes a press on a check's button makes.
const (
	fixStation       = "station-" // and the station, as in station-R1
	fixDriverStation = "driver-station"
	fixAutoAddress   = "automatic-address"
	fixRobotAddress  = "robot-address"
	fixPutBack       = "fixed-address"
	fixReach         = "reach"
)

func teamNetwork(team int) string { return fmt.Sprintf("10.%d.%d.", team/100, team%100) }

// teamOf is the team whose network an address is on, or 0. A robot's network is 10.TE.AM.0/24; the field's own
// network (fieldNetwork, "10.0.100.") looks like team 100's.
func teamOf(address, fieldNetwork string) int {
	ip, network, err := net.ParseCIDR(address)
	if err != nil || ip.To4() == nil || strings.HasPrefix(address, fieldNetwork) {
		return 0
	}
	bytes := ip.To4()
	if ones, _ := network.Mask.Size(); ones != 24 || bytes[0] != 10 || bytes[2] > 99 {
		return 0
	}
	return int(bytes[1])*100 + int(bytes[2])
}

func (facts checkFacts) mode() *fieldctl.ModeView {
	if facts.field.State == nil {
		return nil
	}
	for i := range facts.field.State.Modes {
		if facts.field.State.Modes[i].Id == facts.field.State.Mode {
			return &facts.field.State.Modes[i]
		}
	}
	return nil
}

// fieldNetwork is the start of the field network's addresses, from the FMS's.
func (facts checkFacts) fieldNetwork() string {
	host := "10.0.100.5"
	if facts.field.State != nil {
		if parsed, err := url.Parse(facts.field.State.Fms.DriverStationUrl); err == nil &&
			net.ParseIP(parsed.Hostname()).To4() != nil {
			host = parsed.Hostname()
		}
	}
	return host[:strings.LastIndex(host, ".")+1]
}

func (facts checkFacts) health(station string) *fieldctl.StationHealth {
	if facts.field.State == nil {
		return nil
	}
	for i := range facts.field.State.Health {
		if strings.EqualFold(facts.field.State.Health[i].Station, station) {
			return &facts.field.State.Health[i]
		}
	}
	return nil
}

// team is the team this driver station drives: in the FMS modes the one Galaxia has at its station, and otherwise the
// one the field radio serves. 0 when it is not known, as with a field app from before it said.
func (facts checkFacts) team() int {
	mode := facts.mode()
	if mode == nil {
		return 0
	}
	if mode.UsesFms {
		if health := facts.health(facts.settings.Station); health != nil {
			return health.Team
		}
		return 0
	}
	return facts.field.State.Team
}

func stationName(station string) string {
	return map[string]string{"R": "Red ", "B": "Blue "}[station[:1]] + station[1:]
}

// stationPort is the switch port of the station, in words.
func (facts checkFacts) stationPort() string {
	if facts.settings.StationUnchosen {
		return "its station's port of the field switch"
	}
	if state := facts.field.State; state != nil {
		role := map[string]string{"R": "red", "B": "blue"}[facts.settings.Station[:1]] + facts.settings.Station[1:]
		if port := state.StationPorts[role]; port > 0 {
			return fmt.Sprintf("switch port %d (%s)", port, stationName(facts.settings.Station))
		}
	}
	return stationName(facts.settings.Station) + "'s port of the field switch"
}

// cables are the adapters a field cable is in now.
func (facts checkFacts) cables() []dsctl.Adapter {
	var cables []dsctl.Adapter
	for _, adapter := range facts.adapters {
		if adapter.Cable && adapter.Plugged && fieldctl.MaybeCableAdapter(adapter.Name) {
			cables = append(cables, adapter)
		}
	}
	return cables
}

// checkReadiness goes through everything, from this computer to the robot.
func checkReadiness(facts checkFacts) readiness {
	var checks []*fieldctl.Check
	add := func(check *fieldctl.Check, blocked bool) bool {
		if blocked {
			// It cannot be right before the one above it is.
			check = &fieldctl.Check{Id: check.Id, Title: check.Title, State: fieldctl.CheckWait,
				Detail: "Looked at once the ones above are right."}
		}
		checks = append(checks, check)
		return blocked || check.State != fieldctl.CheckOk
	}
	blocked := false
	if mode := facts.mode(); facts.settings.StationUnchosen && mode != nil && mode.UsesFms {
		// What a station's port and team should be cannot be said before the station. Without Galaxia there are no stations:
		// a programmer's laptop in normal mode is not asked for one.
		add(facts.checkStation(), false)
		blocked = true
	}
	if !facts.fieldHere {
		blocked = add(facts.checkCable(), false) || blocked
		blocked = add(facts.checkAddress(), blocked)
	}
	// A field app that answers is seen to, whatever the cable and the address are like.
	blocked = add(facts.checkField(), blocked && !facts.field.Found) || blocked
	dsBlocked := add(facts.checkDriverStation(), false)
	robotBlocked := add(facts.checkRobotRadio(), blocked)
	if facts.field.State == nil || !facts.field.State.Simulated {
		robotBlocked = add(facts.checkRobotComputer(), robotBlocked)
		add(facts.checkRobotProgram(), robotBlocked)
	}
	add(facts.checkStops(), dsBlocked && facts.panel.Route == "none")

	result := readiness{Ready: true, Checks: checks}
	for _, check := range checks {
		if check.State != fieldctl.CheckOk {
			result.Ready = false
			if result.Next == "" && check.State != fieldctl.CheckWait {
				result.Next, result.Title = check.Id, check.Title+": "+check.Detail
			}
		}
	}
	if state := facts.field.State; state != nil {
		for _, problem := range state.Problems {
			if problem.Level != fieldctl.ProblemWait {
				result.Field = append(result.Field, problem.Title)
			}
		}
	}
	return result
}

// checkStation asks for the station on a first start, and offers the one whose team's network this computer is on.
func (facts checkFacts) checkStation() *fieldctl.Check {
	check := &fieldctl.Check{Id: "station", Title: "Station", State: fieldctl.CheckWarn,
		Detail: "Choose the station this computer plays at, below. Until then its stop buttons act for " +
			stationName(facts.settings.Station) + "."}
	for _, cable := range facts.cables() {
		for _, address := range cable.Addresses {
			team := teamOf(address, facts.fieldNetwork())
			for _, health := range facts.field.State.Health {
				if team > 0 && health.Team == team {
					check.Detail = fmt.Sprintf("This computer is plugged in at %s (team %d). Until a station is chosen, "+
						"its stop buttons act for %s.", stationName(health.Station), team, stationName(facts.settings.Station))
					check.Fix, check.FixLabel = fixStation+health.Station, "This is "+stationName(health.Station)
					return check
				}
			}
		}
	}
	return check
}

func (facts checkFacts) checkCable() *fieldctl.Check {
	check := &fieldctl.Check{Id: "cable", Title: "Network cable", State: fieldctl.CheckOk}
	cables := facts.cables()
	mode := facts.mode()
	switch {
	case len(facts.adapters) == 0:
		check.Detail = "This computer does not say."
	case len(cables) > 0:
		names := make([]string, len(cables))
		for i, cable := range cables {
			names[i] = cable.Name
		}
		check.Detail = "In " + strings.Join(names, " and ")
	case facts.field.Found && (mode == nil || !mode.UsesFms):
		check.Detail = "None: this computer reaches the field over Wi-Fi. A cable is steadier for driving."
	default:
		check.State, check.Detail = fieldctl.CheckFail, "No network cable has a link on this computer."
		check.Steps = []string{"Put this computer's network cable into " + facts.stationPort() + ".",
			"The small light beside the plug comes on. If not, try another cable, and check that the switch has power."}
	}
	return check
}

func (facts checkFacts) checkAddress() *fieldctl.Check {
	check := &fieldctl.Check{Id: "address", Title: "This computer's address", State: fieldctl.CheckOk}
	fail := func(detail string, steps ...string) *fieldctl.Check {
		check.State, check.Detail, check.Steps = fieldctl.CheckFail, detail, steps
		return check
	}
	automatic := func() {
		check.Fix, check.FixLabel = fixAutoAddress, "Get the address by itself"
	}
	if facts.conflict != "" {
		return fail(facts.conflict)
	}
	var all, own []string
	for _, adapter := range facts.adapters {
		if adapter.Plugged {
			all = append(all, adapter.Addresses...)
		}
	}
	fixed := false
	for _, cable := range facts.cables() {
		own = append(own, cable.Addresses...)
		fixed = fixed || cable.Fixed
	}
	usable := slices.DeleteFunc(slices.Clone(own),
		func(address string) bool { return strings.HasPrefix(address, "169.254.") })
	check.Detail = strings.Join(own, ", ")
	fieldNetwork, mode, team := facts.fieldNetwork(), facts.mode(), facts.team()
	onField := slices.ContainsFunc(usable, func(address string) bool { return strings.HasPrefix(address, fieldNetwork) })
	hasTeam := team > 0 && slices.ContainsFunc(all,
		func(address string) bool { return teamOf(address, fieldNetwork) == team })

	switch {
	case len(facts.adapters) == 0:
		check.Detail = "This computer does not say."
	case mode == nil:
		// The field app has not answered, so the mode is not known: only what fits no mode is wrong here.
		if len(own) > 0 && len(usable) == 0 {
			return fail("The network gave this computer no address.",
				"Check that the cable is in "+facts.stationPort()+".",
				"In FMS mode, a station's port gives an address only while a match with a team at that station is loaded.",
				"In normal mode, a fixed address in 10.0.100.x is needed, with a last number no other computer has.")
		}
		if len(own) > 0 && !onField && !slices.ContainsFunc(usable, func(address string) bool {
			return teamOf(address, fieldNetwork) > 0
		}) {
			fail(fmt.Sprintf("%s is an address of another network, not the field's.", strings.Join(usable, ", ")),
				"Check that the cable goes to the field switch and not to a wall socket or a home router.")
			if fixed {
				automatic()
			}
			return check
		}
	case mode.UsesFms:
		if onField {
			// The field computer's network is not a station's: the robot's network is on the station's port only.
			fail(fmt.Sprintf("This computer is on the field's own network. In %s it has to be on its station's.",
				mode.Title), "Put the cable into "+facts.stationPort()+".")
			if fixed {
				check.Steps = append(check.Steps, "Then press the button: the station's port gives the address. The "+
					"fixed address is kept, to put back for normal mode.")
				automatic()
			}
			return check
		}
		if team == 0 {
			check.State = fieldctl.CheckWarn
			check.Detail = fmt.Sprintf("Galaxia has no team at %s, so its port gives no address.",
				stationName(facts.settings.Station))
			check.Steps = []string{"Load a match with a team at this station in Galaxia, or choose the right station " +
				"below."}
			return check
		}
		if hasTeam {
			return check
		}
		for _, address := range usable {
			other := teamOf(address, fieldNetwork)
			if other == 0 {
				continue
			}
			for _, health := range facts.field.State.Health {
				if health.Team == other {
					fail(fmt.Sprintf("This computer is plugged in at %s (team %d), but the app is set to %s (team %d).",
						stationName(health.Station), other, stationName(facts.settings.Station), team),
						"Playing at "+stationName(health.Station)+"? Press the button. Otherwise put the cable into "+
							facts.stationPort()+".")
					check.Fix = fixStation + health.Station
					check.FixLabel = "This is " + stationName(health.Station)
					return check
				}
			}
		}
		fail(fmt.Sprintf("It has no address on team %d's network (%sx).", team, teamNetwork(team)),
			"Check that the cable is in "+facts.stationPort()+".",
			"Just plugged in, or a match just loaded? Give it half a minute.")
		if fixed {
			check.Detail = fmt.Sprintf("It has a fixed address (%s), so it does not take the one %s gives.",
				strings.Join(usable, ", "), stationName(facts.settings.Station))
			automatic()
		}
	case team > 0 && !hasTeam:
		fail(fmt.Sprintf("It has no address on the robot's network (%sx), so the Driver Station cannot reach robot %d.",
			teamNetwork(team), team))
		cables := facts.cables()
		if saved := facts.settings.FixedAddress; saved != nil && !fixed && slices.ContainsFunc(cables,
			func(cable dsctl.Adapter) bool { return cable.Name == saved.Adapter }) {
			check.Detail += " Its fixed address was taken off for FMS mode."
			check.Fix, check.FixLabel = fixPutBack, "Put "+strings.Join(saved.Addresses, " and ")+" back"
		} else if joined := facts.reach.Join; joined != nil {
			// Galaxia Join gives the address. A second one by hand would only get in its way.
			switch {
			case joined.State == join.In && joined.Confirmed:
				check.Detail = nonEmpty(nonEmpty(joined.Why, joined.Problem),
					"This computer is getting its address on the robot's network.")
			case joined.Found:
				check.Detail = "This computer waits to be let in, once: see Reach the robot too."
			default:
				check.Detail = nonEmpty(joined.Problem, "Galaxia Join is looking for the field.")
			}
		} else if facts.reach.Offered {
			check.Detail = fmt.Sprintf("It has no address on the robot's network yet (%sx).", teamNetwork(team))
			check.Steps = []string{"Press the button. Windows asks for a yes.",
				"Read the code that shows here to whoever runs the field. They let this computer in, once."}
			check.Fix, check.FixLabel = fixReach, "Reach the robot too"
		} else if len(cables) == 1 {
			check.Fix, check.FixLabel = fixRobotAddress, "Add an address for the robot"
		} else {
			check.Steps = []string{fmt.Sprintf("Give this computer's field adapter an address in %sx (mask "+
				"255.255.255.0), with a last number between 20 and 99 that no other computer has.", teamNetwork(team))}
		}
	}
	return check
}

func (facts checkFacts) checkField() *fieldctl.Check {
	check := &fieldctl.Check{Id: "field", Title: "Field app", State: fieldctl.CheckOk}
	if facts.field.Found {
		mode := facts.mode()
		if mode == nil {
			check.State = fieldctl.CheckWarn
			check.Detail = "It answers, but cannot tell which mode the field is in: its Field tab says why."
			return check
		}
		check.Detail = "Found at " + facts.field.Address + ", in " + mode.Title
		return check
	}
	check.State = fieldctl.CheckFail
	check.Detail = fmt.Sprintf("Galaxia Field does not answer at %s.", nonEmpty(facts.field.Address,
		defaultFieldAddress))
	if facts.settings.FieldKey == "" && strings.Contains(facts.field.Error, "key") ||
		strings.Contains(facts.field.Error, "let this computer into") {
		check.Detail = "Galaxia Field answers, but keeps this computer out: " + facts.field.Error + "."
		return check
	}
	check.Steps = []string{"Start Galaxia Field on the field computer, and look at the top of its Field tab.",
		"If it runs there, press Open the firewall on that tab when it offers to.",
		"The field computer has another address? Type it under Field app address."}
	for _, cable := range facts.cables() {
		if cable.Fixed && slices.ContainsFunc(cable.Addresses, func(address string) bool {
			return strings.HasPrefix(address, facts.fieldNetwork())
		}) {
			check.Steps = append(check.Steps, fmt.Sprintf("If the field is in FMS mode: this computer's fixed address "+
				"(%s) keeps it from the field computer. Press the button; the fixed address is kept, to put back.",
				strings.Join(cable.Addresses, ", ")))
			check.Fix, check.FixLabel = fixAutoAddress, "Get the address by itself"
			break
		}
	}
	return check
}

func (facts checkFacts) checkDriverStation() *fieldctl.Check {
	check := &fieldctl.Check{Id: "driver-station", Title: "FIRST Driver Station", State: fieldctl.CheckOk}
	mode, team := facts.mode(), facts.team()
	switch {
	case !facts.supported:
		check.Detail = "This computer is not Windows, so it is not looked at."
	case facts.driverStation.Path == "" && !facts.driverStation.Running:
		check.State, check.Detail = fieldctl.CheckFail, "It is not where it is usually installed."
		check.Steps = []string{"Install the FIRST Driver Station.",
			"Installed somewhere else? Paste its path at the bottom of this page."}
	case !facts.driverStation.Running:
		check.State, check.Detail = fieldctl.CheckFail, "It is not open."
		check.Fix, check.FixLabel = fixDriverStation, "Open it"
	default:
		check.Detail = "Open"
		health := facts.health(facts.settings.Station)
		if mode != nil && mode.UsesFms && !mode.DriverStationsInControl && team > 0 && health != nil {
			if health.DriverStation {
				check.Detail = "Connected to Galaxia"
				break
			}
			check.State = fieldctl.CheckWarn
			check.Detail = fmt.Sprintf("It is open, but not connected to Galaxia at %s yet.",
				stationName(facts.settings.Station))
			check.Steps = []string{fmt.Sprintf("Set its team number to %d.", team),
				"Still not? Close it and open it again."}
		}
	}
	return check
}

func (facts checkFacts) checkRobotRadio() *fieldctl.Check {
	check := &fieldctl.Check{Id: "robot-radio", Title: "Robot's radio", State: fieldctl.CheckOk,
		Detail: "Connected to the field radio"}
	mode, state := facts.mode(), facts.field.State
	if mode == nil {
		return check
	}
	linked := state.Radio.Linked > 0
	if mode.UsesFms {
		health := facts.health(facts.settings.Station)
		linked = health != nil && (health.RadioLinked || health.RobotLinked)
	}
	if linked || facts.robot.computer {
		return check
	}
	if !state.Radio.Reachable {
		check.State, check.Detail = fieldctl.CheckFail, "The field radio does not answer: the field computer says what to do."
		return check
	}
	check.State, check.Detail = fieldctl.CheckWarn, "Not connected to the field radio."
	check.Steps = []string{"Switch the robot on and give its radio two minutes.",
		"Still not? Its radio may have another key or team: program it on the field app's Radio tab."}
	return check
}

func (facts checkFacts) checkRobotComputer() *fieldctl.Check {
	check := &fieldctl.Check{Id: "robot-computer", Title: "Robot's computer", State: fieldctl.CheckOk}
	team := facts.team()
	health := facts.health(facts.settings.Station)
	switch {
	case team == 0:
		check.Detail = "Not looked at: the field app does not say which team is here."
	case health != nil && health.RobotLinked || facts.robot.team == team && facts.robot.computer:
		check.Detail = "Answers at " + teamNetwork(team) + "2"
	default:
		check.State = fieldctl.CheckWarn
		check.Detail = fmt.Sprintf("The radio is connected, but nothing answers at %s2.", teamNetwork(team))
		check.Steps = []string{"Just switched on? It takes a minute to start.",
			"Check the cable between the robot's radio and its computer.",
			fmt.Sprintf("Check that the robot's computer is set to team %d.", team)}
	}
	return check
}

func (facts checkFacts) checkRobotProgram() *fieldctl.Check {
	check := &fieldctl.Check{Id: "robot-program", Title: "Robot code", State: fieldctl.CheckOk}
	team := facts.team()
	health := facts.health(facts.settings.Station)
	switch {
	case team == 0:
		check.Detail = "Not looked at: the field app does not say which team is here."
	case health != nil && health.RobotLinked || facts.robot.team == team && facts.robot.program:
		check.Detail = "Running"
	default:
		check.State, check.Detail = fieldctl.CheckWarn, "The robot is on, but no robot code runs on it."
		check.Steps = []string{"Just switched on? The code takes up to a minute to start.",
			"Deploy the robot code from WPILib. A new or newly written SD card has none.",
			"Deployed already? Look at the Driver Station's messages: code that crashes starts over and over."}
	}
	return check
}

func (facts checkFacts) checkStops() *fieldctl.Check {
	check := &fieldctl.Check{Id: "stops", Title: "E-stop button", State: fieldctl.CheckOk}
	mode := facts.mode()
	through := mode != nil && mode.UsesFms && !mode.DriverStationsInControl && facts.field.State.Fms.Running
	switch {
	case facts.panel.Route == "fms":
		check.Detail = "Goes through Galaxia to " + stationName(facts.settings.Station)
	case facts.panel.Route == "driver-station" && !through:
		check.Detail = "Presses the Driver Station's space bar"
	case facts.panel.Route == "driver-station":
		check.State = fieldctl.CheckWarn
		check.Detail = fmt.Sprintf("In a match it may stop nothing: use the field's E-stop. It does not go through Galaxia to %s yet",
			stationName(facts.settings.Station))
		if facts.panel.Error != "" {
			check.Detail += " (" + facts.panel.Error + ")"
		}
		check.Detail += "."
	default:
		check.State = fieldctl.CheckFail
		check.Detail = "The buttons here stop nothing yet. Use the Driver Station's own space bar, and in a match the field's E-stop."
		if !facts.supported {
			check.State, check.Detail = fieldctl.CheckWarn, "Not linked: this computer is not Windows."
		}
	}
	return check
}

// checkLoop keeps the checks fresh.
func (a *app) checkLoop(ctx context.Context) {
	for {
		facts := a.checkFacts(ctx)
		result := checkReadiness(facts)
		a.mutex.Lock()
		a.ready = result
		a.mutex.Unlock()
		select {
		case <-ctx.Done():
			return
		case <-time.After(1500 * time.Millisecond):
		}
	}
}

func (a *app) checkFacts(ctx context.Context) checkFacts {
	adapters, err := dsctl.Adapters()
	if err != nil {
		log.Printf("Reading the network adapters: %v", err)
	}
	a.mutex.Lock()
	facts := checkFacts{settings: *a.settings, field: a.field, conflict: a.conflict, adapters: adapters,
		supported: dsctl.Supported, robot: a.robot}
	a.mutex.Unlock()
	path := nonEmpty(facts.settings.DriverStation, dsctl.FindDriverStation())
	facts.driverStation = programView{Path: path,
		Running: dsctl.FindWindow(dsctl.DriverStationNames(path)...) != nil}
	facts.panel, facts.reach = a.panel.State(), a.reachState()
	if host, _, err := net.SplitHostPort(facts.field.Address); err == nil && facts.field.Found {
		ip := net.ParseIP(host)
		facts.fieldHere = host == "localhost" || ip != nil && ip.IsLoopback() || hasLocalAddress(host)
	}
	if team := facts.team(); team > 0 && !(facts.field.State != nil && facts.field.State.Simulated) {
		health := facts.health(facts.settings.Station)
		// While Galaxia hears that the robot runs, there is nothing to ask it, least of all in a match.
		heard := facts.mode().UsesFms && health != nil && health.RobotLinked
		if last := facts.robot; !heard && (last.team != team || time.Since(last.at) > last.pause()) {
			facts.robot = probeRobot(ctx, teamNetwork(team)+"2")
			facts.robot.team = team
			if last.team == team && last.computer == facts.robot.computer && last.program == facts.robot.program {
				facts.robot.same = last.same + 1
			}
			a.mutex.Lock()
			a.robot = facts.robot
			a.mutex.Unlock()
		}
	}
	return facts
}

// probeRobot asks the robot's computer whether it is there: its SSH, its system server (SystemCore) and its robot
// program's NetworkTables. A port that refuses is an answer too, from a computer that runs nothing on it.
func probeRobot(ctx context.Context, host string) robotProbe {
	var probe robotProbe
	var mutex sync.Mutex
	var group sync.WaitGroup
	for _, port := range []string{"22", "5810", "6810"} {
		group.Add(1)
		go func() {
			defer group.Done()
			dialer := net.Dialer{Timeout: 900 * time.Millisecond}
			conn, err := dialer.DialContext(ctx, "tcp", net.JoinHostPort(host, port))
			mutex.Lock()
			defer mutex.Unlock()
			if err == nil {
				conn.Close()
				probe.computer = true
				probe.program = probe.program || port == "5810"
			} else if refused(err) {
				probe.computer = true
			}
		}()
	}
	group.Wait()
	probe.at = time.Now()
	return probe
}

// refused says whether a computer answered that nothing listens on the port. Windows has its own number for it, which
// Go does not match to its own.
func refused(err error) bool {
	const windowsConnectionRefused = syscall.Errno(10061)
	var errno syscall.Errno
	return errors.As(err, &errno) && (errno == syscall.ECONNREFUSED || errno == windowsConnectionRefused)
}

// fixCheck does what the button of a check says, on a press.
func (a *app) fixCheck(ctx context.Context, fix string) error {
	a.mutex.Lock()
	offered := false
	for _, check := range a.ready.Checks {
		offered = offered || check.Fix != "" && check.Fix == fix
	}
	a.mutex.Unlock()
	if !offered {
		return errors.New("this is not wrong any more: look at the list again")
	}
	switch fix {
	case fixAutoAddress, fixRobotAddress, fixPutBack:
		if err := a.mayChangeAddress(ctx); err != nil {
			return err
		}
	}
	facts := a.checkFacts(ctx)
	log.Printf("Fixing %s from the checks", fix)
	if station, ok := strings.CutPrefix(fix, fixStation); ok {
		return a.setStation(station)
	}
	if fix == fixDriverStation {
		_, err := dsctl.EnsureRunning(facts.driverStation.Path, 20*time.Second,
			dsctl.DriverStationNames(facts.driverStation.Path)...)
		return err
	}
	switch fix {
	case fixReach:
		return a.putReachOn()
	case fixAutoAddress:
		cable, err := facts.fieldCable(func(cable dsctl.Adapter) bool { return cable.Fixed && facts.onTheField(cable) })
		if err != nil {
			return err
		}
		if cable.Fixed && len(cable.Addresses) > 0 {
			// Kept first: what was typed in by hand must not be lost.
			a.mutex.Lock()
			a.settings.FixedAddress = &dsctl.FixedAddress{Adapter: cable.Name, Addresses: cable.Addresses,
				Gateway: cable.Gateway, Dns: cable.Dns}
			err := a.settings.save()
			a.mutex.Unlock()
			if err != nil {
				return fmt.Errorf("the fixed address could not be kept, so nothing was changed: %w", err)
			}
		}
		return waitForAdapter(ctx, cable.Index, dsctl.SetAutomaticAddress(cable), func(now dsctl.Adapter) bool {
			return !now.Fixed
		})
	case fixPutBack:
		saved := facts.settings.FixedAddress
		if saved == nil {
			return errors.New("no fixed address is kept")
		}
		for _, candidate := range facts.cables() {
			if candidate.Name == saved.Adapter {
				return waitForAdapter(ctx, candidate.Index, dsctl.SetFixedAddress(candidate, *saved),
					func(now dsctl.Adapter) bool { return hasAll(now.Addresses, saved.Addresses) })
			}
		}
		return fmt.Errorf("the adapter %s, which had the fixed address, has no cable now", saved.Adapter)
	case fixRobotAddress:
		cable, err := facts.fieldCable(facts.onTheField)
		if err != nil {
			return err
		}
		address, err := freeRobotAddress(ctx, facts.team(), cable.Addresses, answersPing)
		if err != nil {
			return err
		}
		return waitForAdapter(ctx, cable.Index, dsctl.AddAddress(cable, address),
			func(now dsctl.Adapter) bool { return hasAll(now.Addresses, []string{address}) })
	}
	return fmt.Errorf("there is no fix %q", fix)
}

// mayChangeAddress keeps this computer's address as it is while a match may be running: the driver station would lose
// its robot. A field app that answers says so. One that does not answer may only be closed, so Galaxia is tried
// then: a computer that reaches it has an address that works, and no reason to change it. When neither can be
// reached, the address may be what is wrong, and Galaxia enables no robot over a network it is not on.
func (a *app) mayChangeAddress(ctx context.Context) error {
	a.mutex.Lock()
	found, fieldAddress, fms := a.field.Found, a.field.Address, a.lastFms
	a.mutex.Unlock()
	if found {
		if err := a.interruptible(ctx); err != nil {
			return fmt.Errorf("the address was not changed: %w", err)
		}
		return nil
	}
	if address := galaxiaAt(fms, fieldAddress); reaches(ctx, address) {
		return fmt.Errorf("the address was not changed: this computer reaches Galaxia at %s, so its address works, and "+
			"a match may be running. Only the field app does not answer: start it on the field computer", address)
	}
	return nil
}

// galaxiaAt is where Galaxia is: where the field app last said, or else on the field computer.
func galaxiaAt(fms, fieldAddress string) string {
	if parsed, err := url.Parse(fms); err == nil && parsed.Hostname() != "" {
		return net.JoinHostPort(parsed.Hostname(), nonEmpty(parsed.Port(), "80"))
	}
	host, _, err := net.SplitHostPort(nonEmpty(fieldAddress, defaultFieldAddress))
	if err != nil {
		return ""
	}
	return net.JoinHostPort(host, "8080")
}

func reaches(ctx context.Context, address string) bool {
	dialer := net.Dialer{Timeout: 2 * time.Second}
	conn, err := dialer.DialContext(ctx, "tcp", address)
	if err != nil {
		return false
	}
	conn.Close()
	return true
}

// fieldCable is the adapter to change: the only one with a cable, or of several the only one that is right by fits.
// It guesses nothing, since another cable may be this computer's way to the internet.
func (facts checkFacts) fieldCable(fits func(dsctl.Adapter) bool) (dsctl.Adapter, error) {
	cables := facts.cables()
	if len(cables) == 0 {
		return dsctl.Adapter{}, errors.New("no network cable has a link on this computer")
	}
	if len(cables) == 1 {
		return cables[0], nil
	}
	fitting := slices.DeleteFunc(slices.Clone(cables), func(cable dsctl.Adapter) bool { return !fits(cable) })
	if len(fitting) != 1 {
		return dsctl.Adapter{}, errors.New("this computer has several network cables, and the app cannot tell which " +
			"one goes to the field: take the others out, and press again")
	}
	return fitting[0], nil
}

// onTheField says whether an adapter has an address of the field's network or of a team's.
func (facts checkFacts) onTheField(cable dsctl.Adapter) bool {
	return slices.ContainsFunc(cable.Addresses, func(address string) bool {
		return strings.HasPrefix(address, facts.fieldNetwork()) || teamOf(address, facts.fieldNetwork()) > 0
	})
}

func hasAll(have, want []string) bool {
	for _, address := range want {
		if !slices.Contains(have, address) {
			return false
		}
	}
	return true
}

// waitForAdapter looks at the adapter until it is as wanted, since Windows does not say how the change went.
func waitForAdapter(ctx context.Context, index int, err error, done func(dsctl.Adapter) bool) error {
	if err != nil {
		return err
	}
	for deadline := time.Now().Add(15 * time.Second); time.Now().Before(deadline); {
		adapters, _ := dsctl.Adapters()
		for _, adapter := range adapters {
			if adapter.Index == index && done(adapter) {
				return nil
			}
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(500 * time.Millisecond):
		}
	}
	return errors.New("Windows did not take the change. Set the address by hand: Settings, Network, Ethernet")
}

// freeRobotAddress picks an address on the team's network for this computer that nothing answers at: with the last
// number it has on the field's network, which no other computer there has, or else one from 20 up. The radio gives
// addresses from 100 up, and the ones below 20 are for what is on the robot.
func freeRobotAddress(ctx context.Context, team int, have []string, taken func(context.Context, string) bool) (string,
	error) {
	if team <= 0 {
		return "", errors.New("the field app does not say which team's robot this is")
	}
	var numbers []int
	for _, address := range have {
		if ip, _, err := net.ParseCIDR(address); err == nil && ip.To4() != nil && !strings.HasPrefix(address, "169.254.") {
			if last := int(ip.To4()[3]); last >= 20 && last < 100 {
				numbers = append(numbers, last)
			}
		}
	}
	for last := 20; last < 40; last++ {
		numbers = append(numbers, last)
	}
	for _, last := range numbers {
		if ip := fmt.Sprintf("%s%d", teamNetwork(team), last); !taken(ctx, ip) {
			return ip + "/24", nil
		}
	}
	return "", errors.New("every address tried on the robot's network is taken")
}

// answersPing says whether a computer answers at an address, by a port that Windows and Linux computers mostly
// answer or refuse. A computer whose firewall says nothing is not seen; Windows then reports the clash itself.
func answersPing(ctx context.Context, ip string) bool {
	dialer := net.Dialer{Timeout: 400 * time.Millisecond}
	conn, err := dialer.DialContext(ctx, "tcp", net.JoinHostPort(ip, "445"))
	if err == nil {
		conn.Close()
		return true
	}
	return refused(err)
}

// setStation moves this driver station, with its stops, to another station.
func (a *app) setStation(station string) error {
	station, ok := normalizeStation(station)
	if !ok {
		return errors.New("the station is R1, R2, R3, B1, B2 or B3")
	}
	a.mutex.Lock()
	changed := a.settings.Station != station
	a.settings.Station, a.settings.StationUnchosen = station, false
	if changed {
		// Until the field app has moved the stops, they are bound to the station this was before.
		a.lastJoin = ""
		a.panel.SetBound(false)
	}
	err := a.settings.save()
	a.mutex.Unlock()
	if changed {
		go a.joinField()
	}
	return err
}
