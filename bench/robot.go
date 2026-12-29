package bench

import (
	"fmt"
	"slices"
	"sync"
)

// Robot tells which robot is being worked on. Replace OnlyTeam with arena.Robot (package robotdata) when both are in:
// it has these two methods, and also knows a team that a person chose.
type Robot interface {
	// Address is the host that answers or answered last, or the one to try next; "" without a team.
	Address() string
	Team() int
}

// OnlyTeam is the robot of the only team on the team list.
type OnlyTeam struct {
	Teams func() []int // The numbers of the teams on the list.

	mu     sync.Mutex
	second bool // The second address is the one to try.
	stay   int  // How many times more to try it before the other one.
}

// stayAtAnswer is how often an address that answered is tried again, since robot code restarts with every deploy.
const stayAtAnswer = 5

func (o *OnlyTeam) Team() int {
	if teams := o.Teams(); len(teams) == 1 {
		return teams[0]
	}
	return 0
}

func (o *OnlyTeam) Address() string {
	hosts := robotHosts(o.Team())
	if hosts == nil {
		return ""
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.second {
		return hosts[1]
	}
	return hosts[0]
}

// Tried notes whether the robot answered at an address.
func (o *OnlyTeam) Tried(host string, answered bool) {
	i := slices.Index(robotHosts(o.Team()), host)
	o.mu.Lock()
	defer o.mu.Unlock()
	switch {
	case i < 0:
	case answered:
		o.second, o.stay = i == 1, stayAtAnswer
	case o.stay > 0:
		o.stay--
	default:
		o.second = i == 0
	}
}

// robotHosts is where a team's robot has its computer: on the team's own network, and the second address that a mock
// SystemCore has on the field's network in normal mode.
func robotHosts(team int) []string {
	if team <= 0 {
		return nil
	}
	return []string{fmt.Sprintf("10.%d.%d.2", team/100, team%100), fmt.Sprintf("10.0.100.%d", 80+team%19)}
}
