package doglog

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Cloud is DogLog's own address. A client is told its address, so that no test calls the real one by leaving it out.
const Cloud = "https://api.doglog.studio"

const (
	pageSize  = 500
	batchSize = 500
	attempts  = 4
	mostBytes = 32 << 20
)

// Client is safe for use by several goroutines.
type Client struct {
	HTTP      *http.Client  // for the timeout and a proxy; 30 seconds a request unless changed
	Pause     time.Duration // before looking again after a failure, three times as long each time; 2 seconds
	AllowHTTP bool          // takes http:// to other computers too, for a rehearsal without the real key

	address string
	askKey  func(context.Context) (string, error)

	mutex sync.Mutex
	key   *string // behind a pointer, so that printing a client does not print the key
}

// New makes a client. key gives the team's key, which DogLog Studio writes into the storage. It is asked for at the
// first request and again when DogLog refuses the one from before.
func New(address string, key func(context.Context) (string, error)) (*Client, error) {
	u, err := url.Parse(address)
	if err != nil || u.Host == "" || (u.Scheme != "https" && u.Scheme != "http") || u.User != nil {
		return nil, errors.New("DogLog's address must be like " + Cloud)
	}
	if key == nil {
		return nil, errors.New("DogLog needs a way to read the key")
	}
	return &Client{
		HTTP:    &http.Client{Timeout: 30 * time.Second},
		Pause:   2 * time.Second,
		address: strings.TrimRight(u.Scheme+"://"+u.Host+u.Path, "/"),
		askKey:  key,
	}, nil
}

// Runs lists everything that Cloud knows of the team, page after page.
func (c *Client) Runs(ctx context.Context) (*Listing, error) {
	var runs []Run
	var files []File
	seen := map[string]bool{}
	for cursor := ""; ; {
		page, err := c.page(ctx, cursor)
		if err != nil {
			return nil, err
		}
		runs = append(runs, page.Runs...)
		for _, file := range page.Files {
			file.File.Size = int64(file.Size)
			files = append(files, file.File)
		}
		if page.NextCursor == nil {
			return NewListing(runs, files), nil
		}
		cursor = *page.NextCursor
		if cursor == "" || seen[cursor] {
			return nil, &Error{Try: Later, Index: -1, Message: "DogLog's list of runs does not come to an end"}
		}
		seen[cursor] = true
	}
}

type page struct {
	Runs []Run `json:"runs"`
	// DogLog calls the size a number, not a whole one, so 1e9 must be read too.
	Files []struct {
		File
		Size float64 `json:"size"`
	} `json:"files"`
	NextCursor *string `json:"nextCursor"`
}

func (c *Client) page(ctx context.Context, cursor string) (*page, error) {
	query := url.Values{"limit": {strconv.Itoa(pageSize)}}
	if cursor != "" {
		query.Set("cursor", cursor)
	}
	pause := c.Pause
	for attempt := 1; ; attempt++ {
		body, failed := c.do(ctx, http.MethodGet, "/v1/runs?"+query.Encode(), nil)
		if failed == nil {
			var p page
			if err := json.Unmarshal(body, &p); err == nil && p.Runs != nil && p.Files != nil {
				return &p, nil
			}
			failed = notDogLog()
		}
		if failed.Try != Later || attempt == attempts {
			return nil, failed
		}
		if err := wait(ctx, &pause, failed); err != nil {
			return nil, err
		}
	}
}

type item struct {
	change Change
	index  int
}

// Apply sends the changes in their order. All of them are checked before the first is sent. After an answer that leaves
// open what took effect, it lists what Cloud has and sends only what is missing. A returned error is an *Error.
func (c *Client) Apply(ctx context.Context, changes []Change) error {
	for i, change := range changes {
		if change == nil {
			return &Error{Try: Never, Index: i, Message: fmt.Sprintf("change %d is empty", i+1)}
		}
		if err := change.check(); err != nil {
			e := &Error{Try: Never, Cause: err}
			var wrong *fieldError
			if errors.As(err, &wrong) {
				e.Field = wrong.name
			}
			return e.refuse(i, change, err.Error())
		}
	}
	for _, batch := range cut(changes) {
		if failed := c.applyBatch(ctx, batch); failed != nil {
			failed.Done = batch[0].index
			return failed
		}
	}
	return nil
}

