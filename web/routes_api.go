// The version 1 API's routes. They are listed in a table so that a test can check every one of them against the
// OpenAPI description in docs/openapi.yaml, and the reverse.

package web

import (
	"github.com/DavidMasin/galaxia-fms/model"
	"net/http"
)

// openApiSpecPath is where the OpenAPI description lives, relative to the base directory.
const openApiSpecPath = "docs/openapi.yaml"

// apiRoute is one operation of the version 1 API.
type apiRoute struct {
	method  string
	path    string // As in the OpenAPI description, with {parameters}.
	handler func(web *Web) http.HandlerFunc
}

// unlockedApiPaths are answered without the arena's lock, because they read nothing of the arena.
var unlockedApiPaths = map[string]bool{
	"/api/v1/time": true, "/api/v1/openapi.yaml": true, "/api/v1/openapi.json": true,
}

// publicApiPaths are open to anyone even while logins are needed: the clock (displays and devices measure their
// offset with it), health, the description, and who am I.
var publicApiPaths = map[string]bool{
	"/api/v1/time": true, "/api/v1/health": true, "/api/v1/openapi.yaml": true, "/api/v1/openapi.json": true,
	"/api/v1/auth": true,
}

// identifiedApiPaths need somebody known while logins are needed, also when watching is open: they say who did what,
// and from where.
var identifiedApiPaths = map[string]bool{"/api/v1/journal": true, "/api/v1/journal/{day}": true}

// apiRoutes lists the operations of the version 1 API that this file registers. The game routes are registered in
// newHandler, before this table existed; they are listed here too so the description test covers them.
var apiRoutes = []apiRoute{
	{"GET", "/api/v1/time", func(web *Web) http.HandlerFunc { return web.apiTimeHandler }},
	{"GET", "/api/v1/health", func(web *Web) http.HandlerFunc { return web.apiHealthHandler }},
	{"GET", "/api/v1/openapi.yaml", func(web *Web) http.HandlerFunc { return web.apiSpecHandler }},
	{"GET", "/api/v1/openapi.json", func(web *Web) http.HandlerFunc { return web.apiSpecJsonHandler }},
	{"GET", "/api/v1/auth", func(web *Web) http.HandlerFunc { return web.apiAuthHandler }},
	{"GET", "/api/v1/game", func(web *Web) http.HandlerFunc { return web.apiGameHandler }},
	{"GET", "/api/v1/match", func(web *Web) http.HandlerFunc { return web.apiCurrentMatchHandler }},
	{"GET", "/api/v1/matches", func(web *Web) http.HandlerFunc { return web.apiMatchesHandler }},
	{"GET", "/api/v1/matches/{id}", func(web *Web) http.HandlerFunc { return web.apiMatchHandler }},
	{"GET", "/api/v1/rankings", func(web *Web) http.HandlerFunc { return web.apiRankingsHandler }},
	{"GET", "/api/v1/teams", func(web *Web) http.HandlerFunc { return web.apiTeamsHandler }},
	{"GET", "/api/v1/alliances", func(web *Web) http.HandlerFunc { return web.apiAlliancesHandler }},
	{"GET", "/api/v1/events", func(web *Web) http.HandlerFunc { return web.apiEventsHandler }},
	{"GET", "/api/v1/events/stream", func(web *Web) http.HandlerFunc { return web.apiEventStreamHandler }},
	{"GET", "/api/v1/events/ws", func(web *Web) http.HandlerFunc { return web.apiEventSocketHandler }},
	{"GET", "/api/v1/exports/{file}", func(web *Web) http.HandlerFunc { return web.apiExportHandler }},
	{"GET", "/api/v1/journal", func(web *Web) http.HandlerFunc { return web.apiJournalHandler }},
	{"GET", "/api/v1/journal/{day}", func(web *Web) http.HandlerFunc { return web.apiJournalDayHandler }},
	{"GET", "/api/v1/cameras", func(web *Web) http.HandlerFunc { return web.apiCamerasHandler }},
	{"POST", "/api/v1/cameras", func(web *Web) http.HandlerFunc { return web.apiCameraReportHandler }},
	{"GET", "/api/v1/match_logs", func(web *Web) http.HandlerFunc { return web.apiMatchLogsHandler }},
	{
		"GET", "/api/v1/diagnostics/connection/{matchId}/{stationId}",
		func(web *Web) http.HandlerFunc { return web.apiConnectionReportHandler },
	},
}

// alreadyRegisteredApiRoutes are version 1 operations registered elsewhere in newHandler. They are part of the API
// and must be described like the rest.
var alreadyRegisteredApiRoutes = [][2]string{
	{"GET", "/api/v1/games"},
	{"POST", "/api/v1/games/score"},
	{"POST", "/api/v1/games/validate"},
	{"GET", "/api/v1/games/{id}"},
	{"PUT", "/api/v1/games/{id}"},
}

// addApiRoutes registers the version 1 API. Every operation in the table only reads, or takes a
// report that changes nothing but what is shown, so while logins are needed each
// needs a login or an API token of any role, unless it is public.
func (web *Web) addApiRoutes(mux *routeMux) {
	web.addAutomationApiRoutes(mux)
	for _, route := range apiRoutes {
		handler := route.handler(web)
		if identifiedApiPaths[route.path] {
			handler = web.identifiedReaderOnly(handler)
		} else if !publicApiPaths[route.path] {
			handler = web.readerOnly(handler)
		}
		if unlockedApiPaths[route.path] {
			mux.HandleUnlocked(route.method+" "+route.path, handler)
		} else {
			mux.HandleFunc(route.method+" "+route.path, handler)
		}
	}
}

// identifiedReaderOnly is readerOnly without what is open to everybody who watches.
func (web *Web) identifiedReaderOnly(handler http.HandlerFunc) http.HandlerFunc {
	return web.readerOnly(func(w http.ResponseWriter, r *http.Request) {
		if web.isIdentified(w, r) {
			handler(w, r)
		}
	})
}

// isIdentified lets a request through if it comes from somebody known, or if logins are off, and otherwise answers it.
func (web *Web) isIdentified(w http.ResponseWriter, r *http.Request) bool {
	if web.authEnabled() && web.requestIdentity(r) == nil {
		web.refuse(w, r, nil, model.PermView)
		return false
	}
	return true
}

// readerOnly lets a request through to the handler if it may read.
func (web *Web) readerOnly(handler http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if web.userCanRead(w, r) {
			handler(w, r)
		}
	}
}
