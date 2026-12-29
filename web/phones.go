// Telling phones whose app is not open, in two ways that each work without the other:
//   - A part of the app listens to the field's computer itself while the phone is on the field's Wi-Fi, also when locked.
//     It has a token that is good for nothing else.
//   - Through Apple (package push), once somebody put a key in on the field's computer. Apple gets the phone's push token
//     and one fixed line, and only if the phone did not hear of it from the field itself.
//
// docs/notices.md says what leaves the field and what does not.

package web

import (
	"context"
	"errors"
	"github.com/DavidMasin/galaxia-fms/model"
	"github.com/DavidMasin/galaxia-fms/notices"
	"github.com/DavidMasin/galaxia-fms/push"
	"log"
	"net/http"
	"strings"
	"sync"
	"time"
)

const (
	tellPhonesEvery = 2 * time.Second
	// How long a phone gets to hear of a notice from the field itself before Apple is asked.
	hearItselfFor = 8 * time.Second
	// The app on a screen says something several times a second.
	appOpenFor = 5 * time.Second
	// The line is always the same, so several notices at once are one message.
	phonePause = time.Minute
	// Without internet it is tried again after this, and what is older than that is not told any more.
	appleRetryAfter = 30 * time.Second
	phoneNewsFor    = 10 * time.Minute
)

// phoneState is what is known of the phones while Galaxia runs, by the id of the app's sign-in there.
type phoneState struct {
	mutex sync.Mutex
	// The newest notice that a phone itself, or Apple, was told.
	upTo   map[int]int64
	openAt map[int]time.Time
	sentAt map[int]time.Time
}

func (phones *phoneState) told(phone int, data any) {
	message, _ := data.(map[string]any)
	id, _ := message["id"].(float64)
	if phone != 0 && id > 0 && id < 1<<53 {
		phones.tell(phone, int64(id))
	}
}

func (phones *phoneState) tell(phone int, id int64) {
	phones.mutex.Lock()
	defer phones.mutex.Unlock()
	if phones.upTo == nil {
		phones.upTo = map[int]int64{}
	}
	phones.upTo[phone] = max(phones.upTo[phone], id)
}

// open says that the app is on the phone's screen now.
func (phones *phoneState) open(phone int) {
	phones.mutex.Lock()
	defer phones.mutex.Unlock()
	if phones.openAt == nil {
		phones.openAt = map[int]time.Time{}
	}
	if phone != 0 {
		phones.openAt[phone] = time.Now()
	}
}

// phoneOf is the id of the app's sign-in on the phone that asks, or 0. The arena's lock is held.
func (web *Web) phoneOf(r *http.Request) int {
	who := web.requestIdentity(r)
	if who == nil || who.session == nil || !who.session.App {
		return 0
	}
	if who.session.NoticesOnly {
		return who.session.Parent
	}
	return who.session.Id
}

// mayListenOnly says whether a token that is only for hearing notices is used for that, and its phone is still signed in.
func (web *Web) mayListenOnly(r *http.Request, session *model.UserSession) bool {
	if r.Method != http.MethodGet || r.URL.Path != "/api/v1/notices/ws" {
		return false
	}
	parent, err := web.arena.Database.GetUserSessionById(session.Parent)
	return err == nil && parent != nil && parent.App && !parent.Expired(time.Now())
}

// phoneSession is the app's sign-in on the phone that asks. Anybody else gets an answer that says no.
func (web *Web) phoneSession(w http.ResponseWriter, r *http.Request) *model.UserSession {
	w.Header().Set("Cache-Control", "no-store")
	if !web.userMay(w, r, model.PermView) {
		return nil
	}
	who := web.requestIdentity(r)
	if who == nil || who.session == nil || !who.session.App || who.session.Parent != 0 {
		writeJsonError(w, http.StatusForbidden, "only the app on a phone can ask for this")
		return nil
	}
	return who.session
}

