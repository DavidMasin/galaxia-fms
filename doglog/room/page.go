package room

import (
	"cmp"
	"context"
	"encoding/json"
	"github.com/DavidMasin/galaxia-fms/doglog"
	"log"
	"math"
	"net"
	"net/http"
	"slices"
	"sync"
	"time"
)

// What Cloudflare asks for R2's standard storage, from https://developers.cloudflare.com/r2/pricing/ as it was on
// priceRead. Requests stay far below what is free: an evening makes some hundreds, and a million a month are.
const (
	freeGB    = 10
	pricePer  = 0.0185 // US dollars for a GB and month from 1 January 2027; it was 0.015.
	priceRead = "29 December 2026"
	pricePage = "https://developers.cloudflare.com/r2/pricing/"
)

const (
	// An evening goes on after midnight.
	dayBegins = 5 * time.Hour
	// So many evenings say how much one takes.
	evenings = 5
	// Until there was one: three cameras that each filmed 45 minutes.
	usualSeconds = 3 * 45 * 60
	// So much film has to be sent before its real size says more than the most it can be.
	enoughSeconds = 10 * 60
	// Asking the storage what is in it is not free of charge.
	askAgain = 20 * time.Second
	mostHere = 30
)

// Page answers what the DogLog page asks about the room in the cloud, on this computer only:
//
//	GET  /doglog/room.json   how full it is, for how long, what it costs, and what is only on this computer
//	POST /doglog/room        what to send, how large, and how much room there is
//	POST /doglog/room/blur   send again what is in the cloud with less blur than is chosen now
type Page struct {
	Room *Room
	// Load and Save are the part of the settings file that is about this. Kinds is nil when nobody chose them.
	Load func() (settings Settings, kinds []string, err error)
	Save func(settings Settings, kinds []string) error
	// Budget is nil while no storage is connected.
	Budget     func() *Budget
	Recordings func() []doglog.Recording // All that are on this computer.
	// State is what the queue says of a recording: off, waiting, copying, registered or problem, and why.
	State func(id string) (state, problem string)
	// Blur is the version of the blur that is chosen now for a camera; empty for none. Nil: nothing is ever blurred.
	Blur func(camera string) string
	// Again sends a recording's films again, made anew.
	Again  func(id string) error
	Priced func() bool // The storage is Cloudflare's, whose price is known here.

	mutex sync.Mutex
	asked time.Time
	last  state
	err   error
}

type answer struct {
	Size      string   `json:"size"`
	BudgetGB  int      `json:"budget_gb"`
	OnlyKept  bool     `json:"only_kept"`
	Kinds     []string `json:"kinds"`
	Connected bool     `json:"connected"`
	Problem   string   `json:"problem,omitempty"`

	Limit      int64 `json:"limit"`
	Used       int64 `json:"used"`
	Kept       int64 `json:"kept"`
	Logs       int64 `json:"logs"`       // Of Galaxia, beside the films.
	Other      int64 `json:"other"`      // Not from Galaxia.
	Recordings int   `json:"recordings"` // With films in the cloud.
	OnlyThere  int   `json:"only_there"` // Of those, whose films this computer does not have any more.
	// Of those, how many have not the blur that is chosen now; and how many of them cannot be sent again from here.
	OldBlur     int `json:"old_blur"`
	OldBlurLost int `json:"old_blur_lost"`

	EveningBytes int64 `json:"evening_bytes"`
	Measured     bool  `json:"measured"` // From evenings here, and not from a usual one.
	Fit          int   `json:"fit"`      // So many evenings have room at one time, beside what never leaves.

	Price *price `json:"price,omitempty"`
	Here  []here `json:"here"`
	More  int    `json:"more"` // So many more than those in Here.
}

type price struct {
	Now  float64 `json:"now"`  // Dollars a month for what is there.
	Full float64 `json:"full"` // And when it is as full as it may get.
	Free int     `json:"free_gb"`
	Per  float64 `json:"per_gb"`
	Read string  `json:"read"`
	Page string  `json:"page"`
}

// here is a recording whose films are only on this computer.
type here struct {
	ID      string    `json:"id"`
	Title   string    `json:"title"`
	Started time.Time `json:"started"`
	Why     string    `json:"why"`
}

// monthly is what so much costs for a month. Every GB that was begun counts as a whole one.
func monthly(bytes int64) float64 {
	return max(0, math.Ceil(float64(bytes)/GB)-freeGB) * pricePer
}

