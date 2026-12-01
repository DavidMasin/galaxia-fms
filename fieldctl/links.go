// What the field is trying to reach, and how that is going: the radio, the switch and Galaxia, which this app asks
// itself, and the robots and field devices, which Galaxia waits for. Each one is connected, trying (it has not
// answered since it was wanted), lost (it answered before and stopped) or off (nothing wants it now), with how long it
// has been so, how many tries failed in a row and why the last one did.

package fieldctl

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"
)

const (
	LinkConnected = "connected"
	LinkTrying    = "trying"
	LinkLost      = "lost"
	LinkOff       = "off"
)

// Link is one thing the field keeps trying to reach.
type Link struct {
	// radio, switch, fms, robot-R1 (by station), robot-team (normal mode's robot), device:<Galaxia's id>.
	Id string `json:"id"`
	// radio, switch, fms, robot, device, phone.
	Kind string `json:"kind"`
	Name string `json:"name"`
	// The address or addresses tried.
	Target string `json:"target"`
	// Who is doing the trying, as a phrase: "Checked by this app", "Galaxia waits for it".
	By    string `json:"by"`
	State string `json:"state"`
	// When the state began.
	Since time.Time `json:"since"`
	// Tries that failed in a row; only counted for what this app asks itself.
	Attempts int `json:"attempts"`
	// Why it is not connected.
	Error    string    `json:"error,omitempty"`
	LastSeen time.Time `json:"lastSeen,omitempty"`
	// A try is under way right now.
	Checking bool `json:"checking,omitempty"`
	// The steps to connected, for a robot: driver station, robot radio, robot code.
	Stages []LinkStage `json:"stages,omitempty"`
	// What it says once connected, such as a firmware version or a robot's battery.
	Detail string `json:"detail,omitempty"`

	order int
}

// LinkStage is one step on the way to connected.
type LinkStage struct {
	Name string `json:"name"`
	// ok, trying (the step being waited for) or waiting (after that one).
	State string `json:"state"`
}

// links holds every link; the Controller's mutex guards it.
type links map[string]*Link

// linkOrder puts the field's own pieces first, then the robots by station, then the devices.
func linkOrder(id string) int {
	switch {
	case id == "radio":
		return 0
	case id == "switch":
		return 1
	case id == "fms":
		return 2
	case strings.HasPrefix(id, "robot-"):
		return 3
	}
	return 4
}

func (all links) get(id, kind, name, target, by string) *Link {
	link := all[id]
	if link == nil {
		link = &Link{Id: id, State: LinkOff, order: linkOrder(id)}
		all[id] = link
	}
	link.Kind, link.Name, link.By = kind, name, by
	if target != "" {
		link.Target = target
	}
	return link
}

func (link *Link) set(state string, now time.Time) {
	if link.State != state {
		link.State, link.Since = state, now
	}
}

// report records the outcome of a try: nil connects it. own counts the try as one of this app's.
func (link *Link) report(err error, own bool, now time.Time) {
	link.Checking = false
	if err == nil {
		link.set(LinkConnected, now)
		link.Attempts, link.Error, link.LastSeen = 0, "", now
		return
	}
	if own {
		link.Attempts++
	}
	link.Error = err.Error()
	if link.LastSeen.IsZero() {
		link.set(LinkTrying, now)
	} else {
		link.set(LinkLost, now)
	}
}

// off means nothing wants it now; it starts afresh when something does again.
func (link *Link) off(reason string, now time.Time) {
	link.set(LinkOff, now)
	link.Checking, link.Attempts, link.Error, link.LastSeen, link.Stages = false, 0, reason, time.Time{}, nil
}

// list is every link in order, copied.
func (all links) list() []Link {
	result := make([]Link, 0, len(all))
	for _, link := range all {
		copied := *link
		copied.Stages = append([]LinkStage(nil), link.Stages...)
		result = append(result, copied)
	}
	sort.Slice(result, func(i, j int) bool {
		if result[i].order != result[j].order {
			return result[i].order < result[j].order
		}
		return result[i].Id < result[j].Id
	})
	return result
}