type apiPhone struct {
	// Whether this field tells phones through Apple.
	Apple bool `json:"apple"`
	// The Wi-Fi networks on which a phone can listen to the field's computer itself.
	Wifi []string `json:"wifi"`
	// Whether this phone has a token for that.
	Listens bool `json:"listens"`
}

func (web *Web) writePhone(w http.ResponseWriter, session *model.UserSession) {
	state := web.arena.Phones.State()
	answer := apiPhone{Apple: state.HasKey, Wifi: append([]string{}, state.Wifi...)}
	sessions, err := web.arena.Database.GetAllUserSessions()
	if err != nil {
		writeJsonError(w, http.StatusInternalServerError, err.Error())
		return
	}
	for _, other := range sessions {
		answer.Listens = answer.Listens || other.NoticesOnly && other.Parent == session.Id
	}
	writeJson(w, http.StatusOK, answer)
}

func (web *Web) apiPhoneHandler(w http.ResponseWriter, r *http.Request) {
	if session := web.phoneSession(w, r); session != nil {
		web.writePhone(w, session)
	}
}

// apiPhoneSetHandler keeps the phone's push token, {"token": "00fc..."}, for as long as the app is signed in there. A field
// that sends nothing to Apple does not keep it.
func (web *Web) apiPhoneSetHandler(w http.ResponseWriter, r *http.Request) {
	var request struct {
		Token string `json:"token"`
	}
	session := web.phoneSession(w, r)
	if session == nil || !readApiJson(w, r, &request) {
		return
	}
	token := strings.ToLower(request.Token)
	if !push.IsToken(token) {
		writeJsonError(w, http.StatusBadRequest, "this is no push token")
		return
	}
	if web.arena.Phones.State().HasKey {
		// Somebody else may have been signed in on this phone before.
		if err := web.forgetPushTokens(func(other *model.UserSession) bool {
			return other.PushToken == token && other.Id != session.Id
		}); err != nil {
			writeJsonError(w, http.StatusInternalServerError, err.Error())
			return
		}
		if session.PushToken != token {
			session.PushToken = token
			if err := web.arena.Database.UpdateUserSession(session); err != nil {
				writeJsonError(w, http.StatusInternalServerError, err.Error())
				return
			}
		}
	}
	web.writePhone(w, session)
}

// apiPhoneRemoveHandler ends both ways for the phone that asks.
func (web *Web) apiPhoneRemoveHandler(w http.ResponseWriter, r *http.Request) {
	session := web.phoneSession(w, r)
	if session == nil {
		return
	}
	err := web.forgetPushTokens(func(other *model.UserSession) bool { return other.Id == session.Id })
	if err == nil {
		err = web.stopListening(session.Id)
	}
	if err != nil {
		writeJsonError(w, http.StatusInternalServerError, err.Error())
		return
	}
	web.writePhone(w, session)
}

