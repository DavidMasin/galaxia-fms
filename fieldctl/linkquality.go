// How well the robot's radio is linked, as the field radio tells it: for the Robot page's check of the robot. It is what
// the app's own look at the field radio brought along; nobody asks the radio anything more for it, and nothing of the
// radio is changed.

package fieldctl

import (
	"slices"
	"strconv"
	"strings"
	"time"
)

// RobotLink is one team's network on the field radio. A number that the radio does not tell is 0.
type RobotLink struct {
	Team     int     `json:"team"`
	Station  string  `json:"station,omitempty"` // red1..blue3, in FMS mode.
	Linked   bool    `json:"linked"`
	SignalDb int     `json:"signalDb"` // Above the noise.
	RxMbps   float64 `json:"rxMbps"`
	TxMbps   float64 `json:"txMbps"`
	UsedMbps float64 `json:"usedMbps"`
}

// RobotLinks is what the field radio said last of every robot's link.
type RobotLinks struct {
	Reachable bool        `json:"reachable"` // The field radio answered.
	Checked   time.Time   `json:"checked"`
	Links     []RobotLink `json:"links"`
}

func robotLinkOf(team int, station string, link *RadioLinkState) RobotLink {
	// Where it cannot measure, the radio says a number far below zero.
	return RobotLink{Team: team, Station: station, Linked: link.IsLinked, SignalDb: max(link.SignalNoiseRatio, 0),
		RxMbps: max(link.RxRateMbps, 0), TxMbps: max(link.TxRateMbps, 0), UsedMbps: max(link.BandwidthUsedMbps, 0)}
}

func robotLinksOf(status *RadioStatus, now time.Time) RobotLinks {
	links := RobotLinks{Checked: now, Links: []RobotLink{}}
	if status == nil {
		return links
	}
	links.Reachable = true
	if status.Mode == "TEAM_ACCESS_POINT" && status.NetworkStatus6 != nil {
		links.Links = append(links.Links, robotLinkOf(status.TeamNumber, "", status.NetworkStatus6))
	}
	for station, link := range status.StationStatuses {
		if link == nil {
			continue
		}
		// The network of a station is named after its team, some with a word behind it.
		name, _, _ := strings.Cut(link.Ssid, "-")
		if team, err := strconv.Atoi(name); err == nil {
			links.Links = append(links.Links, robotLinkOf(team, station, link))
		}
	}
	slices.SortFunc(links.Links, func(a, b RobotLink) int { return strings.Compare(a.Station, b.Station) })
	return links
}

// RobotLinks gives what the field radio said last.
func (controller *Controller) RobotLinks() RobotLinks {
	controller.mutex.Lock()
	defer controller.mutex.Unlock()
	links := controller.robotLinks
	links.Links = append([]RobotLink{}, links.Links...)
	return links
}
