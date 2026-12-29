// The page a device meets on the field's Wi-Fi, on port 80 of the field address: sign in with an account of this
// field, or just use the Wi-Fi; then what the device may reach, and how to reach the robot. See fieldctl/access.go.
//
// Phones and computers find it by themselves. They ask for a page they know when they join a Wi-Fi, and open whatever
// comes instead; until a device has chosen, every name it looks up leads here. The page works without JavaScript.

package main

import (
	"embed"
	"errors"
	"github.com/DavidMasin/galaxia-fms/fieldctl"
	"github.com/DavidMasin/galaxia-fms/join"
	"github.com/DavidMasin/galaxia-fms/look"
	"html/template"
	"log"
	"mime"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
)

//go:embed welcome
var welcomeFiles embed.FS

var welcomeTemplate = template.Must(template.New("welcome.html").Funcs(template.FuncMap{
	"clock": func(at time.Time) string { return at.Format("15:04") },
}).ParseFS(welcomeFiles, "welcome/welcome.html"))

// welcomeCookie is the browser that signed in, as fieldctl's LoginAccess knows it.
const welcomeCookie = "galaxia_field_access"

type welcome struct {
	access  *fieldctl.LoginAccess
	profile *fieldctl.Profile
}

// connectivityAnswers is what each system wants from the page it checks the internet with. A device that has just
// chosen may still have this computer's address for that page.
var connectivityAnswers = map[string]string{
	"/hotspot-detect.html":       "<HTML><HEAD><TITLE>Success</TITLE></HEAD><BODY>Success</BODY></HTML>",
	"/library/test/success.html": "<HTML><HEAD><TITLE>Success</TITLE></HEAD><BODY>Success</BODY></HTML>",
	"/connecttest.txt":           "Microsoft Connect Test",
	"/ncsi.txt":                  "Microsoft NCSI",
	"/success.txt":               "success\n",
	"/generate_204":              "",
	"/gen_204":                   "",
}

func (page *welcome) routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", page.show)
	mux.HandleFunc("GET "+join.PagePath, func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, page.joinPage(), http.StatusFound)
	})
	mux.HandleFunc("POST /signin", page.signIn)
	mux.HandleFunc("POST /wifi", page.wifi)
	mux.HandleFunc("POST /signout", page.signOut)
	mux.HandleFunc("POST /galaxia", page.galaxia)
	mux.HandleFunc("POST /robot-key", page.robotKey)
	mux.HandleFunc("GET /qrcode.js", func(w http.ResponseWriter, r *http.Request) {
		http.ServeFileFS(w, r, uiFiles, "ui/qrcode.js")
	})
	mux.HandleFunc("GET /icon.svg", func(w http.ResponseWriter, r *http.Request) {
		http.ServeFileFS(w, r, uiFiles, "ui/icon.svg")
	})
	look.Handle(mux, "/")
	mux.HandleFunc("GET /welcome.js", func(w http.ResponseWriter, r *http.Request) {
		http.ServeFileFS(w, r, welcomeFiles, "welcome/welcome.js")
	})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		header := w.Header()
		header.Set("Cache-Control", "no-store")
		header.Set("X-Frame-Options", "DENY")
		header.Set("X-Content-Type-Options", "nosniff")
		// Not no-referrer: a browser then sends "Origin: null" with the page's own forms, which are refused below.
		header.Set("Referrer-Policy", "same-origin")
		header.Set("Content-Security-Policy", "default-src 'none'; style-src 'self' 'unsafe-inline'; font-src 'self'; "+
			"script-src 'self'; img-src 'self' data:; form-action http:; frame-ancestors 'none'; base-uri 'none'")
		if !page.isOurs(r) {
			page.elsewhere(w, r)
			return
		}
		if origin := r.Header.Get("Origin"); r.Method != http.MethodGet && r.Method != http.MethodHead &&
			(origin != "" && origin != "http://"+r.Host || r.Header.Get("Sec-Fetch-Site") == "cross-site") {
			http.Error(w, "requests from other pages are refused", http.StatusForbidden)
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 8<<10)
		mux.ServeHTTP(w, r)
	})
}

// joinPage is where a computer that comes to work on the robot goes on; see joining.go.
func (page *welcome) joinPage() string {
	return "http://" + net.JoinHostPort(page.access.FieldAddress(), strconv.Itoa(fieldctl.FieldAppPort)) + join.PagePath
}

// isOurs says whether the request is for the field and not for a page elsewhere whose name led here.
func (page *welcome) isOurs(r *http.Request) bool {
	host := strings.ToLower(r.Host)
	if name, _, err := net.SplitHostPort(host); err == nil {
		host = name
	}
	return slices.Contains([]string{page.access.FieldAddress(), fieldctl.FieldName, fieldctl.FieldLocalName}, host)
}

// elsewhere answers for a page that is not the field's: the sign-in page before a device has chosen. Afterwards the
// device has the real address in a second, and its own check for the internet is told how things are.
func (page *welcome) elsewhere(w http.ResponseWriter, r *http.Request) {
	visit := page.access.Visit(clientOf(r), "")
	answer, check := connectivityAnswers[r.URL.Path]
	switch {
	case !visit.SignedIn && !visit.WifiOnly:
		http.Redirect(w, r, "http://"+page.access.FieldAddress()+"/", http.StatusFound)
	case !check || !visit.Internet:
		w.Header().Set("Retry-After", "2")
		http.Error(w, "You are on the field's Wi-Fi. Load this page again.", http.StatusServiceUnavailable)
	case answer == "":
		w.WriteHeader(http.StatusNoContent)
	default:
		if !strings.HasSuffix(r.URL.Path, ".html") {
			w.Header().Set("Content-Type", "text/plain")
		}
		_, _ = w.Write([]byte(answer))
	}
}

