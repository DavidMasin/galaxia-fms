// Copyright 2014 Team 254. All Rights Reserved.
// Author: pat@patfairbank.com (Patrick Fairbank)
//
// Configuration and functions for the event server web interface.

package web

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"github.com/DavidMasin/galaxia-fms/codejournal"
	"github.com/DavidMasin/galaxia-fms/field"
	"github.com/DavidMasin/galaxia-fms/gamedef"
	"github.com/DavidMasin/galaxia-fms/model"
	"log"
	"net"
	"net/http"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"text/template"
)

const (
	sessionTokenCookie = "session_token"
	// The cookie of a login over HTTPS has a name of its own: browsers do not let plain HTTP replace a secure cookie, so
	// with one name a later login over HTTP would be lost without a word.
	secureSessionTokenCookie = "session_token_secure"
)

type Web struct {
	arena           *field.Arena
	templateHelpers template.FuncMap
	// Access by address, set by the field app; see address_access.go.
	access addressAccess
	// What the cameras' computers report; see cameras.go.
	cameras cameraReports
	// Set when the game selection was changed while a match was on the field. The settings are reloaded, which
	// is what takes the selection into use, once that match has been reset.
	gameChangePending atomic.Bool
	// The patterns of all routes.
	pages []string
	// Slows password guessing on the login page.
	logins loginThrottle
	// Websockets and streams that stay open, to close when their sender's access changes; see accounts.go.
	connections openConnections
	// Lets a phone make the first account; shown on the field's own computer only.
	setupCode string
	// One-time addresses that open a page signed in, by their ticket; see api_auth.go. Guarded by the arena's lock.
	webTickets map[string]webTicket
	// What the phones that joined the practice queue leave it with, by entry. Guarded by the arena's lock.
	queueLeaveKeys map[int]string
	// Set while a match is being committed or the next one loaded; see beginMatchFlow. Guarded by the arena's lock.
	matchFlowBusy bool
	// What the field proves itself with over HTTPS, set before the server starts; see https.go. Nil without HTTPS.
	certificate *tls.Certificate
	// Teams whose names are still to be fetched; see team_info.go.
	teamInfo teamInfoFetcher
	// The computers that ask to work on the robot; see api_computers.go.
	waitingComputers waitingComputers
	// Which code ran on the robot, and when; see journal_robot.go.
	codeJournal *codejournal.Journal
	// The first evening on the real field; see first_try.go.
	firstTry        firstTryStore
	firstTryLooks   firstTryLooks
	endingComputers endingComputers
	robotMeasuring  robotMeasuring
	// Which phones have been told of what; see phones.go.
	phones phoneState
}

func NewWeb(arena *field.Arena) *Web {
	web := &Web{arena: arena, webTickets: map[string]webTicket{}, queueLeaveKeys: map[int]string{}}
	arena.AskFieldAppTeam, arena.AskRobotRadio = askFieldAppTeam, askRobotRadio
	web.newCodeJournal()
	var err error
	if web.setupCode, err = model.NewCode(); err != nil {
		log.Fatalf("Failed to make a setup code: %v", err)
	}

	// Helper functions that can be used inside templates.
	web.templateHelpers = template.FuncMap{
		// Quotes a field of a CSV report, doubling any quote inside it, so that a name with a quote, a comma or a
		// line break stays one field.
		"csvQuoted": func(value string) string {
			return `"` + strings.ReplaceAll(value, `"`, `""`) + `"`
		},
		// Allows sub-templates to be invoked with multiple arguments.
		"dict": func(values ...any) (map[string]any, error) {
			if len(values)%2 != 0 {
				return nil, fmt.Errorf("Invalid dict call.")
			}
			dict := make(map[string]any, len(values)/2)
			for i := 0; i < len(values); i += 2 {
				key, ok := values[i].(string)
				if !ok {
					return nil, fmt.Errorf("Dict keys must be strings.")
				}
				dict[key] = values[i+1]
			}
			return dict, nil
		},
		"add": func(a, b int) int {
			return a + b
		},
		"itoa": func(a int) string {
			return strconv.Itoa(a)
		},
		"multiply": func(a, b int) int {
			return a * b
		},
		"list": func(values ...string) []string {
			return values
		},
		"seq": func(count int) []int {
			seq := make([]int, count)
			for i := 0; i < count; i++ {
				seq[i] = i + 1
			}
			return seq
		},
		"toUpper": func(str string) string {
			return strings.ToUpper(str)
		},
		// Formats a computed score value: whole numbers without decimals, others to at most two places.
		"formatNumber": formatNumber,
		// The scoring panel positions of the active game, for the navigation bar.
		"scoringPanels": arena.ScoringPanels,
		// What the field is used for (see api_practice.go), which decides what the menu and the home page show first.
		"fieldUse": web.fieldUse,
		// Whether this build of Galaxia has the page, such as "/robot".
		"hasPage": func(path string) bool {
			return slices.Contains(web.pages, "GET "+path)
		},
		// The alliances of the active game, whose colours every page takes its two sides from.
		"gameAlliances": func() []*gamedef.Alliance {
			return arena.Game.Alliances.List
		},
		"diskWarning": func() string { return arena.DiskWarning },
		// The name of the form input holding the event's override of a game parameter.
		"gameParamInputName": gameParamInputName,

		// MatchType enum values.
		"testMatch":          model.Test.Get,
		"practiceMatch":      model.Practice.Get,
		"qualificationMatch": model.Qualification.Get,
		"playoffMatch":       model.Playoff.Get,

		// MatchStatus enum values.
		"matchScheduled": model.MatchScheduled.Get,
		"matchHidden":    model.MatchHidden.Get,
		"redWonMatch":    model.RedWonMatch.Get,
		"blueWonMatch":   model.BlueWonMatch.Get,
		"tieMatch":       model.TieMatch.Get,
	}

	return web
}

