package web

import (
	"fmt"
	"github.com/DavidMasin/galaxia-fms/model"
	"github.com/stretchr/testify/assert"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// waitForTeamInfo waits until no team's details are left to fetch.
func waitForTeamInfo(t *testing.T, web *Web) {
	assert.Eventually(t, locked(web, func() bool { return !web.teamInfo.running }), 5*time.Second, time.Millisecond)
}

// startFakeTba serves details for every team while online is set, and an error otherwise.
func startFakeTba(t *testing.T, web *Web, online *atomic.Bool) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := strings.Split(strings.TrimPrefix(r.URL.Path, "/api/v3/team/frc"), "/")
		switch {
		case !online.Load():
			http.Error(w, `{"Error": "down"}`, http.StatusServiceUnavailable)
		case len(path) > 1:
			fmt.Fprint(w, "[]")
		case path[0] == "9999":
			http.Error(w, `{"Error": "team does not exist"}`, http.StatusNotFound)
		default:
			fmt.Fprintf(w, `{"team_number": %s, "nickname": "Nickname %s", "city": "City %s"}`, path[0], path[0], path[0])
		}
	}))
	t.Cleanup(server.Close)
	web.arena.TbaClient.BaseUrl = server.URL
}

// retryTeamInfo stands in for the time until the next attempt.
func retryTeamInfo(t *testing.T, web *Web) {
	assert.Eventually(t, locked(web, func() bool { return web.teamInfo.wake != nil }), 5*time.Second, time.Millisecond)
	web.arena.Do(func() { web.fetchTeamInfoLater() })
}

func TestAddTeamsWithoutInternet(t *testing.T) {
	web := setupTestWeb(t)
	var online atomic.Bool
	startFakeTba(t, web, &online)

	// The teams are in the list although nothing could be downloaded. One that is there already does not matter.
	assert.Nil(t, web.arena.Database.CreateTeam(&model.Team{Id: 254, Nickname: "Ours", WpaKey: "12345678"}))
	recorder := web.postHttpResponse("/setup/teams", "teamNumbers=254\r\n0\r\n-3\r\n1114\r\n5987\r\n5987\r\n9999")
	assert.Equal(t, 303, recorder.Code)
	assert.Eventually(
		t, locked(web, func() bool { return web.teamInfo.lastError != "" }), 5*time.Second, time.Millisecond,
	)
	recorder = web.getHttpResponse("/setup/teams")
	assert.Contains(t, recorder.Body.String(), "<b>4 teams</b>")
	assert.Contains(t, recorder.Body.String(), "can't be reached")

	// What happens to the teams in the meantime is kept.
	recorder = web.postHttpResponse("/setup/teams/1114/edit", "nickname=Typed")
	assert.Equal(t, 303, recorder.Code)
	web.arena.Do(func() {
		web.arena.AllianceStations["R1"].Team = &model.Team{Id: 5987, FtaNotes: "note"}
	})

	online.Store(true)
	retryTeamInfo(t, web)
	waitForTeamInfo(t, web)
	recorder = web.getHttpResponse("/setup/teams")
	assert.NotContains(t, recorder.Body.String(), "teamInfoPending\">")
	for id, want := range map[int][3]string{
		254: {"Ours", "City 254", "12345678"}, 1114: {"Typed", "City 1114", ""}, 5987: {"Nickname 5987", "City 5987", ""},
		9999: {"", "", ""},
	} {
		team, err := web.arena.Database.GetTeamById(id)
		assert.Nil(t, err)
		assert.Equal(t, want, [3]string{team.Nickname, team.City, team.WpaKey})
	}
	assert.Equal(t, "Nickname 5987", web.arena.AllianceStations["R1"].Team.Nickname)
	assert.Equal(t, "note", web.arena.AllianceStations["R1"].Team.FtaNotes)
}

