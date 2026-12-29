// Package pretend is a DogLog Cloud that is not there. It answers as DogLog's OpenAPI file says, keeps runs and files in
// memory, and fails when it is told to.
//
// Where the file is silent it does what DogLog's public server code is seen to do: github.com/jonahsnider/doglog, commit
// 5ab1aaa of 2026-12-29, cloud/convex/http.ts and runs.ts. It is written anew from reading that, and the comments name
// the place. What is different from the real one, or a guess, is marked "Pretend:".
package pretend

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf16"

	"github.com/DavidMasin/galaxia-fms/doglog"
)

// Run and File are what the pretend Cloud keeps, in the words of the OpenAPI file.
type Run = map[string]any
type File = map[string]any

// Faults are what Fail takes.
var Faults = []string{"500-before", "500-after", "500-half", "timeout-before", "timeout-after", "429", "none"}

type Cloud struct {
	// Exists says whether a path is in the storage. Without it every file counts as there.
	Exists func(path string) bool
	// NewKey is told each new key, to write it into the storage.
	NewKey func(key string)
	// Hang is how long a timeout lasts. The connection is cut after it, without an answer.
	Hang time.Duration

	description *description

	mutex sync.Mutex
	state state
	key   string
	fault string
	times int
	asked map[string]int
}

type state struct {
	runs  map[string]Run // by ID
	files map[string]File
	last  int
}

func (s state) copy() state {
	c := state{runs: map[string]Run{}, files: map[string]File{}, last: s.last}
	for id, run := range s.runs {
		c.runs[id] = maps.Clone(run)
	}
	for id, file := range s.files {
		c.files[id] = maps.Clone(file)
	}
	return c
}

func New() *Cloud {
	d, err := readDescription(doglog.OpenAPI)
	if err != nil {
		panic(err) // the file is part of the program
	}
	return &Cloud{description: d, Hang: time.Minute, state: state{}.copy(), key: newKey(), asked: map[string]int{}}
}

func newKey() string { return "pretend-" + rand.Text() }

func (c *Cloud) Key() string {
	c.mutex.Lock()
	defer c.mutex.Unlock()
	return c.key
}

// ReplaceKey makes the old key worthless and gives NewKey another one, as when Studio writes a new key.
func (c *Cloud) ReplaceKey() string {
	c.mutex.Lock()
	c.key = newKey()
	key := c.key
	c.mutex.Unlock()
	if c.NewKey != nil {
		c.NewKey(key)
	}
	return key
}

// Revoke makes the key worthless, and nobody writes a new one.
func (c *Cloud) Revoke() {
	c.mutex.Lock()
	defer c.mutex.Unlock()
	c.key = ""
}

// Fail lets the next requests that change something fail in one of the ways of Faults. A 429 meets the lists too.
func (c *Cloud) Fail(kind string, times int) error {
	if !slices.Contains(Faults, kind) {
		return fmt.Errorf("the faults are %s", strings.Join(Faults, ", "))
	}
	c.mutex.Lock()
	defer c.mutex.Unlock()
	c.fault, c.times = kind, times
	if kind == "none" {
		c.times = 0
	}
	return nil
}

// Files gives the files in path order, those without a path first.
func (c *Cloud) Files() []File {
	c.mutex.Lock()
	defer c.mutex.Unlock()
	return c.files()
}

// Runs gives every run, also those without files, which GET /v1/runs does not show.
func (c *Cloud) Runs() []Run {
	c.mutex.Lock()
	defer c.mutex.Unlock()
	var runs []Run
	for _, id := range slices.Sorted(maps.Keys(c.state.runs)) {
		runs = append(runs, maps.Clone(c.state.runs[id]))
	}
	return runs
}

// Asked counts the requests by method and path, such as "POST /v1/changes".
func (c *Cloud) Asked() map[string]int {
	c.mutex.Lock()
	defer c.mutex.Unlock()
	return maps.Clone(c.asked)
}

// Forget empties the Cloud and keeps the key.
func (c *Cloud) Forget() {
	c.mutex.Lock()
	defer c.mutex.Unlock()
	c.state, c.asked, c.times = state{}.copy(), map[string]int{}, 0
}

func (c *Cloud) files() []File {
	var files []File
	for _, file := range c.state.files {
		file = maps.Clone(file)
		if path := text(file["path"]); path != "" && c.Exists != nil && !c.Exists(path) {
			// Pretend: really it is a member's Studio that lists the storage and tells Cloud, some time later.
			file["missing"] = true
		}
		files = append(files, file)
	}
	slices.SortFunc(files, func(a, b File) int { return strings.Compare(order(a), order(b)) })
	return files
}

// order puts files without a path, such as YouTube videos, before the others. (runs.ts, page)
func order(file File) string {
	if path := text(file["path"]); path != "" {
		return "1" + path
	}
	return "0" + text(file["id"])
}

