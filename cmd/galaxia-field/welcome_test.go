package main

import (
	"context"
	"github.com/DavidMasin/galaxia-fms/fieldctl"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

const (
	testPhone  = "10.0.100.60"
	testLaptop = "10.0.100.30"
)

func testWelcome(t *testing.T) (http.Handler, *server) {
	s := testServer(t)
	galaxia := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v1/auth/login":
			body := make([]byte, 500)
			size, _ := r.Body.Read(body)
			if !strings.Contains(string(body[:size]), `"password":"right"`) {
				w.WriteHeader(http.StatusUnauthorized)
				_, _ = w.Write([]byte(`{"error":"wrong username or password"}`))
				return
			}
			_, _ = w.Write([]byte(`{"token":"gapp_1","account":{"username":"dana","name":"Dana","permissions":["robot"]}}`))
		case "/api/v1/auth/web-session":
			assert.Equal(t, "Bearer gapp_1", r.Header.Get("Authorization"))
			_, _ = w.Write([]byte(`{"url":"/api/v1/auth/web-session/one-use"}`))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(galaxia.Close)
	s.profile.Fms.Url = galaxia.URL
	s.profile.Internet = fieldctl.InternetSettings{Router: "10.0.100.9", Wifi: true}
	_, err := s.controller.Access.Change(context.Background(), fieldctl.AccessRequest{Action: "settings", On: true,
		Welcome: true, Robot: true})
	require.NoError(t, err)
	return (&welcome{access: s.controller.Access, profile: s.profile}).routes(), s
}

type visit struct {
	method, path, from, host, cookie, origin string
	form                                     url.Values
}

func (v visit) do(handler http.Handler) *http.Response {
	method, host, from := v.method, v.host, v.from
	if method == "" {
		method = "GET"
	}
	if host == "" {
		host = "galaxiafms.local"
	}
	if from == "" {
		from = testPhone
	}
	r := httptest.NewRequest(method, v.path, strings.NewReader(v.form.Encode()))
	r.RemoteAddr, r.Host = from+":5000", host
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	r.Header.Set("User-Agent", "Mozilla/5.0 (iPhone; CPU iPhone OS 26_0 like Mac OS X)")
	if v.origin != "" {
		r.Header.Set("Origin", v.origin)
	}
	if v.cookie != "" {
		r.AddCookie(&http.Cookie{Name: welcomeCookie, Value: v.cookie})
	}
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, r)
	return w.Result()
}

func text(response *http.Response) string {
	var builder strings.Builder
	_ = response.Write(&builder)
	return builder.String()
}

func TestJoiningTheWifiLeadsToTheSignInPage(t *testing.T) {
	handler, _ := testWelcome(t)
	for host, path := range map[string]string{"captive.apple.com": "/hotspot-detect.html",
		"connectivitycheck.gstatic.com": "/generate_204", "www.msftconnecttest.com": "/connecttest.txt",
		"example.com": "/anything"} {
		response := visit{path: path, host: host}.do(handler)
		assert.Equal(t, http.StatusFound, response.StatusCode, host)
		assert.Equal(t, "http://10.0.100.5/", response.Header.Get("Location"), host)
	}
	page := text(visit{path: "/", host: "10.0.100.5"}.do(handler))
	assert.Contains(t, page, "Just use Wi-Fi")
	assert.Contains(t, page, `name="password"`)

	response := visit{method: "POST", path: "/wifi"}.do(handler)
	assert.Equal(t, http.StatusSeeOther, response.StatusCode)
	page = text(visit{path: "/"}.do(handler))
	assert.Contains(t, page, "on the Wi-Fi")
	assert.Contains(t, page, "Need an account")
	assert.NotContains(t, page, "Open Galaxia")
	// It is not sent there again, and may still sign in.
	assert.Equal(t, http.StatusServiceUnavailable, visit{path: "/x", host: "example.com"}.do(handler).StatusCode)
	assert.Contains(t, page, `name="password"`)
}

// A device that has not signed in gets nothing from anywhere else, so the page's colours and font come from here.
func TestTheSignInPageBringsItsOwnLook(t *testing.T) {
	handler, _ := testWelcome(t)
	assert.Contains(t, text(visit{path: "/"}.do(handler)), `href="/tokens.css"`)
	for path, kind := range map[string]string{"/tokens.css": "text/css", "/fonts/rubik.woff2": "font/woff2"} {
		response := visit{path: path}.do(handler)
		assert.Equal(t, http.StatusOK, response.StatusCode, path)
		assert.Contains(t, response.Header.Get("Content-Type"), kind, path)
	}
	assert.Contains(t, visit{path: "/"}.do(handler).Header.Get("Content-Security-Policy"), "font-src 'self'")
}