// Starts the webserver and blocks, waiting on requests. Does not return until the application exits.
func (web *Web) ServeWebInterface(port int) {
	http.Handle("/static/", http.StripPrefix("/static/", addNoCacheHeader(http.FileServer(staticFiles()))))
	http.Handle("/", web.newHandler())
	if err := web.loadCertificate(); err != nil {
		// The pages and field devices work without it; only the app cannot sign in.
		log.Printf("No HTTPS, so the app cannot sign in: %v", err)
	}
	web.renewFieldAppToken()
	go web.watchEnds(context.Background())
	go web.codeJournal.Run(context.Background())
	go web.watchForNotices(context.Background())
	go web.watchOwners(context.Background())
	go web.tellPhones(context.Background())
	go web.announceField(context.Background(), port)
	web.arena.Do(web.fetchMissingTeamInfo)

	// Start Server
	// A field management system without its web interface cannot be operated, so failing to serve it is fatal.
	listener, err := net.Listen("tcp", fmt.Sprintf(":%d", port))
	if err != nil {
		log.Fatalf("HTTP server error: %v", err)
	}
	log.Printf("Serving HTTP and HTTPS requests on port %d", port)
	go web.announceField(context.Background(), port)
	if err = web.serve(listener, http.DefaultServeMux); err != nil {
		log.Fatalf("HTTP server error: %v", err)
	}
}

// Serves the root page of Cheesy Arena, which is also what any other page that does not exist shows. An API path
// that does not exist is an error instead: a script or device that asked for it would otherwise take the page's
// 200 as an answer.
func (web *Web) indexHandler(w http.ResponseWriter, r *http.Request) {
	if strings.HasPrefix(r.URL.Path, "/api/") {
		writeJsonError(w, http.StatusNotFound, "there is no "+r.URL.Path+" in Galaxia's API (see /api/v1/openapi.yaml)")
		return
	}
	data := struct {
		practicePage
		NoAccounts bool
		Guide      *setupGuide // What is left to set up, for those who can do it; nil if there is nothing.
		MayChoose  bool        // What the field is used for.
		Chosen     bool
	}{
		web.practicePageData(r), !web.hasLogin(), web.setupGuideForHome(r), web.requestMay(r, model.PermSettings),
		web.arena.EventSettings.FieldUse != "",
	}
	web.renderPage(w, "templates/index.html", data, "templates/practice_panel.html")
}

// Adds a "Cache-Control: no-cache" header to the given handler to force browser validation of last modified time.
func addNoCacheHeader(handler http.Handler) http.Handler {
	return http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			w.Header().Add("Cache-Control", "no-cache")
			handler.ServeHTTP(w, r)
		},
	)
}