func (page *Page) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	// A page of another site can point its own name at this computer, so the name counts as well as the address.
	if !local(r.RemoteAddr) || !local(r.Host) {
		reply(w, http.StatusForbidden, map[string]string{"error": "this is only for the computer that has the recordings"})
		return
	}
	switch r.Method {
	case http.MethodGet, http.MethodHead:
		reply(w, http.StatusOK, page.tell(r.Context()))
	case http.MethodPost:
		// A browser asks first before another site's page may send this type, and nobody here agrees.
		if r.Header.Get("Content-Type") != "application/json" {
			reply(w, http.StatusUnsupportedMediaType, map[string]string{"error": "send application/json"})
			return
		}
		if r.URL.Path == "/doglog/room/blur" {
			page.blurAgain(w)
			return
		}
		page.change(w, r)
	default:
		w.Header().Set("Allow", "GET, POST")
		reply(w, http.StatusMethodNotAllowed, map[string]string{"error": "only GET and POST"})
	}
}

func local(address string) bool {
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		host = address
	}
	return host == "localhost" || net.ParseIP(host).IsLoopback()
}

func reply(w http.ResponseWriter, code int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(value)
}

// look is what is in the storage, not asked for more often than needed.
func (page *Page) look(ctx context.Context, budget *Budget) (state, error) {
	page.mutex.Lock()
	defer page.mutex.Unlock()
	if time.Since(page.asked) > askAgain {
		page.last, page.err = budget.look(ctx)
		page.asked = time.Now()
	}
	return page.last, page.err
}

func (page *Page) forget() {
	page.mutex.Lock()
	page.asked = time.Time{}
	page.mutex.Unlock()
}

func (page *Page) tell(ctx context.Context) answer {
	settings, kinds, err := page.Load()
	told := answer{Here: []here{}}
	if err != nil {
		settings, told.Problem = Defaults(), err.Error()
	}
	if kinds == nil {
		kinds = DefaultKinds
	}
	told.Size, told.BudgetGB, told.OnlyKept, told.Kinds = settings.Size, settings.BudgetGB, settings.OnlyKept, kinds
	told.Limit = settings.Limit()
	recordings := page.Recordings()

	rate, inCloud := 0.0, map[string]bool(nil)
	if budget := page.Budget(); budget != nil {
		told.Connected = true
		now, err := page.look(ctx, budget)
		if err != nil {
			told.Problem = cmp.Or(told.Problem, "The storage could not be asked how full it is: "+err.Error())
		}
		told.Used, told.Kept, told.Logs, told.Other = now.used, now.kept(), now.logs(), now.other
		inCloud = map[string]bool{}
		seconds, bytes := 0.0, int64(0)
		for _, sent := range now.sent {
			if sent.Bytes <= 0 {
				continue
			}
			told.Recordings++
			inCloud[sent.ID] = true
			if !sent.OnPC {
				told.OnlyThere++
			}
			if page.oldBlur(sent) {
				told.OldBlur++
				if !sent.OnPC {
					told.OldBlurLost++
				}
			}
			seconds, bytes = seconds+sent.FilmSeconds, bytes+sent.Bytes
		}
		if seconds >= enoughSeconds {
			rate = float64(bytes) / seconds
		}
		if page.Priced != nil && page.Priced() {
			told.Price = &price{Now: monthly(told.Used), Full: monthly(max(told.Limit, told.Used)), Free: freeGB,
				Per: pricePer, Read: priceRead, Page: pricePage}
		}
	}
	told.EveningBytes, told.Measured = page.evening(recordings, settings, kinds, rate)
	if told.EveningBytes > 0 {
		told.Fit = int(max(0, told.Limit-told.Kept-told.Logs-told.Other) / told.EveningBytes)
	}
	if told.Connected {
		told.Here, told.More = page.onlyHere(recordings, settings, kinds, inCloud)
	}
	return told
}

// oldBlur says whether a recording lies in the cloud without the blur that somebody has chosen since. Less than what was
// chosen then is no reason to send it again.
func (page *Page) oldBlur(sent Sent) bool {
	return page.Blur != nil && slices.ContainsFunc(sent.Films, func(film SentFilm) bool {
		blur := page.Blur(film.Camera)
		return blur != "" && blur != film.Blur
	})
}