// forget drops links of a kind that were not seen in this round.
func (all links) forget(prefix string, seen map[string]bool) {
	for id := range all {
		if strings.HasPrefix(id, prefix) && !seen[id] {
			delete(all, id)
		}
	}
}

// robotStages is how far a station's robot got, and why it is not further: the driver station connects to
// Galaxia, the robot's radio links to the field radio, then the driver station reaches the robot's code.
func robotStages(station StationHealth) ([]LinkStage, error) {
	steps := []struct {
		name string
		done bool
		why  string
	}{
		{"Driver station", station.DriverStation, "Waiting for team %d's driver station to connect to Galaxia"},
		{"Robot radio", station.RadioLinked || station.RobotLinked,
			"Waiting for team %d's robot radio to link to the field radio"},
		{"Robot code", station.RobotLinked, "The radio is linked; waiting for team %d's robot code to answer"},
	}
	var stages []LinkStage
	var err error
	for _, step := range steps {
		state := "ok"
		if err != nil {
			state = "waiting"
		} else if !step.done {
			state, err = "trying", fmt.Errorf(step.why, station.Team)
		}
		stages = append(stages, LinkStage{Name: step.name, State: state})
	}
	return stages, err
}

// linkUpdate changes the links under the lock, puts them in the state and tells everyone.
func (controller *Controller) linkUpdate(change func(all links, now time.Time)) {
	controller.mutex.Lock()
	if controller.links == nil {
		controller.links = links{}
	}
	change(controller.links, time.Now())
	controller.state.Links = controller.links.list()
	controller.mutex.Unlock()
	controller.publish()
}

// linksLocked is a copy of every link by id, for the network map.
func (controller *Controller) linksLocked() map[string]*Link {
	result := map[string]*Link{}
	for _, link := range controller.links.list() {
		copied := link
		result[link.Id] = &copied
	}
	return result
}

// checkingLink shows that a try is under way, for what has not answered yet; a connected link stays quiet.
func (controller *Controller) checkingLink(id, kind, name, target string) {
	controller.mutex.Lock()
	link := controller.links[id]
	quiet := link != nil && link.State == LinkConnected
	controller.mutex.Unlock()
	if quiet {
		return
	}
	controller.linkUpdate(func(all links, now time.Time) {
		all.get(id, kind, name, target, "Checked by this app").Checking = true
	})
}

// trackRobots follows each station's robot from Galaxia's health; with Galaxia not answering, they are off.
func (controller *Controller) trackRobots(health []StationHealth, err error) {
	controller.linkUpdate(func(all links, now time.Time) {
		seen := map[string]bool{}
		if err == nil {
			for _, station := range health {
				if station.Team == 0 || station.Bypassed {
					continue
				}
				id := "robot-" + station.Station
				seen[id] = true
				link := all.get(id, "robot", fmt.Sprintf("Robot %d", station.Team),
					StationTitle(stationIds[station.Station]), "Galaxia waits for it through its driver station")
				stages, why := robotStages(station)
				link.report(why, false, now)
				link.Stages = stages
				link.Detail = ""
				if station.RobotLinked {
					link.Detail = fmt.Sprintf("%.1f V · %d ms", station.Battery, station.TripTimeMs)
				}
			}
		}
		if _, ok := all["robot-team"]; ok {
			seen["robot-team"] = true
		}
		all.forget("robot-", seen)
	})
}

// trackDevices follows the field devices Galaxia knows, which connect to it on their own.
func (controller *Controller) trackDevices(clients *FmsClients) {
	controller.linkUpdate(func(all links, now time.Time) {
		seen := map[string]bool{}
		if clients != nil {
			for _, device := range clients.Devices {
				if device.State != "" && device.State != "approved" {
					continue
				}
				id := "device:" + device.Id
				seen[id] = true
				kind := "device"
				if device.Sdk == "galaxia-phone" {
					kind = "phone"
				}
				link := all.get(id, kind, nonEmpty(device.Name, device.Id), device.Address, "Galaxia waits for it")
				var err error
				if !device.Online {
					err = fmt.Errorf("Galaxia is waiting for it to connect over the field devices' Wi-Fi")
				}
				link.report(err, false, now)
			}
		}
		all.forget("device:", seen)
	})
}