func (c *Client) applyBatch(ctx context.Context, todo []item) *Error {
	pause := c.Pause
	unsure := false
	for attempt := 1; ; attempt++ {
		failed := c.post(ctx, todo)
		if failed == nil {
			return nil
		}
		// A refusal is final, except after an unsure one: a move that took effect late is refused the second time.
		if !failed.unsure && !(unsure && failed.Try == Never) {
			return failed
		}
		if failed.unsure {
			unsure = true
			// DogLog may still be at work on the request that we gave up on, so not at once.
			if err := wait(ctx, &pause, failed); err != nil {
				return err
			}
		}
		listing, err := c.Runs(ctx)
		if err != nil {
			var e *Error
			errors.As(err, &e)
			return e
		}
		var missing []item
		for _, one := range todo {
			if !listing.Has(one.change) {
				missing = append(missing, one)
			}
		}
		if len(missing) == 0 {
			return nil
		}
		if failed.Try == Never || attempt == attempts {
			return failed
		}
		todo = missing
	}
}

func (c *Client) post(ctx context.Context, todo []item) *Error {
	list := make([]Change, len(todo))
	for i, one := range todo {
		list[i] = one.change
	}
	request, err := json.Marshal(map[string]any{"changes": list})
	if err != nil {
		return &Error{Try: Never, Index: -1, Message: "the changes cannot be written as JSON", Cause: err}
	}
	body, failed := c.do(ctx, http.MethodPost, "/v1/changes", request)
	if failed != nil {
		if at := failed.Index; at >= 0 && at < len(todo) {
			failed.refuse(todo[at].index, todo[at].change, failed.raw)
		} else {
			failed.Index = -1
		}
		return failed
	}
	var answer struct {
		OK bool `json:"ok"`
	}
	if json.Unmarshal(body, &answer) != nil || !answer.OK {
		return notDogLog()
	}
	return nil
}

// cut makes requests of the changes. Two changes that touch the same thing never share one: then, after a failure, the
// list from Cloud says of each change by itself whether it took effect. Of "add a file, remove it" it could not.
// Seen: a request takes effect as a whole or not at all. DogLog's page does not promise it, so nothing here needs it.
func cut(changes []Change) [][]item {
	var batches [][]item
	var now []item
	var t touched
	for i, change := range changes {
		if len(now) == batchSize || !t.take(change) {
			batches = append(batches, now)
			now, t = nil, touched{}
			t.take(change)
		}
		now = append(now, item{change, i})
	}
	if len(now) > 0 {
		batches = append(batches, now)
	}
	return batches
}

type touched struct {
	files                  map[string]bool
	details                map[RunRef]Details
	byID, byPath           bool // an ID and a path may mean the same file
	runID, runKey          bool // the same for two runs that get details
	describes, leaves, run bool
	other                  bool
}

func (t *touched) take(change Change) bool {
	if t.files == nil {
		t.files, t.details = map[string]bool{}, map[RunRef]Details{}
	}
	var files []FileRef
	var about *RunRef
	var details Details
	next := *t
	switch c := change.(type) {
	case Add:
		next.other = true
		if c.Path == "" {
			files = []FileRef{{Path: "youtube " + youtubeID(c.YouTube)}}
		} else {
			files = []FileRef{{Path: c.Path}}
		}
		if c.Run != nil && c.Details != nil {
			about, details = c.Run, *c.Details
		}
	case Update:
		next.other = true
		files = []FileRef{c.File}
	case SetDetails:
		next.other, next.describes = true, true
		about, details = &c.Run, c.Details
	case Move:
		next.other = true
		next.leaves = next.leaves || c.Run != nil
		files = []FileRef{{Path: c.From}, {Path: c.To}}
	case Assign:
		next.other, next.leaves = true, true
		files = []FileRef{c.File}
	case Remove:
		next.other, next.leaves = true, true
		files = []FileRef{c.File}
	case RemoveRun:
		next.run = true
		files = []FileRef{{ID: "run " + c.ID}}
	}
	for _, file := range files {
		next.byID = next.byID || file.ID != ""
		next.byPath = next.byPath || file.Path != ""
	}
	if about != nil {
		next.runID = next.runID || about.ID != ""
		next.runKey = next.runKey || about.Key != ""
		if before, ok := t.details[*about]; ok && !sameDetails(before, details) {
			return false
		}
	}
	// A run that lost its last file is not listed any more, so nobody could see its details.
	if next.byID && next.byPath || next.runID && next.runKey || next.describes && next.leaves || next.run && next.other {
		return false
	}
	for _, file := range files {
		if t.files[file.ID+"\n"+file.Path] {
			return false
		}
	}
	for _, file := range files {
		t.files[file.ID+"\n"+file.Path] = true
	}
	if about != nil {
		t.details[*about] = details
	}
	next.files, next.details = t.files, t.details
	*t = next
	return true
}

func sameDetails(a, b Details) bool {
	return a.Start == b.Start && a.Duration == b.Duration && a.Event == b.Event && a.Match == b.Match &&
		a.Team == b.Team && equal(a.Auto, b.Auto) && equal(a.Teleop, b.Teleop)
}

func equal(a, b *bool) bool { return a == b || a != nil && b != nil && *a == *b }

