// Fetching the names and other details of teams from The Blue Alliance after the teams have been added.
//
// A practice field often has slow internet or none. Adding a team must not wait for it, so a team is stored with
// only its number and its details are filled in here, on a goroutine that keeps trying for as long as the FMS runs.

package web

import (
	"github.com/DavidMasin/galaxia-fms/model"
	"github.com/DavidMasin/galaxia-fms/partner"
	"log"
	"slices"
	"time"
)

// How long to wait after a team's details could not be fetched. The wait doubles with each failure in a row up to
// the maximum, which is also the longest it takes to notice that the internet is back.
const (
	teamInfoFirstRetry = 5 * time.Second
	teamInfoMaxRetry   = 2 * time.Minute
)

// teamInfoFetcher holds the teams whose details are still to be fetched. Guarded by the arena's lock.
type teamInfoFetcher struct {
	pending []int
	// Those of them whose details replace what the team has, instead of filling in what it lacks.
	overwrite map[int]bool
	running   bool
	// What went wrong with the last attempt, or empty if it worked.
	lastError string
	// Ends the wait before the next attempt when teams are added. Made anew for each wait; nil when not waiting.
	wake chan struct{}
}

// fetchTeamInfoLater has the details of the given teams filled in when The Blue Alliance can be reached. It returns
// at once. It does nothing when downloading team info is turned off.
func (web *Web) fetchTeamInfoLater(teamIds ...int) {
	fetcher := &web.teamInfo
	if !web.arena.EventSettings.TbaDownloadEnabled {
		return
	}
	for _, teamId := range teamIds {
		if !slices.Contains(fetcher.pending, teamId) {
			fetcher.pending = append(fetcher.pending, teamId)
		}
	}
	if len(fetcher.pending) == 0 {
		return
	}
	if fetcher.wake != nil {
		close(fetcher.wake)
		fetcher.wake = nil
	}
	if !fetcher.running {
		fetcher.running = true
		go web.fetchTeamInfo()
	}
}

// refreshTeamInfoLater does the same, over what the teams have already.
func (web *Web) refreshTeamInfoLater(teamIds ...int) {
	if !web.arena.EventSettings.TbaDownloadEnabled {
		return
	}
	if web.teamInfo.overwrite == nil {
		web.teamInfo.overwrite = make(map[int]bool)
	}
	for _, teamId := range teamIds {
		web.teamInfo.overwrite[teamId] = true
	}
	web.fetchTeamInfoLater(teamIds...)
}

// fetchMissingTeamInfo does the same for every team that has no name yet, such as those added without internet
// before the FMS was last closed.
func (web *Web) fetchMissingTeamInfo() {
	teams, err := web.arena.Database.GetAllTeams()
	if err != nil {
		log.Printf("Could not look for teams without a name: %v", err)
		return
	}
	var teamIds []int
	for _, team := range teams {
		if team.Name == "" && team.Nickname == "" {
			teamIds = append(teamIds, team.Id)
		}
	}
	web.fetchTeamInfoLater(teamIds...)
}

// fetchTeamInfo fetches the details of the pending teams, one after the other, until none are left. It runs on a
// goroutine of its own, without the arena's lock.
func (web *Web) fetchTeamInfo() {
	fetcher := &web.teamInfo
	retry := teamInfoFirstRetry
	for {
		var teamId int
		var client *partner.TbaClient
		web.arena.Do(func() {
			teamId = web.nextTeamInfo()
			client = web.arena.TbaClient
			if teamId == 0 {
				fetcher.running = false
				fetcher.lastError = ""
			}
		})
		if teamId == 0 {
			return
		}

		info := model.Team{Id: teamId}
		err := downloadOfficialTeamInfo(client, &info)

		var wake chan struct{}
		web.arena.Do(func() {
			// What did arrive is of use even if the rest did not: the name comes first.
			web.fillInTeam(&info)
			fetcher.pending = slices.DeleteFunc(fetcher.pending, func(id int) bool { return id == teamId })
			if err == nil {
				delete(fetcher.overwrite, teamId)
				fetcher.lastError = ""
				return
			}
			if fetcher.lastError == "" {
				log.Printf("Could not fetch the details of team %d; trying again until it works: %v", teamId, err)
			}
			fetcher.lastError = err.Error()
			// At the end of the line, so that one team that keeps failing does not hold up the others.
			fetcher.pending = append(fetcher.pending, teamId)
			wake = make(chan struct{})
			fetcher.wake = wake
		})
		if err == nil {
			retry = teamInfoFirstRetry
			continue
		}

		timer := time.NewTimer(retry)
		select {
		case <-timer.C:
			retry = min(2*retry, teamInfoMaxRetry)
		case <-wake:
			timer.Stop()
			retry = teamInfoFirstRetry
		}
		web.arena.Do(func() {
			fetcher.wake = nil
		})
	}
}

// nextTeamInfo returns the first pending team that is still in the team list, or zero if there is none.
func (web *Web) nextTeamInfo() int {
	fetcher := &web.teamInfo
	if !web.arena.EventSettings.TbaDownloadEnabled {
		fetcher.pending, fetcher.overwrite = nil, nil
	}
	for len(fetcher.pending) > 0 {
		team, err := web.arena.Database.GetTeamById(fetcher.pending[0])
		if err != nil {
			log.Printf("Could not read team %d to fetch its details: %v", fetcher.pending[0], err)
		} else if team != nil {
			return team.Id
		}
		// Added again, it is a new team, whose own details stay.
		delete(fetcher.overwrite, fetcher.pending[0])
		fetcher.pending = fetcher.pending[1:]
	}
	return 0
}

// fillInTeam stores the details that were fetched for a team. What the team has already stays, because somebody may
// have typed it in while there was no internet, unless a refresh was asked for.
func (web *Web) fillInTeam(info *model.Team) {
	team, err := web.arena.Database.GetTeamById(info.Id)
	if err == nil && team == nil {
		return // Deleted in the meantime.
	}
	overwrite := web.teamInfo.overwrite[info.Id]
	if err == nil && copyDetails(team, info, overwrite) {
		err = web.arena.Database.UpdateTeam(team)
	}
	if err != nil {
		log.Printf("Could not save the details of team %d: %v", info.Id, err)
		return
	}

	// The stations of the loaded match have copies of their own, which are saved again when a robot connects.
	for _, allianceStation := range web.arena.AllianceStations {
		if allianceStation.Team != nil && allianceStation.Team.Id == info.Id {
			copyDetails(allianceStation.Team, info, overwrite)
		}
	}
}

// copyDetails copies the details that the team lacks, or with overwrite all that there are, and reports whether
// anything changed.
func copyDetails(team, info *model.Team, overwrite bool) bool {
	changed := false
	for _, detail := range []struct {
		to   *string
		from string
	}{
		{&team.Name, info.Name},
		{&team.Nickname, info.Nickname},
		{&team.City, info.City},
		{&team.StateProv, info.StateProv},
		{&team.Country, info.Country},
		{&team.SchoolName, info.SchoolName},
		{&team.RobotName, info.RobotName},
		{&team.Accomplishments, info.Accomplishments},
	} {
		if detail.from != "" && *detail.to != detail.from && (*detail.to == "" || overwrite) {
			*detail.to = detail.from
			changed = true
		}
	}
	if info.RookieYear != 0 && team.RookieYear != info.RookieYear && (team.RookieYear == 0 || overwrite) {
		team.RookieYear = info.RookieYear
		changed = true
	}
	return changed
}