func text(value any) string {
	s, _ := value.(string)
	return s
}

func (c *Cloud) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if strings.HasPrefix(r.URL.Path, "/pretend/") {
		c.control(w, r)
		return
	}
	known := r.Method == http.MethodGet && r.URL.Path == "/v1/runs" ||
		r.Method == http.MethodPost && r.URL.Path == "/v1/changes"
	c.mutex.Lock()
	c.asked[r.Method+" "+r.URL.Path]++
	key := c.key
	c.mutex.Unlock()
	if r.Method == http.MethodGet && r.URL.Path == "/v1/openapi.json" {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, doglog.OpenAPI)
		return
	}
	if !known {
		refuse(w, http.StatusNotFound, "NOT_FOUND", "There is no such address")
		return
	}
	given := []byte(strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "))
	if key == "" || subtle.ConstantTimeCompare(given, []byte(key)) != 1 {
		refuse(w, http.StatusUnauthorized, "E_UNAUTHORIZED", "Missing or wrong API key")
		return
	}
	if r.Method == http.MethodGet {
		c.list(w, r)
	} else {
		c.change(w, r)
	}
}

func (c *Cloud) nextFault(list bool) string {
	if c.times == 0 || list && c.fault != "429" {
		return ""
	}
	c.times--
	return c.fault
}

func (c *Cloud) list(w http.ResponseWriter, r *http.Request) {
	c.mutex.Lock()
	defer c.mutex.Unlock()
	if c.nextFault(true) != "" {
		tooMany(w)
		return
	}
	limit := 100
	if given := r.URL.Query().Get("limit"); given != "" {
		var err error
		if limit, err = strconv.Atoi(given); err != nil || limit < 1 || limit > 500 {
			refuse(w, http.StatusBadRequest, "E_VALIDATION", "limit: must be a whole number from 1 to 500")
			return
		}
	}
	after := ""
	if given := r.URL.Query().Get("cursor"); given != "" {
		raw, err := base64.RawURLEncoding.DecodeString(given)
		if err != nil || len(raw) == 0 {
			refuse(w, http.StatusBadRequest, "E_VALIDATION", "cursor: is invalid")
			return
		}
		after = string(raw)
	}
	files := []File{}
	runs := []Run{}
	named := map[string]bool{}
	var next any
	for _, file := range c.files() {
		if order(file) <= after {
			continue
		}
		if len(files) == limit {
			next = base64.RawURLEncoding.EncodeToString([]byte(order(files[len(files)-1])))
			break
		}
		files = append(files, file)
		if id := text(file["runId"]); id != "" && !named[id] {
			named[id] = true
			runs = append(runs, c.state.runs[id])
		}
	}
	reply(w, http.StatusOK, map[string]any{"runs": runs, "files": files, "nextCursor": next})
}

func (c *Cloud) change(w http.ResponseWriter, r *http.Request) {
	var body any
	raw, err := io.ReadAll(io.LimitReader(r.Body, 16<<20))
	if err != nil {
		return
	}
	if err := json.Unmarshal(raw, &body); err != nil {
		refuse(w, http.StatusBadRequest, "E_VALIDATION", "The body is not JSON")
		return
	}
	if !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
		refuse(w, http.StatusBadRequest, "E_VALIDATION", "Content-Type must be application/json")
		return
	}
	c.mutex.Lock()
	fault := c.nextFault(false)
	switch fault {
	case "429":
		c.mutex.Unlock()
		tooMany(w)
		return
	case "500-before", "timeout-before":
		c.mutex.Unlock()
		c.fail(w, r, fault)
		return
	}
	if message := c.description.check(c.description.changesBody(), body, ""); message != "" {
		c.mutex.Unlock()
		refuse(w, http.StatusBadRequest, "E_VALIDATION", message)
		return
	}
	changes := body.(map[string]any)["changes"].([]any)
	for i, one := range changes {
		if message := refs(one.(map[string]any)); message != "" {
			c.mutex.Unlock()
			refuse(w, http.StatusBadRequest, "E_VALIDATION", fmt.Sprintf("changes.%d.%s", i, message))
			return
		}
	}
	for _, one := range changes {
		if err := limits(one.(map[string]any)); err != nil {
			c.mutex.Unlock()
			refuse(w, http.StatusBadRequest, "E_VALIDATION", err.Error())
			return
		}
	}
	if fault == "500-half" {
		// Pretend: the real one takes a request as a whole or not at all. DogLog's page does not promise that.
		changes = changes[:len(changes)/2]
	}
	next := c.state.copy()
	left := map[string]bool{}
	for _, one := range changes {
		if err := next.apply(one.(map[string]any), left); err != nil {
			c.mutex.Unlock()
			refuse(w, http.StatusBadRequest, "E_VALIDATION", err.Error())
			return
		}
	}
	next.dropEmpty(left)
	c.state = next
	c.mutex.Unlock()
	if fault != "" {
		c.fail(w, r, fault)
		return
	}
	reply(w, http.StatusOK, map[string]any{"ok": true})
}