// shortError keeps the part of an error that says what went wrong, not the whole request.
func shortError(err error) string {
	text := err.Error()
	for _, known := range []string{"i/o timeout", "connection refused", "no route to host", "host is unreachable",
		"network is unreachable", "context deadline exceeded"} {
		if strings.Contains(text, known) {
			if known == "context deadline exceeded" || known == "i/o timeout" {
				return "no answer"
			}
			return known
		}
	}
	return text
}

// trackField follows the radio and Galaxia from one look at the field, and in a mode for one team, that team's
// robot through the radio.
func (controller *Controller) trackField(mode *ModeConfig, radio RadioView, failures []string, fms FmsView) {
	controller.linkUpdate(func(all links, now time.Time) {
		link := all.get("radio", "radio", nonEmpty(controller.Profile.Radio.Model, "Field radio"), "", "Checked by this app")
		if radio.Reachable {
			link.Target = radio.Address
			link.report(nil, true, now)
			link.Detail = radio.Firmware + " " + radio.Version
		} else {
			link.report(fmt.Errorf("No answer: %s", strings.Join(failures, "; ")), true, now)
		}

		link = all.get("fms", "fms", "Galaxia FMS", fms.Url, "Checked by this app")
		wanted := mode == nil || mode.Fms == "start"
		switch {
		case fms.Running:
			link.report(nil, true, now)
		case wanted:
			link.report(fmt.Errorf("Galaxia does not answer at %s", fms.Url), true, now)
		default:
			link.off("Not running: this mode does not use it", now)
		}
		if !fms.Running {
			all.forget("robot-R", nil)
			all.forget("robot-B", nil)
		}

		if mode == nil || mode.Radio.TeamAccessPoint == nil || mode.Radio.TeamAccessPoint.TeamNumber == 0 ||
			!radio.Reachable {
			delete(all, "robot-team")
			return
		}
		team := mode.Radio.TeamAccessPoint.TeamNumber
		link = all.get("robot-team", "robot", fmt.Sprintf("Robot %d", team), "Through "+radio.Address,
			"The field radio waits for it")
		stages := []LinkStage{{Name: "Field radio", State: "ok"}, {Name: "Robot radio", State: "ok"}}
		var err error
		if radio.Linked == 0 {
			stages[1].State = "trying"
			err = fmt.Errorf("Waiting for team %d's robot radio to link to the field radio", team)
		}
		link.report(err, false, now)
		link.Stages = stages
	})
}

// switchCheckInterval is how often the switch is asked whether it is there.
const switchCheckInterval = 10 * time.Second

// watchSwitch asks a switch the app can read (over SNMP) whether it is there; the others are off.
func (controller *Controller) watchSwitch(ctx context.Context) {
	for {
		profile := controller.Profile
		name := nonEmpty(profile.Switch.Model, "Field switch")
		if profile.Switch.Driver == "hp1700" && profile.Switch.Address != "" {
			controller.checkingLink("switch", "switch", name, profile.Switch.Address)
			checkCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
			identity, err := controller.Hardware.Switch().Identify(checkCtx)
			cancel()
			if ctx.Err() != nil {
				return
			}
			controller.linkUpdate(func(all links, now time.Time) {
				link := all.get("switch", "switch", name, profile.Switch.Address, "Checked by this app")
				if err != nil {
					err = fmt.Errorf("No answer over SNMP: %s", shortError(err))
				}
				link.report(err, true, now)
				if identity != nil {
					link.Detail = strings.TrimSpace(identity.Model + " " + identity.Firmware)
				}
			})
		} else {
			controller.linkUpdate(func(all links, now time.Time) {
				reason := "Set by hand, so the app does not reach it"
				if profile.Switch.Driver != "manual" {
					reason = "Reached only while a mode change sets it"
				}
				all.get("switch", "switch", name, profile.Switch.Address, "Checked by this app").off(reason, now)
			})
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(switchCheckInterval):
		}
	}
}