// Sets up the mapping between URLs and handlers.
func (web *Web) newHandler() http.Handler {
	return web.hostGuard(web.addressGuard(crossSiteGuard(web.newRoutes())))
}

// newRoutes registers every route of the server.
func (web *Web) newRoutes() *routeMux {
	mux := newRouteMux(web.lockedHandler)
	mux.HandleFunc("GET /", web.indexHandler)
	mux.HandleFunc("GET /alliance_selection", web.allianceSelectionGetHandler)
	mux.HandleFunc("POST /alliance_selection", web.allianceSelectionPostHandler)
	mux.HandleFunc("GET /alliance_selection/websocket", web.allianceSelectionWebsocketHandler)
	mux.HandleFunc("POST /alliance_selection/finalize", web.allianceSelectionFinalizeHandler)
	mux.HandleFunc("POST /alliance_selection/reset", web.allianceSelectionResetHandler)
	mux.HandleFunc("POST /alliance_selection/start", web.allianceSelectionStartHandler)
	mux.HandleFunc("GET /api/alliances", web.alliancesApiHandler)
	mux.HandleFunc("GET /api/v1/games", web.gamesApiListHandler)
	mux.HandleFunc("POST /api/v1/games/score", web.gameApiScoreHandler)
	mux.HandleFunc("POST /api/v1/games/validate", web.gameApiValidateHandler)
	mux.HandleFunc("GET /api/v1/games/{id}", web.gameApiGetHandler)
	mux.HandleFunc("PUT /api/v1/games/{id}", web.gameApiPutHandler)
	mux.HandleFunc("GET /api/arena/websocket", web.arenaWebsocketApiHandler)
	mux.HandleFunc("GET /api/bracket/svg", web.bracketSvgApiHandler)
	mux.HandleFunc("GET /api/matches/{type}", web.matchesApiHandler)
	mux.HandleFunc("GET /api/rankings", web.rankingsApiHandler)
	mux.HandleFunc("GET /api/sponsor_slides", web.sponsorSlidesApiHandler)
	mux.HandleFunc("GET /api/teams/{teamId}/avatar", web.teamAvatarsApiHandler)
	mux.HandleFunc("GET /display", web.placeholderDisplayHandler)
	mux.HandleFunc("GET /display/websocket", web.placeholderDisplayWebsocketHandler)
	mux.HandleFunc("GET /displays/alliance_station", web.allianceStationDisplayHandler)
	mux.HandleFunc("GET /displays/alliance_station/websocket", web.allianceStationDisplayWebsocketHandler)
	mux.HandleFunc("GET /displays/announcer", web.announcerDisplayHandler)
	mux.HandleFunc("GET /displays/announcer/match_load", web.announcerDisplayMatchLoadHandler)
	mux.HandleFunc("GET /displays/announcer/score_posted", web.announcerDisplayScorePostedHandler)
	mux.HandleFunc("GET /displays/announcer/websocket", web.announcerDisplayWebsocketHandler)
	mux.HandleFunc("GET /displays/audience", web.audienceDisplayHandler)
	mux.HandleFunc("GET /displays/audience/websocket", web.audienceDisplayWebsocketHandler)
	mux.HandleFunc("GET /displays/bracket", web.bracketDisplayHandler)
	mux.HandleFunc("GET /displays/bracket/websocket", web.bracketDisplayWebsocketHandler)
	mux.HandleFunc("GET /displays/field_monitor", web.fieldMonitorDisplayHandler)
	mux.HandleFunc("GET /displays/field_monitor/websocket", web.fieldMonitorDisplayWebsocketHandler)
	mux.HandleFunc("GET /displays/fms_field_monitor", web.fmsFieldMonitorDisplayHandler)
	mux.HandleFunc("GET /displays/fms_field_monitor/websocket", web.fieldMonitorDisplayWebsocketHandler)
	mux.HandleFunc("GET /displays/logo", web.logoDisplayHandler)
	mux.HandleFunc("GET /displays/logo/websocket", web.logoDisplayWebsocketHandler)
	mux.HandleFunc("GET /displays/queueing", web.queueingDisplayHandler)
	mux.HandleFunc("GET /displays/queueing/match_load", web.queueingDisplayMatchLoadHandler)
	mux.HandleFunc("GET /displays/queueing/websocket", web.queueingDisplayWebsocketHandler)
	mux.HandleFunc("GET /displays/rankings", web.rankingsDisplayHandler)
	mux.HandleFunc("GET /displays/rankings/websocket", web.rankingsDisplayWebsocketHandler)
	mux.HandleFunc("GET /displays/team_estop", web.teamEStopDisplayHandler)
	mux.HandleFunc("GET /displays/team_estop/websocket", web.teamEStopDisplayWebsocketHandler)
	mux.HandleFunc("GET /displays/twitch", web.twitchDisplayHandler)
	mux.HandleFunc("GET /displays/twitch/websocket", web.twitchDisplayWebsocketHandler)
	mux.HandleFunc("GET /displays/unpicked", web.unpickedDisplayHandler)
	mux.HandleFunc("GET /displays/unpicked/websocket", web.unpickedDisplayWebsocketHandler)
	mux.HandleFunc("GET /displays/wall", web.wallDisplayHandler)
	mux.HandleFunc("GET /displays/wall/websocket", web.wallDisplayWebsocketHandler)
	mux.HandleFunc("GET /displays/webpage", web.webpageDisplayHandler)
	mux.HandleFunc("GET /displays/webpage/websocket", web.webpageDisplayWebsocketHandler)
	mux.HandleFunc("GET /displays/youtube", web.youtubeDisplayHandler)
	mux.HandleFunc("GET /displays/youtube/websocket", web.youtubeDisplayWebsocketHandler)
	mux.HandleFunc("GET /handbook", web.handbookHandler)
	mux.HandleFunc("GET /handbook/images/{name}", web.handbookImageHandler)
	mux.HandleFunc("GET /login", web.loginHandler)
	mux.HandleFunc("POST /login", web.loginPostHandler)
	mux.HandleFunc("POST /logout", web.logoutHandler)
	mux.HandleFunc("GET /match_play", web.matchPlayHandler)
	mux.HandleFunc("GET /match_play/match_load", web.matchPlayMatchLoadHandler)
	mux.HandleFunc("GET /match_play/websocket", web.matchPlayWebsocketHandler)
	mux.HandleFunc("GET /match_logs", web.matchLogsHandler)
	mux.HandleFunc("GET /match_logs/{matchId}/{stationId}/log", web.matchLogsViewGetHandler)
	mux.HandleFunc("GET /match_logs/export/{matchId}", web.matchLogsExportHandler)
	mux.HandleFunc("GET /match_logs/file/{file}", web.matchLogFileViewHandler)
	mux.HandleFunc("GET /match_logs/file/{file}/export", web.matchLogFileExportHandler)
	mux.HandleFunc("GET /match_logs/team", web.teamMatchLogsHandler)
	mux.HandleFunc("GET /match_logs/team/{team}", web.teamMatchLogsHandler)
	mux.HandleFunc("GET /reports/connection/team/{team}", web.teamConnectionReportHandler)
	mux.HandleFunc("GET /match_review", web.matchReviewHandler)
	mux.HandleFunc("GET /match_review/{matchId}/edit", web.matchReviewEditGetHandler)
	mux.HandleFunc("POST /match_review/{matchId}/edit", web.matchReviewEditPostHandler)
	mux.HandleFunc("POST /match_review/{matchId}/summary", web.matchReviewSummaryPostHandler)
	mux.HandleFunc("POST /match_review/{matchId}/undo", web.matchReviewUndoPostHandler)
	mux.HandleFunc("GET /practice/queue", web.practiceQueueGetHandler)
	mux.HandleFunc("POST /practice/queue/add", web.practiceQueueAddPostHandler)
	mux.HandleFunc("POST /practice/queue/make_match", web.practiceQueueMakeMatchPostHandler)
	mux.HandleFunc("POST /practice/queue/options", web.practiceQueueOptionsPostHandler)
	mux.HandleFunc("POST /practice/queue/{id}/{action}", web.practiceQueueEntryPostHandler)
	mux.HandleFunc("GET /panels/scoring/{position}", web.scoringPanelHandler)
	mux.HandleFunc("GET /panels/scoring/{position}/manifest", web.scoringPanelManifestHandler)
	mux.HandleFunc("GET /panels/scoring/{position}/websocket", web.scoringPanelWebsocketHandler)
	mux.HandleFunc("GET /panels/element", web.elementPanelHandler)
	mux.HandleFunc("GET /panels/referee", web.refereePanelHandler)
	mux.HandleFunc("GET /panels/referee/foul_list", web.refereePanelFoulListHandler)
	mux.HandleFunc("GET /panels/referee/websocket", web.refereePanelWebsocketHandler)
	mux.HandleFunc("GET /reports/csv/backups", web.backupTeamsCsvReportHandler)
	mux.HandleFunc("GET /reports/csv/fta", web.ftaCsvReportHandler)
	mux.HandleFunc("GET /reports/csv/rankings", web.rankingsCsvReportHandler)
	mux.HandleFunc("GET /reports/csv/schedule/{type}", web.scheduleCsvReportHandler)
	mux.HandleFunc("GET /reports/csv/teams", web.teamsCsvReportHandler)
	mux.HandleFunc("GET /reports/csv/wpa_keys", web.wpaKeysCsvReportHandler)
	mux.HandleFunc("GET /reports/pdf/alliances", web.alliancesPdfReportHandler)
	mux.HandleFunc("GET /reports/pdf/backups", web.backupsPdfReportHandler)
	mux.HandleFunc("GET /reports/pdf/bracket", web.bracketPdfReportHandler)
	mux.HandleFunc("GET /reports/pdf/coupons", web.couponsPdfReportHandler)
	mux.HandleFunc("GET /reports/pdf/cycle/{type}", web.cyclePdfReportHandler)
	mux.HandleFunc("GET /reports/pdf/judging_schedule", web.judgingSchedulePdfReportHandler)
	mux.HandleFunc("GET /reports/pdf/rankings", web.rankingsPdfReportHandler)
	mux.HandleFunc("GET /reports/pdf/schedule/{type}", web.schedulePdfReportHandler)
	mux.HandleFunc("GET /reports/pdf/teams", web.teamsPdfReportHandler)
	mux.HandleFunc("GET /queue", web.queueJoinPageHandler)
	mux.HandleFunc("POST /queue/join", web.queueJoinPostHandler)
	mux.HandleFunc("POST /queue/leave", web.queueLeavePostHandler)
	mux.HandleFunc("GET /queue/state", web.queueStateHandler)
	mux.HandleFunc("GET /queue/websocket", web.queueWebsocketHandler)
	mux.HandleFunc("GET /setup/awards", web.awardsGetHandler)
	mux.HandleFunc("POST /setup/awards", web.awardsPostHandler)
	mux.HandleFunc("GET /setup/breaks", web.breaksGetHandler)
	mux.HandleFunc("POST /setup/breaks", web.breaksPostHandler)
	mux.HandleFunc("POST /setup/db/clear/{type}", web.clearDbHandler)
	mux.HandleUnlocked("POST /setup/db/restore", web.restoreDbHandler)
	mux.HandleFunc("GET /setup/db/save", web.saveDbHandler)
	mux.HandleFunc("GET /setup/displays", web.displaysGetHandler)
	mux.HandleFunc("GET /setup/displays/websocket", web.displaysWebsocketHandler)
	mux.HandleFunc("GET /setup/games", web.gamesGetHandler)
	mux.HandleFunc("GET /setup/field_testing", web.fieldTestingGetHandler)
	mux.HandleFunc("GET /setup/field_testing/websocket", web.fieldTestingWebsocketHandler)
	mux.HandleFunc("GET /setup/judging", web.judgingGetHandler)
	mux.HandleFunc("POST /setup/judging/clear", web.judgingClearPostHandler)
	mux.HandleFunc("POST /setup/judging/generate", web.judgingGeneratePostHandler)
	mux.HandleFunc("GET /setup/lower_thirds", web.lowerThirdsGetHandler)
	mux.HandleFunc("GET /setup/lower_thirds/websocket", web.lowerThirdsWebsocketHandler)
	mux.HandleFunc("GET /setup/schedule", web.scheduleGetHandler)
	mux.HandleFunc("POST /setup/schedule/generate", web.scheduleGeneratePostHandler)
	mux.HandleFunc("POST /setup/schedule/save", web.scheduleSavePostHandler)
	mux.HandleFunc("GET /setup/settings", web.settingsGetHandler)
	mux.HandleFunc("POST /setup/settings", web.settingsPostHandler)
	mux.HandleFunc("POST /setup/settings/publish_alliances", web.settingsPublishAlliancesHandler)
	mux.HandleFunc("POST /setup/settings/publish_awards", web.settingsPublishAwardsHandler)
	mux.HandleFunc("POST /setup/settings/publish_matches", web.settingsPublishMatchesHandler)
	mux.HandleFunc("POST /setup/settings/publish_rankings", web.settingsPublishRankingsHandler)
	mux.HandleFunc("POST /setup/settings/publish_teams", web.settingsPublishTeamsHandler)
	mux.HandleFunc("GET /setup/sponsor_slides", web.sponsorSlidesGetHandler)
	mux.HandleFunc("POST /setup/sponsor_slides", web.sponsorSlidesPostHandler)
	mux.HandleFunc("GET /setup/teams", web.teamsGetHandler)
	mux.HandleFunc("POST /setup/teams", web.teamsPostHandler)
	mux.HandleFunc("POST /setup/teams/{id}/delete", web.teamDeletePostHandler)
	mux.HandleFunc("GET /setup/teams/{id}/edit", web.teamEditGetHandler)
	mux.HandleFunc("POST /setup/teams/{id}/edit", web.teamEditPostHandler)
	mux.HandleFunc("POST /setup/teams/clear", web.teamsClearHandler)
	mux.HandleFunc("POST /setup/teams/generate_wpa_keys", web.teamsGenerateWpaKeysHandler)
	mux.HandleFunc("POST /setup/teams/refresh", web.teamsRefreshHandler)
	web.addApiRoutes(mux)
	web.addDeviceApiRoutes(mux)
	web.addDeviceRoutes(mux)
	web.addFieldRoutes(mux)
	web.addDeviceTransportRoutes(mux)
	web.addLightingRoutes(mux)
	web.addAutomationRoutes(mux)
	web.addWebhookRoutes(mux)
	web.addObsRoutes(mux)
	web.addCameraRoutes(mux)
	web.addUserRoutes(mux)
	web.addAccessRoutes(mux)
	web.addEndingRoutes(mux)
	web.addTeamInviteRoutes(mux)
	web.addAppApiRoutes(mux)
	web.addPracticeRoutes(mux)
	web.addAuthRoutes(mux)
	web.addRobotRoutes(mux)
	web.addBatteryRoutes(mux)
	web.addSetupGuideRoutes(mux)
	web.addBackupRoutes(mux)
	web.addProgrammingRoutes(mux)
	web.addCodeJournalRoutes(mux)
	web.addWorkshopRoutes(mux)
	web.addFirstTryRoutes(mux)
	web.addNoticeRoutes(mux)
	web.addAndroidAppRoutes(mux)
	web.pages = mux.patterns
	return mux
}