func TestAddTeamsWithSlowInternet(t *testing.T) {
	web := setupTestWeb(t)
	asked := make(chan struct{}, 10)
	release := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked <- struct{}{}
		<-release
		fmt.Fprint(w, `{"team_number": 254, "nickname": "Late"}`)
	}))
	defer server.Close()
	web.arena.TbaClient.BaseUrl = server.URL

	// The answer does not wait for The Blue Alliance, which does not reply before the team is deleted again.
	recorder := web.postHttpResponse("/setup/teams", "teamNumbers=254")
	assert.Equal(t, 303, recorder.Code)
	recorder = web.getHttpResponse("/setup/teams")
	assert.Contains(t, recorder.Body.String(), "Fetching the names of 1 team from")
	// Deleted before it is asked about, the team would be given up without an attempt.
	select {
	case <-asked:
	case <-time.After(5 * time.Second):
		t.Fatal("The Blue Alliance was not asked about the team")
	}
	recorder = web.postHttpResponse("/setup/teams/254/delete", "")
	assert.Equal(t, 303, recorder.Code)
	close(release)
	// The body is no list of robots, so the attempt fails; the deleted team is then given up.
	retryTeamInfo(t, web)
	waitForTeamInfo(t, web)
	team, err := web.arena.Database.GetTeamById(254)
	assert.Nil(t, err)
	assert.Nil(t, team)
}

// A refresh without internet answers at once, and is carried out when there is internet again.
func TestRefreshTeamsWithoutInternet(t *testing.T) {
	web := setupTestWeb(t)
	var online atomic.Bool
	startFakeTba(t, web, &online)
	for _, id := range []int{254, 1114} {
		team := model.Team{Id: id, Nickname: "Old", RobotName: "Ours", WpaKey: "12345678"}
		assert.Nil(t, web.arena.Database.CreateTeam(&team))
	}

	recorder := web.postHttpResponse("/setup/teams/refresh", "")
	assert.Equal(t, 303, recorder.Code)
	assert.Eventually(
		t, locked(web, func() bool { return web.teamInfo.lastError != "" }), 5*time.Second, time.Millisecond,
	)
	assert.Contains(t, web.getHttpResponse("/setup/teams").Body.String(), "can't be reached")
	recorder = web.postHttpResponse("/setup/teams/1114/edit", "nickname=Typed")
	assert.Equal(t, 303, recorder.Code)

	online.Store(true)
	retryTeamInfo(t, web)
	waitForTeamInfo(t, web)
	team, _ := web.arena.Database.GetTeamById(254)
	assert.Equal(t, [3]string{"Nickname 254", "Ours", "12345678"}, [3]string{team.Nickname, team.RobotName, team.WpaKey})
	team, _ = web.arena.Database.GetTeamById(1114)
	assert.Equal(t, "Typed", team.Nickname)

	// A team that is deleted before its turn is not refreshed when it is added again.
	web.arena.Do(func() {
		web.teamInfo.pending, web.teamInfo.overwrite = []int{7777}, map[int]bool{7777: true}
		assert.Equal(t, 0, web.nextTeamInfo())
		assert.Empty(t, web.teamInfo.overwrite)
	})
}

func TestFetchMissingTeamInfo(t *testing.T) {
	web := setupTestWeb(t)
	var online atomic.Bool
	online.Store(true)
	startFakeTba(t, web, &online)
	assert.Nil(t, web.arena.Database.CreateTeam(&model.Team{Id: 254, Nickname: "Ours"}))
	assert.Nil(t, web.arena.Database.CreateTeam(&model.Team{Id: 1114}))

	// Not while downloads are turned off.
	web.arena.EventSettings.TbaDownloadEnabled = false
	web.arena.Do(web.fetchMissingTeamInfo)
	assert.False(t, web.teamInfo.running)

	web.arena.EventSettings.TbaDownloadEnabled = true
	web.arena.Do(web.fetchMissingTeamInfo)
	waitForTeamInfo(t, web)
	team, _ := web.arena.Database.GetTeamById(1114)
	assert.Equal(t, "Nickname 1114", team.Nickname)
	team, _ = web.arena.Database.GetTeamById(254)
	assert.Equal(t, "", team.City)
}