func (page *Page) blurAgain(w http.ResponseWriter) {
	budget := page.Budget()
	if budget == nil || page.Again == nil {
		reply(w, http.StatusConflict, map[string]string{"error": "no storage is connected"})
		return
	}
	count := 0
	for _, sent := range budget.Sent() {
		if !sent.OnPC || !page.oldBlur(sent) {
			continue
		}
		if err := page.Again(sent.ID); err != nil {
			reply(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		count++
	}
	reply(w, http.StatusOK, map[string]int{"again": count})
}

// evening is what an evening takes in the cloud: the average of the last ones with these choices. Rate is what a second of
// film took until now, 0 when too little was sent to say.
func (page *Page) evening(
	recordings []doglog.Recording, settings Settings, kinds []string, rate float64,
) (bytes int64, measured bool) {
	days := map[string]int64{}
	for _, recording := range recordings {
		plan := page.Room.Plan(recording, settings, kinds)
		for _, film := range plan.Films {
			days[recording.Started.Local().Add(-dayBegins).Format(time.DateOnly)] += film.About
		}
	}
	if len(days) == 0 {
		// The cameras send some 4.1 million bits a second.
		usual := doglog.Film{Seconds: usualSeconds, Bytes: usualSeconds * 4_100_000 / 8}
		return about(usual, settings.Size), false
	}
	names := make([]string, 0, len(days))
	for name := range days {
		names = append(names, name)
	}
	slices.Sort(names)
	names = names[max(0, len(names)-evenings):]
	for _, name := range names {
		bytes += days[name]
	}
	bytes /= int64(len(names))
	// What was guessed is the most a smaller film can take. A field where little moves takes less, as was seen.
	if quality, smaller := qualities[settings.Size]; smaller && rate > 0 {
		bytes = int64(float64(bytes) * min(1, rate*8/float64(quality.mostBits)))
	}
	return bytes, true
}

func (page *Page) onlyHere(
	recordings []doglog.Recording, settings Settings, kinds []string, inCloud map[string]bool,
) (list []here, more int) {
	list = []here{}
	recordings = slices.Clone(recordings)
	slices.SortStableFunc(recordings, func(a, b doglog.Recording) int { return b.Started.Compare(a.Started) })
	for _, recording := range recordings {
		if len(recording.Films) == 0 || inCloud[recording.ID] {
			continue
		}
		state, problem := page.State(recording.ID)
		if len(list) == mostHere {
			more++
			continue
		}
		why := problem
		if why == "" {
			switch plan := page.Room.Plan(recording, settings, kinds); {
			case state == "waiting", state == "copying":
				why = "It is on its way to DogLog."
			case !plan.Goes:
				why = plan.Why
			case state == "registered":
				why = "Only its log is in DogLog."
			default:
				why = "It was recorded before DogLog was turned on."
			}
		}
		list = append(list, here{recording.ID, recording.Title, recording.Started, why})
	}
	return list, more
}

// change takes a new choice. One that makes recordings leave the cloud says so first, and is done when it comes again
// with sure.
func (page *Page) change(w http.ResponseWriter, r *http.Request) {
	refuse := func(code int, text string) { reply(w, code, map[string]string{"error": text}) }
	var request struct {
		Size     *string  `json:"size"`
		BudgetGB *int     `json:"budget_gb"`
		OnlyKept *bool    `json:"only_kept"`
		Kinds    []string `json:"kinds"`
		Sure     bool     `json:"sure"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&request); err != nil {
		refuse(http.StatusBadRequest, "the request could not be read")
		return
	}
	settings, kinds, err := page.Load()
	if err != nil {
		settings, kinds = Defaults(), nil
	}
	if request.Size != nil {
		settings.Size = *request.Size
	}
	if request.BudgetGB != nil {
		settings.BudgetGB = *request.BudgetGB
	}
	if request.OnlyKept != nil {
		settings.OnlyKept = *request.OnlyKept
	}
	if request.Kinds != nil {
		for _, kind := range request.Kinds {
			if notChosen[kind] == "" {
				refuse(http.StatusBadRequest, "there is no such kind of recording")
				return
			}
		}
		kinds = request.Kinds
	}
	if err := settings.Check(); err != nil {
		refuse(http.StatusBadRequest, err.Error())
		return
	}
	budget := page.Budget()
	if budget != nil {
		page.forget()
		budget.Limit = settings.Limit()
		now, err := page.look(r.Context(), budget)
		if err != nil {
			refuse(http.StatusBadGateway, "The storage could not be asked how full it is, so nothing was changed: "+err.Error())
			return
		}
		if leaving, onlyThere := now.leaving(budget.Limit); leaving > 0 && !request.Sure {
			reply(w, http.StatusConflict, map[string]any{
				"error":   "Films would leave the cloud.",
				"leaving": leaving, "only_there": onlyThere,
			})
			return
		}
	}
	if err := page.Save(settings, kinds); err != nil {
		refuse(http.StatusInternalServerError, "This could not be saved: "+err.Error())
		return
	}
	if budget != nil {
		go func() { // It can take a while with many, and goes on when the page is closed.
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
			defer cancel()
			if _, err := budget.Trim(ctx); err != nil {
				log.Printf("Not all recordings that have to leave the cloud did: %v", err)
			}
			page.forget()
		}()
	}
	reply(w, http.StatusOK, map[string]bool{"ok": true})
}

// leaving is how many recordings have to go to come under a limit, and how many of them are nowhere else.
func (now state) leaving(limit int64) (count, onlyThere int) {
	over := now.used - limit
	for _, sent := range now.sent {
		if over > 0 && !sent.Kept && sent.Bytes > 0 {
			over -= sent.Bytes
			count++
			if !sent.OnPC {
				onlyThere++
			}
		}
	}
	return count, onlyThere
}