func TestSigningInOnThePage(t *testing.T) {
	handler, _ := testWelcome(t)
	wrong := visit{method: "POST", path: "/signin", form: url.Values{"username": {`da"na`}, "password": {"no"}}}
	response := wrong.do(handler)
	assert.Equal(t, http.StatusForbidden, response.StatusCode)
	page := text(response)
	assert.Contains(t, page, "Wrong username or password.")
	assert.Contains(t, page, `value="da&#34;na"`)
	for i := 0; i < 4; i++ {
		wrong.do(handler)
	}
	right := visit{method: "POST", path: "/signin", form: url.Values{"username": {"dana"}, "password": {"right"}}}
	assert.Equal(t, http.StatusTooManyRequests, right.do(handler).StatusCode)

	right.from = testLaptop
	response = right.do(handler)
	require.Equal(t, http.StatusSeeOther, response.StatusCode)
	require.Len(t, response.Cookies(), 1)
	cookie := response.Cookies()[0]
	assert.True(t, cookie.HttpOnly)
	assert.Equal(t, http.SameSiteStrictMode, cookie.SameSite)
	page = text(visit{path: "/", from: testLaptop, cookie: cookie.Value}.do(handler))
	assert.Contains(t, page, "on, Dana")
	assert.Contains(t, page, "Sign out")

	// Open Galaxia signs this browser in there, and no other browser on the device or at the address.
	response = visit{method: "POST", path: "/galaxia", from: testLaptop, cookie: cookie.Value}.do(handler)
	assert.True(t, strings.HasSuffix(response.Header.Get("Location"), "/api/v1/auth/web-session/one-use"))
	assert.True(t, strings.HasPrefix(response.Header.Get("Location"), "http://galaxiafms.local:"))
	response = visit{method: "POST", path: "/galaxia", from: testLaptop}.do(handler)
	assert.True(t, strings.HasSuffix(response.Header.Get("Location"), "/"))
	assert.NotContains(t, response.Header.Get("Location"), "one-use")
	assert.Equal(t, http.StatusForbidden, visit{method: "POST", path: "/robot-key", from: testLaptop}.do(handler).StatusCode)
	assert.Equal(t, http.StatusForbidden, visit{method: "POST", path: "/signout", from: testLaptop}.do(handler).StatusCode)

	assert.Equal(t, http.StatusSeeOther,
		visit{method: "POST", path: "/signout", from: testLaptop, cookie: cookie.Value}.do(handler).StatusCode)
	assert.NotContains(t, text(visit{path: "/", from: testLaptop, cookie: cookie.Value}.do(handler)), "Dana")
}

func TestOtherPagesCannotSignADeviceIn(t *testing.T) {
	handler, _ := testWelcome(t)
	form := url.Values{"username": {"dana"}, "password": {"right"}}
	assert.Equal(t, http.StatusForbidden,
		visit{method: "POST", path: "/signin", origin: "http://evil.example", form: form}.do(handler).StatusCode)
	// A name of theirs that leads here is not the field.
	response := visit{method: "POST", path: "/signin", host: "evil.example", origin: "http://evil.example", form: form}.do(handler)
	assert.Equal(t, http.StatusFound, response.StatusCode)
	assert.Empty(t, response.Cookies())
	assert.Equal(t, http.StatusSeeOther,
		visit{method: "POST", path: "/signin", origin: "http://galaxiafms.local", form: form}.do(handler).StatusCode)
	assert.Equal(t, "same-origin", visit{path: "/"}.do(handler).Header.Get("Referrer-Policy"),
		"with no-referrer the page's own forms come without their origin, and are refused")
	assert.Equal(t, "DENY", visit{path: "/"}.do(handler).Header.Get("X-Frame-Options"))
}

func TestAccessPanel(t *testing.T) {
	_, s := testWelcome(t)
	handler := s.routes()
	assert.Equal(t, http.StatusOK, request(handler, "GET", "/api/access", "127.0.0.1:5000", "localhost:8770", nil))
	for _, method := range []string{"GET", "POST"} {
		assert.Equal(t, http.StatusForbidden, request(handler, method, "/api/access", "10.0.100.20:5000", "10.0.100.5:8770", nil))
	}
	assert.Equal(t, http.StatusBadRequest, request(handler, "POST", "/api/access", "127.0.0.1:5000", "localhost:8770", nil))
	// The sign-in page's own port has nothing of the field app's.
	welcome, _ := testWelcome(t)
	for _, path := range []string{"/api/access", "/api/state", "/api/profile", "/app.js", "/index.html"} {
		assert.Equal(t, http.StatusNotFound, visit{path: path}.do(welcome).StatusCode, path)
	}
}