func clientOf(r *http.Request) string {
	host, _, _ := net.SplitHostPort(r.RemoteAddr)
	return host
}

func cookieOf(r *http.Request) string {
	cookie, err := r.Cookie(welcomeCookie)
	if err != nil {
		return ""
	}
	return cookie.Value
}

// deviceOf is what to call a device, from its browser.
func deviceOf(r *http.Request) string {
	agent := r.UserAgent()
	for _, known := range [][2]string{{"iPhone", "iPhone"}, {"iPad", "iPad"}, {"Android", "Android device"},
		{"CrOS", "Chromebook"}, {"Windows", "Windows computer"}, {"Macintosh", "Mac"}, {"Linux", "Linux computer"}} {
		if strings.Contains(agent, known[0]) {
			return known[1]
		}
	}
	return "Device"
}

type welcomeData struct {
	fieldctl.AccessVisit
	Problem, Username   string
	LocalName, Name     string
	KeyName, KeyContent string
}

func (page *welcome) render(w http.ResponseWriter, r *http.Request, status int, data welcomeData) {
	data.AccessVisit = page.access.Visit(clientOf(r), cookieOf(r))
	data.LocalName, data.Name = fieldctl.FieldLocalName, fieldctl.FieldName
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	if err := welcomeTemplate.Execute(w, data); err != nil {
		log.Printf("Could not write the sign-in page: %v", err)
	}
}

func (page *welcome) show(w http.ResponseWriter, r *http.Request) {
	page.render(w, r, http.StatusOK, welcomeData{})
}

func (page *welcome) signIn(w http.ResponseWriter, r *http.Request) {
	username := strings.TrimSpace(r.PostFormValue("username"))
	cookie, err := page.access.SignIn(r.Context(), clientOf(r), deviceOf(r), username, r.PostFormValue("password"))
	if err != nil {
		status := http.StatusForbidden
		if errors.Is(err, fieldctl.ErrTooManySignIns) {
			status = http.StatusTooManyRequests
		}
		page.render(w, r, status, welcomeData{Problem: sentence(err), Username: username})
		return
	}
	http.SetCookie(w, &http.Cookie{Name: welcomeCookie, Value: cookie, Path: "/", HttpOnly: true,
		SameSite: http.SameSiteStrictMode})
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func (page *welcome) wifi(w http.ResponseWriter, r *http.Request) {
	if err := page.access.JustWifi(clientOf(r), deviceOf(r)); err != nil {
		page.render(w, r, http.StatusForbidden, welcomeData{Problem: sentence(err)})
		return
	}
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func (page *welcome) signOut(w http.ResponseWriter, r *http.Request) {
	if err := page.access.SignOut(clientOf(r), cookieOf(r)); err != nil {
		page.render(w, r, http.StatusForbidden, welcomeData{Problem: sentence(err)})
		return
	}
	http.SetCookie(w, &http.Cookie{Name: welcomeCookie, Path: "/", MaxAge: -1, HttpOnly: true})
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

// galaxia opens Galaxia's pages, signed in when this browser is.
func (page *welcome) galaxia(w http.ResponseWriter, r *http.Request) {
	path, err := page.access.GalaxiaLink(r.Context(), clientOf(r), cookieOf(r))
	if err != nil {
		page.render(w, r, http.StatusBadGateway, welcomeData{Problem: sentence(err)})
		return
	}
	host := r.Host
	if name, _, err := net.SplitHostPort(host); err == nil {
		host = name
	}
	port := "8080"
	if address, err := url.Parse(page.profile.Fms.Url); err == nil && address.Port() != "" {
		port = address.Port()
	}
	http.Redirect(w, r, "http://"+net.JoinHostPort(host, port)+path, http.StatusSeeOther)
}

// robotKey makes a robot key: as a file, or on the page as a QR code for another device.
func (page *welcome) robotKey(w http.ResponseWriter, r *http.Request) {
	name, content, err := page.access.RobotKey(clientOf(r), cookieOf(r), deviceOf(r))
	if err != nil {
		page.render(w, r, http.StatusForbidden, welcomeData{Problem: sentence(err)})
		return
	}
	if r.PostFormValue("as") == "code" {
		page.render(w, r, http.StatusOK, welcomeData{KeyName: name, KeyContent: content})
		return
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": name}))
	_, _ = w.Write([]byte(content))
}

func sentence(err error) string {
	text := strings.TrimSuffix(err.Error(), ".")
	return strings.ToUpper(text[:1]) + text[1:] + "."
}

// accessHandler is the Access tab: what it asks to change, and how things are.
func (s *server) accessHandler(w http.ResponseWriter, r *http.Request) {
	var request fieldctl.AccessRequest
	if r.Method == http.MethodPost {
		if err := readJson(r, &request); err != nil || request.Action == "" {
			writeError(w, http.StatusBadRequest, "the request does not read")
			return
		}
	}
	view, err := s.controller.Access.Change(r.Context(), request)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJson(w, http.StatusOK, view)
}