func (c *Cloud) fail(w http.ResponseWriter, r *http.Request, fault string) {
	if strings.HasPrefix(fault, "timeout") {
		select {
		case <-r.Context().Done():
		case <-time.After(c.Hang):
		}
		panic(http.ErrAbortHandler) // cuts the connection without an answer
	}
	refuse(w, http.StatusInternalServerError, "E_INTERNAL_ERROR", "Something went wrong")
}

func (s *state) id(prefix string) string {
	s.last++
	return fmt.Sprintf("%s_%06d", prefix, s.last)
}

// limits are what the server checks beyond the OpenAPI file. It checks every change before it applies the first, and
// does not say which one is wrong. (runs.ts, checkChange)
func limits(change map[string]any) error {
	bad := func(name string) error { return fmt.Errorf("Invalid %s.", name) }
	for _, name := range []string{"path", "from", "to"} {
		path, given := change[name].(string)
		if given && (length(path) > 1024 || slices.ContainsFunc(strings.Split(path, "/"), func(part string) bool {
			return part == "" || part == "." || part == ".."
		})) {
			return fmt.Errorf("Invalid path: %s", path)
		}
	}
	if change["type"] == "add" && change["path"] == nil &&
		(change["youtube"] == nil || change["kind"] != "video" || change["run"] == nil) {
		return errors.New("Without a path it must be a YouTube video in a run.")
	}
	if size, ok := change["size"].(float64); ok && size < 0 {
		return bad("size")
	}
	if badText(change["camera"]) {
		return bad("camera")
	}
	if link, given := change["youtube"].(string); given {
		u, err := url.Parse(link)
		if err != nil || u.Scheme != "https" && u.Scheme != "http" || length(link) > 1024 {
			return bad("YouTube link")
		}
	}
	run, _ := change["run"].(map[string]any)
	if badText(run["key"]) {
		return bad("run key")
	}
	details, _ := change["details"].(map[string]any)
	if start, given := details["start"].(string); given {
		if _, err := time.Parse(time.RFC3339, start); err != nil || len(start) > 40 {
			return bad("start")
		}
	}
	if duration, ok := details["duration"].(float64); ok && duration < 0 {
		return bad("duration")
	}
	if badText(details["event"]) {
		return bad("event")
	}
	if badText(details["match"]) {
		return bad("match")
	}
	if team, ok := details["team"].(float64); ok && team < 1 {
		return bad("team")
	}
	return nil
}

func badText(value any) bool {
	s, given := value.(string)
	return given && (strings.TrimSpace(s) == "" || length(s) > 200)
}

func length(s string) int { return len(utf16.Encode([]rune(s))) }

// refs checks that a run or a file is named in one way. (http.ts, runRef and fileRef)
func refs(change map[string]any) string {
	for name, other := range map[string]string{"run": "key", "file": "path"} {
		ref, ok := change[name].(map[string]any)
		if ok && (ref["id"] == nil) == (ref[other] == nil) {
			return fmt.Sprintf("%s: Give an id or a %s", name, other)
		}
	}
	return ""
}

var ids = regexp.MustCompile(`^(run|file)_\d{6,}$`)

// apply follows applyChanges in runs.ts: what names a file or a run that is not there does nothing and is no fault.
// left collects the runs that may have lost their last file.
func (s *state) apply(change map[string]any, left map[string]bool) error {
	switch change["type"] {
	case "add":
		runID, err := s.run(change["run"])
		if err != nil {
			return err
		}
		file := s.at(text(change["path"]))
		if file == nil {
			file = File{"id": s.id("file"), "kind": change["kind"]}
			take(file, change, "path")
			s.files[text(file["id"])] = file
		} else {
			delete(file, "size") // a size that is not given is forgotten
		}
		take(file, change, "size", "camera", "offset", "youtube")
		s.assign(file, runID, left)
		details, ok := change["details"].(map[string]any)
		if run := s.runs[text(file["runId"])]; ok && run != nil {
			maps.Copy(run, details)
		}
	case "update":
		file, err := s.file(change["file"])
		if err != nil {
			return err
		}
		if file != nil {
			take(file, change, "camera", "offset", "youtube")
		}
	case "details":
		runID, err := s.run(change["run"])
		if err != nil {
			return err
		}
		if runID != "" {
			maps.Copy(s.runs[runID], change["details"].(map[string]any))
		}
	case "move":
		from, to := text(change["from"]), text(change["to"])
		file := s.at(from)
		if file == nil || from == to {
			return nil
		}
		if replaced := s.at(to); replaced != nil {
			s.remove(replaced, left)
		}
		runID, err := s.run(change["run"])
		if err != nil {
			return err
		}
		file["path"] = to
		s.assign(file, runID, left)
	case "assign":
		file, err := s.file(change["file"])
		if err != nil || file == nil {
			return err
		}
		runID, err := s.run(change["run"])
		if err != nil {
			return err
		}
		s.assign(file, runID, left)
	case "remove":
		file, err := s.file(change["file"])
		if err != nil {
			return err
		}
		if file != nil {
			s.remove(file, left)
		}
	case "removeRun":
		id := text(change["run"])
		if !ids.MatchString(id) {
			return errNoID
		}
		delete(s.runs, id)
		maps.DeleteFunc(s.files, func(_ string, file File) bool { return file["runId"] == id })
	}
	return nil
}

