// The notices of the evening (package notices), each to those it is for: the bell on the FMS's pages, and the phone. What
// makes them is in notice_sources.go. Nothing here changes anything at the field, and nothing is sent outside it.

package web

import (
	"github.com/DavidMasin/galaxia-fms/model"
	"github.com/DavidMasin/galaxia-fms/notices"
	"github.com/DavidMasin/galaxia-fms/websocket"
	"io"
	"log"
	"net/http"
	"slices"
	"time"
)

// Over a connection that stays open only the newest go out, each time one changes.
const liveNotices = 50

type apiNotice struct {
	Id     int64         `json:"id"`
	Key    string        `json:"key"`
	Kind   notices.Kind  `json:"kind"`
	Level  notices.Level `json:"level"`
	Title  string        `json:"title"`
	Text   string        `json:"text"`
	Page   string        `json:"page"`
	At     time.Time     `json:"at"`
	OverAt *time.Time    `json:"overAt"`
	Count  int           `json:"count"`
}

type apiNotices struct {
	Now time.Time `json:"now"`
	// The newest one that this account has looked at, on whichever screen. 0 for whoever has no account.
	Seen    int64       `json:"seen"`
	Notices []apiNotice `json:"notices"` // Newest first.
}

func (web *Web) addNoticeRoutes(mux *routeMux) {
	mux.HandleFunc("GET /api/v1/notices", web.apiNoticesHandler)
	// Without the arena's lock around it only so that looking at the list is no line in the activity log.
	mux.HandleUnlocked("POST /api/v1/notices/seen", web.apiNoticesSeenHandler)
	mux.HandleFunc("GET /api/v1/notices/ws", web.noticesWebsocketHandler)
	mux.HandleFunc("GET /api/v1/notices/phone", web.apiPhoneHandler)
	mux.HandleFunc("POST /api/v1/notices/phone", web.apiPhoneSetHandler)
	mux.HandleFunc("DELETE /api/v1/notices/phone", web.apiPhoneRemoveHandler)
	mux.HandleFunc("POST /api/v1/notices/phone/key", web.apiPhoneKeyHandler)
	mux.HandleFunc("GET /setup/phone_notices", web.phoneNoticesPageHandler)
	mux.HandleFunc("GET /api/v1/setup/phone_notices", web.apiPhoneSetupHandler)
	mux.HandleFunc("POST /api/v1/setup/phone_notices/wifi", web.apiPhoneWifiHandler)
	mux.HandleFunc("POST /api/v1/setup/phone_notices/key", web.apiPhoneAppleKeyHandler)
	mux.HandleFunc("DELETE /api/v1/setup/phone_notices/key", web.apiPhoneAppleKeyRemoveHandler)
	mux.HandleUnlocked("POST /api/v1/setup/phone_notices/try", web.apiPhoneTryHandler)
}

// noticesFor has the notices that a request's sender may see. The arena's lock is held.
func (web *Web) noticesFor(r *http.Request, most int) apiNotices {
	who := web.requestIdentity(r)
	answer := apiNotices{Now: time.Now(), Seen: web.arena.Notices.Seen(noticeReader(who)), Notices: []apiNotice{}}
	for _, notice := range web.arena.Notices.List() {
		if len(answer.Notices) == most {
			break
		}
		if web.maySeeNotice(r, who, &notice) {
			answer.Notices = append(answer.Notices, apiNotice{
				Id: notice.Id, Key: notice.Key, Kind: notice.Kind, Level: notice.Level, Title: notice.Title,
				Text: notice.Text, Page: notice.Page, At: notice.At, OverAt: notice.OverAt, Count: notice.Count,
			})
		}
	}
	return answer
}

// maySeeNotice says whether a notice is for somebody. Without a request, who is a phone that is not asking just now.
func (web *Web) maySeeNotice(r *http.Request, who *identity, notice *notices.Notice) bool {
	if who != nil && who.user != nil && slices.Contains(notice.Users, who.user.Username) {
		return true
	}
	if notice.Kind == notices.Computer {
		// As the list of those computers, it is not for a team, a program or a computer known by its address.
		return web.mayGive(r, who)
	}
	if notice.Team != 0 && who != nil && who.Role == model.RoleTeam && who.team() != notice.Team {
		return false
	}
	if r == nil {
		return who != nil && who.can(notice.For...)
	}
	return len(notice.For) > 0 && web.identityMay(r, who, notice.For...)
}

// noticeReader is the name under which it is remembered what somebody has seen, or "" for whoever is not signed in.
func noticeReader(who *identity) string {
	if who == nil || who.session == nil {
		return ""
	}
	return who.session.Username
}

func (web *Web) apiNoticesHandler(w http.ResponseWriter, r *http.Request) {
	if web.userMay(w, r, model.PermView) {
		writeJson(w, http.StatusOK, web.noticesFor(r, -1))
	}
}

// apiNoticesSeenHandler remembers {"id": 1767024000000}, the newest notice somebody has looked at.
func (web *Web) apiNoticesSeenHandler(w http.ResponseWriter, r *http.Request) {
	var request struct {
		Id int64 `json:"id"`
	}
	web.lockedPart(w, func(w http.ResponseWriter) bool {
		if !web.userMay(w, r, model.PermView) || !readApiJson(w, r, &request) {
			return false
		}
		reader := noticeReader(web.requestIdentity(r))
		web.arena.Notices.SetSeen(reader, request.Id)
		writeJson(w, http.StatusOK, map[string]int64{"seen": web.arena.Notices.Seen(reader)})
		return true
	})
}

func (web *Web) noticesWebsocketHandler(w http.ResponseWriter, r *http.Request) {
	if !web.userMay(w, r, model.PermView) {
		return
	}
	ws, err := websocket.NewWebsocket(w, r)
	if err != nil {
		log.Printf("The websocket of the notices could not be opened: %v", err)
		return
	}
	defer closeWebsocket(ws)
	phone := web.phoneOf(r)
	done := make(chan struct{})
	defer close(done)
	go ws.HandleNotifiers() // Only what shows both ends that the other is there.
	go web.sendNotices(ws, r, done)
	for {
		messageType, data, err := ws.Read()
		if messageType == "told" {
			web.phones.told(phone, data)
		}
		if err != nil {
			if err != io.EOF {
				log.Println(err)
			}
			return
		}
	}
}

// sendNotices sends somebody the newest notices they may see, at once and whenever that changes, until done closes.
//
// A sign-in that ended while the connection was open closes it: the phone's listening part must not go on as nobody.
func (web *Web) sendNotices(ws *websocket.Websocket, r *http.Request, done <-chan struct{}) {
	changes, stop := web.arena.Notices.Watch()
	defer stop()
	for {
		ended := false
		web.withArena(ws, func() {
			if _, withToken := bearerToken(r); withToken && web.requestIdentity(r) == nil {
				ended = true
				return
			}
			_ = ws.Write("notices", web.noticesFor(r, liveNotices))
		})
		if ended {
			closeWebsocket(ws)
			return
		}
		select {
		case <-done:
			return
		case <-changes:
		}
	}
}