// Writes the given error out as plain text with a status code of 500.
func handleWebErr(w http.ResponseWriter, err error) {
	var requestErr *requestError
	if errors.As(err, &requestErr) {
		// The request asked for something that is not there or does not make sense: the server is fine.
		http.Error(w, requestErr.Error(), requestErr.status)
		return
	}
	if errors.Is(err, model.ErrRecordNotFound) {
		// Most often a page left open after someone else deleted the thing it shows.
		http.Error(w, err.Error()+"; reload the page.", http.StatusNotFound)
		return
	}
	log.Printf("HTTP request error: %v", err)
	http.Error(w, "Internal server error: "+err.Error(), 500)
}

// requestError is an error in what a request asked for, answered with its own status instead of a server error.
type requestError struct {
	status int
	err    error
}

func (e *requestError) Error() string { return e.err.Error() }
func (e *requestError) Unwrap() error { return e.err }

// notFound is an error for a request that names something there is none of.
func notFound(format string, args ...any) error {
	return &requestError{http.StatusNotFound, fmt.Errorf(format, args...)}
}

// badRequest is an error for a request that cannot be read.
func badRequest(err error) error {
	return &requestError{http.StatusBadRequest, err}
}

// Prepends the base directory to the template filenames.
func (web *Web) parseFiles(filenames ...string) (*template.Template, error) {
	var paths []string
	for _, filename := range filenames {
		paths = append(paths, filepath.Join(model.BaseDir, filename))
	}

	template := template.New("").Funcs(web.templateHelpers)
	return template.ParseFiles(paths...)
}
