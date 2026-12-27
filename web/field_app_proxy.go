// The field app through the FMS: the app on a phone signs in to the FMS, and what it asks of the field app (the
// field's modes, network and internet) is passed on to it on the same computer. The field app takes what comes from
// this computer as from somebody sitting at it, so only what is listed here is passed on, each with the permission it
// takes. What shows or changes stored passwords, takes files or closes the field app stays at the computer.

package web

import (
	"context"
	"github.com/DavidMasin/galaxia-fms/model"
	"net/http"
	"net/http/httputil"
	"net/url"
	"time"
)

// fieldAppUrl is where the field app listens; tests put their own here.
var fieldAppUrl = "http://localhost:8770"

// fieldAppRoutes are the routes of the field app that are passed on: under /api there, and under
// /api/v1/field-app here.
var fieldAppRoutes = []struct {
	method, path string
	permission   model.Permission
}{
	{"GET", "/state", model.PermView},
	{"GET", "/events", model.PermView},
	{"GET", "/timer", model.PermView},
	{"GET", "/plan/{mode}", model.PermView},
	{"GET", "/preflight/{mode}", model.PermFieldMode},
	{"GET", "/health", model.PermFieldMode},
	{"GET", "/network", model.PermFieldMode},
	{"POST", "/mode", model.PermFieldMode},
	{"POST", "/cancel", model.PermFieldMode},
	{"POST", "/confirm", model.PermFieldMode},
	{"POST", "/dismiss", model.PermFieldMode},
	{"POST", "/undo", model.PermFieldMode},
	{"POST", "/timer", model.PermFieldMode},
	{"POST", "/fix/{mode}/{fix}", model.PermSettings},
	{"POST", "/health/reset", model.PermSettings},
	{"POST", "/switch/identify", model.PermSettings},
	{"GET", "/radio", model.PermSettings},
	{"POST", "/radio/robot/check", model.PermSettings},
	{"POST", "/radio/robot/program", model.PermSettings},
	{"POST", "/radio/galaxia", model.PermSettings},
	{"POST", "/radio/field", model.PermSettings},
	{"GET", "/automation", model.PermSettings},
	{"POST", "/automation/preview", model.PermSettings},
	{"POST", "/automation/add", model.PermSettings},
	{"POST", "/automation/remove", model.PermSettings},
	{"PUT", "/network/port/{port}", model.PermSettings},
	{"PUT", "/network/device/{mac}", model.PermSettings},
	{"POST", "/network/apply", model.PermSettings},
	{"POST", "/network/confirm", model.PermSettings},
	{"GET", "/internet/steps", model.PermSettings},
	{"POST", "/internet", model.PermSettings},
	{"POST", "/internet/check", model.PermSettings},
	{"POST", "/internet/fix/{fix}", model.PermSettings},
}

const fieldAppPrefix = "/api/v1/field-app"

// addFieldAppRoutes registers what is passed on. It runs without the arena's lock: the field app may take minutes,
// and asks the FMS things itself meanwhile.
func (web *Web) addFieldAppRoutes(mux *routeMux) {
	target, err := url.Parse(fieldAppUrl)
	if err != nil {
		return
	}
	proxy := &httputil.ReverseProxy{
		Rewrite: func(request *httputil.ProxyRequest) {
			request.SetURL(target)
			request.Out.URL.Path = "/api" + request.In.URL.Path[len(fieldAppPrefix):]
			request.Out.URL.RawPath = ""
			request.Out.Host = target.Host
			// The sender's sign-in is the FMS's business, and the field app refuses what other pages ask.
			for _, name := range []string{
				"Authorization", "Cookie", "Origin", "Referer", "Sec-Fetch-Site", "Sec-Fetch-Mode", "Sec-Fetch-Dest",
				"X-Field-Key",
			} {
				request.Out.Header.Del(name)
			}
		},
		Transport: &http.Transport{
			// Never through a proxy set for the internet: the field app is on this computer.
			Proxy: nil, ResponseHeaderTimeout: 4 * time.Minute, MaxIdleConnsPerHost: 4,
		},
		FlushInterval: -1, // The field's state is a stream.
		ErrorHandler: func(w http.ResponseWriter, r *http.Request, err error) {
			writeJsonError(w, http.StatusBadGateway, "the field app is not running on the field's computer")
		},
	}
	for _, route := range fieldAppRoutes {
		mux.HandleUnlocked(route.method+" "+fieldAppPrefix+route.path, web.fieldAppHandler(proxy, route.permission))
	}
}

func (web *Web) fieldAppHandler(proxy http.Handler, permission model.Permission) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var key any = &struct{ request *http.Request }{r}
		ctx, cancel := context.WithCancel(r.Context())
		defer cancel()
		if !web.lockedPart(w, func(w http.ResponseWriter) bool {
			// Always somebody known: the field app's own page asks nobody only because it is on the computer itself.
			who := web.requestIdentity(r)
			if who == nil || who.byAddress {
				w.Header().Set("WWW-Authenticate", `Bearer realm="galaxia-fms"`)
				writeJsonError(w, http.StatusUnauthorized, "sign in first")
				return false
			}
			if !isSameOrigin(r) {
				writeJsonError(w, http.StatusForbidden, "requests from other pages are refused")
				return false
			}
			if !who.can(permission) {
				web.refuse(w, r, who, permission)
				return false
			}
			if r.Method != http.MethodGet {
				web.audit(r, "field_app", r.Method+" "+r.URL.Path[len(fieldAppPrefix):], nil)
			}
			web.trackConnection(key, r, cancel)
			return true
		}) {
			return
		}
		defer web.forgetConnection(key)
		proxy.ServeHTTP(w, r.WithContext(ctx))
	}
}