// apiPhoneKeyHandler gives the listening part of the app its own token, in place of the one it had.
func (web *Web) apiPhoneKeyHandler(w http.ResponseWriter, r *http.Request) {
	session := web.phoneSession(w, r)
	if session == nil {
		return
	}
	token := ""
	err := web.stopListening(session.Id)
	if err == nil {
		token, err = web.arena.Database.NewUserSession(&model.UserSession{
			Username: session.Username, Device: session.Device, App: true, Parent: session.Id, NoticesOnly: true,
			Address: web.requestAddress(r),
		})
	}
	if err != nil {
		writeJsonError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJson(w, http.StatusOK, map[string]string{"token": token})
}

func (web *Web) stopListening(phone int) error {
	sessions, err := web.arena.Database.GetAllUserSessions()
	if err != nil {
		return err
	}
	for _, session := range sessions {
		if session.NoticesOnly && session.Parent == phone {
			if err = web.arena.Database.DeleteUserSession(session.Id); err != nil {
				return err
			}
		}
	}
	return nil
}

func (web *Web) forgetPushTokens(which func(session *model.UserSession) bool) error {
	sessions, err := web.arena.Database.GetAllUserSessions()
	if err != nil {
		return err
	}
	for _, session := range sessions {
		if session.PushToken != "" && which(&session) {
			session.PushToken = ""
			if err = web.arena.Database.UpdateUserSession(&session); err != nil {
				return err
			}
		}
	}
	return nil
}

// tellPhones has Apple tell phones of what is new, until the context ends. It runs without the arena's lock.
func (web *Web) tellPhones(ctx context.Context) {
	// What was told before Galaxia started is not told again.
	var from int64
	if list := web.arena.Notices.List(); len(list) > 0 {
		from = list[0].Id
	}
	ticker := time.NewTicker(tellPhonesEvery)
	defer ticker.Stop()
	var retryAt time.Time
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-ticker.C:
			if now.Before(retryAt) || !web.arena.Phones.State().HasKey {
				continue
			}
			if web.tellPhonesOnce(ctx, from, now) != nil {
				retryAt = now.Add(appleRetryAfter)
			}
		}
	}
}

// phoneToTell is a phone for which there is something new, up to the notice with this id.
type phoneToTell struct {
	id    int
	token string
	upTo  int64
}

func (web *Web) tellPhonesOnce(ctx context.Context, from int64, now time.Time) error {
	for _, phone := range web.phonesToTell(from, now) {
		sending, cancel := context.WithTimeout(ctx, 15*time.Second)
		err := web.arena.Phones.Send(sending, phone.token)
		cancel()
		switch {
		case errors.Is(err, push.ErrGone):
			web.arena.Do(func() {
				err = web.forgetPushTokens(func(session *model.UserSession) bool { return session.PushToken == phone.token })
			})
			if err != nil {
				log.Printf("A phone's push token cannot be forgotten: %v", err)
			}
		case err != nil:
			// The next one would fare the same.
			return err
		default:
			web.phones.tell(phone.id, phone.upTo)
			web.phones.mutex.Lock()
			if web.phones.sentAt == nil {
				web.phones.sentAt = map[int]time.Time{}
			}
			web.phones.sentAt[phone.id] = now
			web.phones.mutex.Unlock()
		}
	}
	return nil
}

func (web *Web) phonesToTell(from int64, now time.Time) []phoneToTell {
	var fresh []notices.Notice
	for _, notice := range web.arena.Notices.List() {
		age := now.Sub(notice.At)
		if notice.Id > from && notice.OverAt == nil && notice.Level != notices.Info && age >= hearItselfFor && age < phoneNewsFor {
			fresh = append(fresh, notice)
		}
	}
	if len(fresh) == 0 {
		return nil
	}
	var phones []phoneToTell
	web.arena.Do(func() {
		sessions, err := web.arena.Database.GetAllUserSessions()
		if err != nil {
			log.Printf("The phones to tell cannot be read: %v", err)
			return
		}
		for _, session := range sessions {
			if session.PushToken == "" {
				continue
			}
			who := web.identityOf(&session)
			if who == nil {
				continue
			}
			knows, busy := web.phones.knows(session.Id, now)
			if busy {
				continue
			}
			knows = max(knows, web.arena.Notices.Seen(session.Username))
			for _, notice := range fresh { // Newest first.
				if notice.Id > knows && web.maySeeNotice(nil, who, &notice) {
					phones = append(phones, phoneToTell{session.Id, session.PushToken, notice.Id})
					break
				}
			}
		}
	})
	return phones
}

// knows is the newest notice a phone was told, and whether it needs no message now: its app is open, or it just got one.
func (phones *phoneState) knows(phone int, now time.Time) (int64, bool) {
	phones.mutex.Lock()
	defer phones.mutex.Unlock()
	return phones.upTo[phone], now.Sub(phones.openAt[phone]) < appOpenFor || now.Sub(phones.sentAt[phone]) < phonePause
}