// do sends one request and gives the body of an answer 200. When the key is refused it asks for it again, once.
func (c *Client) do(ctx context.Context, method, target string, body []byte) ([]byte, *Error) {
	if !c.AllowHTTP && !safeAddress(c.address) {
		return nil, &Error{Try: Never, Index: -1,
			Message: "DogLog's address must begin with https, or the key could be read on the way"}
	}
	key, failed := c.getKey(ctx, nil)
	if failed != nil {
		return nil, failed
	}
	answer, failed := c.send(ctx, method, target, body, *key)
	if failed != nil && failed.Status == http.StatusUnauthorized {
		old := *key
		if key, failed = c.getKey(ctx, key); failed != nil {
			return nil, failed
		}
		if *key == old {
			// Not kept, so that a new key counts from the next request on.
			c.forget(key)
			return nil, answerError(http.StatusUnauthorized, nil, "")
		}
		answer, failed = c.send(ctx, method, target, body, *key)
		if failed != nil && failed.Status == http.StatusUnauthorized {
			c.forget(key)
		}
	}
	return answer, failed
}

func (c *Client) send(ctx context.Context, method, target string, body []byte, key string) ([]byte, *Error) {
	request, err := http.NewRequestWithContext(ctx, method, c.address+target, bytes.NewReader(body))
	if err != nil {
		return nil, &Error{Try: Never, Index: -1, Message: "DogLog's address is wrong", Cause: err}
	}
	request.Header.Set("Authorization", "Bearer "+key)
	request.Header.Set("Accept", "application/json")
	if body != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	client := *c.HTTP
	// The key goes to the address it is for, and not where an answer points.
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	response, err := client.Do(request)
	if err != nil {
		return nil, noAnswer(ctx, err)
	}
	defer response.Body.Close()
	answer, err := io.ReadAll(io.LimitReader(response.Body, mostBytes))
	if err != nil {
		return nil, noAnswer(ctx, err)
	}
	if response.StatusCode != http.StatusOK {
		failed := answerError(response.StatusCode, answer, key)
		failed.after, _ = strconv.Atoi(response.Header.Get("Retry-After"))
		return nil, failed
	}
	return answer, nil
}

// getKey gives the key that is kept, or asks for it when there is none or when it is the refused one.
func (c *Client) getKey(ctx context.Context, refused *string) (*string, *Error) {
	c.mutex.Lock()
	kept := c.key
	c.mutex.Unlock()
	if kept != nil && kept != refused {
		return kept, nil
	}
	key, err := c.askKey(ctx)
	if err != nil {
		return nil, &Error{Try: KeyNeeded, Index: -1, Cause: err,
			Message: "DogLog's key cannot be read from the storage: " + err.Error()}
	}
	key = strings.TrimSpace(key)
	if key == "" || strings.ContainsFunc(key, func(r rune) bool { return r <= ' ' || r > '~' }) {
		return nil, &Error{Try: KeyNeeded, Index: -1,
			Message: "what is in the storage as DogLog's key is empty or no key"}
	}
	c.mutex.Lock()
	defer c.mutex.Unlock()
	c.key = &key
	return &key, nil
}

func (c *Client) forget(key *string) {
	c.mutex.Lock()
	defer c.mutex.Unlock()
	if c.key == key {
		c.key = nil
	}
}

func safeAddress(address string) bool {
	u, err := url.Parse(address)
	if err != nil {
		return false
	}
	ip := net.ParseIP(u.Hostname())
	return u.Scheme == "https" || u.Hostname() == "localhost" || ip != nil && ip.IsLoopback()
}

func noAnswer(ctx context.Context, err error) *Error {
	e := &Error{Try: Later, Index: -1, Cause: err, unsure: true}
	var slow net.Error
	switch {
	case ctx.Err() != nil:
		e.Message, e.Cause = "talking to DogLog was stopped", ctx.Err()
	case errors.As(err, &slow) && slow.Timeout():
		e.Message = "DogLog did not answer in time"
	default:
		var wrapped *url.Error
		if errors.As(err, &wrapped) {
			err = wrapped.Err
		}
		e.Message = "DogLog cannot be reached: " + err.Error()
	}
	return e
}

func notDogLog() *Error {
	return &Error{Try: Later, Index: -1, Status: http.StatusOK, unsure: true,
		Message: "something else than DogLog answered, such as a sign-in page of the Wi-Fi"}
}

func wait(ctx context.Context, pause *time.Duration, failed *Error) *Error {
	length := *pause
	if asked := time.Duration(failed.after) * time.Second; asked > length {
		length = min(asked, time.Minute)
	}
	*pause *= 3
	timer := time.NewTimer(length)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return noAnswer(ctx, ctx.Err())
	case <-timer.C:
		return nil
	}
}