var errNoID = errors.New("An ID of a run or a file is not one of Cloud's.")

func (s *state) assign(file File, runID string, left map[string]bool) {
	if runID == "" || file["runId"] == runID {
		return
	}
	if before := text(file["runId"]); before != "" {
		left[before] = true
	}
	file["runId"] = runID
}

func (s *state) remove(file File, left map[string]bool) {
	delete(s.files, text(file["id"]))
	if before := text(file["runId"]); before != "" {
		left[before] = true
	}
}

// dropEmpty forgets the runs that lost their last file. A run that never had one stays, and is not listed.
func (s *state) dropEmpty(left map[string]bool) {
	for _, file := range s.files {
		delete(left, text(file["runId"]))
	}
	for id := range left {
		delete(s.runs, id)
	}
}

func take(to, from map[string]any, names ...string) {
	for _, name := range names {
		if value, ok := from[name]; ok {
			to[name] = value
		}
	}
}

func (s *state) at(path string) File {
	for _, file := range s.files {
		if path != "" && file["path"] == path {
			return file
		}
	}
	return nil
}

// file is nil without an error when Cloud does not have it.
func (s *state) file(ref any) (File, error) {
	r := ref.(map[string]any)
	if id := text(r["id"]); id != "" {
		if !ids.MatchString(id) {
			return nil, errNoID
		}
		return s.files[id], nil
	}
	return s.at(text(r["path"])), nil
}

// run finds the ID of a run, or makes the run when there is none with the key. It is "" for no ref and for an ID that
// Cloud does not have.
func (s *state) run(ref any) (string, error) {
	r, ok := ref.(map[string]any)
	if !ok {
		return "", nil
	}
	if id := text(r["id"]); id != "" {
		if !ids.MatchString(id) {
			return "", errNoID
		}
		if s.runs[id] == nil {
			return "", nil
		}
		return id, nil
	}
	for id, run := range s.runs {
		if run["key"] == r["key"] {
			return id, nil
		}
	}
	id := s.id("run")
	s.runs[id] = Run{"id": id, "key": r["key"]}
	return id, nil
}

// control is for whoever tries something, and is not part of DogLog.
func (c *Cloud) control(w http.ResponseWriter, r *http.Request) {
	action := strings.TrimPrefix(r.URL.Path, "/pretend/")
	if (action == "state") != (r.Method == http.MethodGet) {
		refuse(w, http.StatusMethodNotAllowed, "METHOD", "GET is for /pretend/state, POST for the others")
		return
	}
	switch action {
	case "state":
		reply(w, http.StatusOK, map[string]any{"runs": c.Runs(), "files": c.Files(), "asked": c.Asked()})
		return
	case "fault":
		times, err := strconv.Atoi(r.URL.Query().Get("times"))
		if err != nil {
			times = 1
		}
		if err := c.Fail(r.URL.Query().Get("kind"), times); err != nil {
			refuse(w, http.StatusBadRequest, "E_VALIDATION", err.Error())
			return
		}
	case "new-key":
		c.ReplaceKey()
	case "revoke":
		c.Revoke()
	case "forget":
		c.Forget()
	default:
		refuse(w, http.StatusNotFound, "NOT_FOUND", "There are state, fault, new-key, revoke and forget")
		return
	}
	reply(w, http.StatusOK, map[string]any{"ok": true})
}

func tooMany(w http.ResponseWriter) {
	// Pretend: neither the OpenAPI file nor the server names a limit of requests, but something before it may have one.
	w.Header().Set("Retry-After", "1")
	refuse(w, http.StatusTooManyRequests, "TOO_MANY_REQUESTS", "Too many requests")
}

func refuse(w http.ResponseWriter, status int, code, message string) {
	reply(w, status, map[string]any{
		"statusCode": status, "error": http.StatusText(status), "code": code, "message": message,
	})
}

func reply(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}
