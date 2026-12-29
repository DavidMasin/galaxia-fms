// Package notices is the one feed of what somebody at the field should know now: a computer waits to be let in, the
// robot's battery is low, a device went quiet. Whoever notices something raises it here; the FMS's pages and the phone
// show it to those it is for.
//
// A notice is news about one thing, named by its key. It is told once and stays until it is cleared, however often it is
// raised meanwhile. A notice changes nothing at the field, and is no way to stop a robot or to learn that one is stopped.
package notices

import (
	"encoding/json"
	"errors"
	"fmt"
	"github.com/DavidMasin/galaxia-fms/model"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"
)

// Level is how much a notice wants to be seen.
type Level string

const (
	Info    Level = "info"    // It is in the list, and nobody is disturbed.
	Warning Level = "warning" // Somebody should look at it soon.
	Problem Level = "problem" // Something does not work.
)

var levelRank = map[Level]int{Info: 0, Warning: 1, Problem: 2}

// Kind is what a notice is about. The phone chooses the screen it opens, and the words of a locked phone, by it.
type Kind string

const (
	Computer Kind = "computer" // A computer waits to be let in; only for those who may let one in.
	Robot    Kind = "robot"
	Battery  Kind = "battery"
	Code     Kind = "code" // The program on the robot.
	Device   Kind = "device"
	Access   Kind = "access" // Access that ends soon.
	Disk     Kind = "disk"
	FieldApp Kind = "field_app"
)

const (
	mostNotices = 200
	mostTitle   = 120
	mostText    = 400
	mostPeople  = 500
	// A notice is kept for the evening it belongs to, and a little longer.
	keptFor = 18 * time.Hour
	// Something that comes back this soon after it was over is the same news: a bad connection must not tell it again and
	// again.
	sameNews = 2 * time.Minute
)

// Notice is one piece of news.
type Notice struct {
	Id    int64  `json:"id"` // Grows with each one that is told.
	Key   string `json:"key"`
	Kind  Kind   `json:"kind"`
	Level Level  `json:"level"`
	Title string `json:"title"`
	// Text never holds a code, a password or a token.
	Text string `json:"text"`
	// Page is the FMS's page to look at, such as "/robot".
	Page string `json:"page"`
	// For is who it is for: accounts with any of these permissions. Users are accounts it is for whatever they may do. With
	// neither nobody sees it, so that nothing gets to everybody by being forgotten.
	For   []model.Permission `json:"for,omitempty"`
	Users []string           `json:"users,omitempty"`
	// Team, if it is about a team's robot: accounts of other teams do not see it.
	Team int `json:"team,omitempty"`
	// Again tells it anew though it is still so, for news under the same key, such as one more computer that waits.
	Again bool `json:"-"`

	At     time.Time  `json:"at"`               // When it was told.
	OverAt *time.Time `json:"overAt,omitempty"` // Nil while it is so.
	Count  int        `json:"count"`            // How often it came back within a short time, itself included.
}

// Feed has the notices of the evening. It has a lock of its own and calls nobody, so it can be used from anywhere.
type Feed struct {
	path string
	now  func() time.Time

	mutex    sync.Mutex
	notices  []Notice // Oldest first.
	seen     map[string]int64
	last     int64
	unsaved  bool
	watchers map[chan struct{}]struct{}
}

type savedFeed struct {
	Notices []Notice         `json:"notices"`
	Seen    map[string]int64 `json:"seen"`
}

// New makes a feed that is kept in the file at path, with what is in it from before. What was so then may not be any
// more, so it is over until it is raised again.
func New(path string) *Feed {
	feed := &Feed{path: path, now: time.Now, seen: map[string]int64{}, watchers: map[chan struct{}]struct{}{}}
	data, err := os.ReadFile(path)
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			log.Printf("The notices of before cannot be read: %v", err)
		}
		return feed
	}
	var saved savedFeed
	if err = json.Unmarshal(data, &saved); err != nil {
		log.Printf("The notices of before cannot be read: %v", err)
		return feed
	}
	now := feed.now()
	for _, notice := range saved.Notices {
		if notice.OverAt == nil {
			notice.OverAt = &now
		}
		feed.last = max(feed.last, notice.Id)
		feed.notices = append(feed.notices, notice)
	}
	for name, id := range saved.Seen {
		feed.seen[name] = id
	}
	return feed
}

// Raise says that something is so. It can be called as often as one likes: only what is new is told.
func (feed *Feed) Raise(notice Notice) {
	feed.mutex.Lock()
	defer feed.mutex.Unlock()
	now := feed.now()
	notice.Title, notice.Text = clean(notice.Title, mostTitle), clean(notice.Text, mostText)
	if _, known := levelRank[notice.Level]; !known {
		notice.Level = Warning
	}
	if !strings.HasPrefix(notice.Page, "/") || strings.HasPrefix(notice.Page, "//") {
		notice.Page = ""
	}
	again := notice.Again
	notice.Again, notice.OverAt, notice.Count = false, nil, 1

	index := feed.latest(notice.Key)
	if index >= 0 {
		before := feed.notices[index]
		active := before.OverAt == nil
		worse := levelRank[notice.Level] > levelRank[before.Level]
		if !again && !worse && (active || now.Sub(*before.OverAt) < sameNews) {
			notice.Id, notice.At, notice.Count = before.Id, before.At, before.Count
			if !active {
				notice.Count++
			} else if same(before, notice) {
				return
			}
			feed.notices[index] = notice
			feed.changed()
			return
		}
		if active {
			// It is told anew, in place of the one before.
			feed.notices = slices.Delete(feed.notices, index, index+1)
		}
	}
	// By the clock, so that an id is never used twice even if the file is lost: pages and phones remember the newest they
	// have shown.
	feed.last = max(feed.last+1, now.UnixMilli())
	notice.Id, notice.At = feed.last, now
	feed.notices = append(feed.notices, notice)
	feed.prune(now)
	feed.changed()
}

// Clear says that it is no longer so.
func (feed *Feed) Clear(key string) {
	feed.mutex.Lock()
	defer feed.mutex.Unlock()
	if index := feed.latest(key); index >= 0 && feed.notices[index].OverAt == nil {
		now := feed.now()
		feed.notices[index].OverAt = &now
		feed.changed()
	}
}

// List has the notices, newest first.
func (feed *Feed) List() []Notice {
	feed.mutex.Lock()
	defer feed.mutex.Unlock()
	feed.prune(feed.now())
	list := slices.Clone(feed.notices)
	slices.Reverse(list)
	return list
}

// Seen is the newest notice that an account has looked at.
func (feed *Feed) Seen(account string) int64 {
	feed.mutex.Lock()
	defer feed.mutex.Unlock()
	return feed.seen[account]
}

// SetSeen remembers that an account has looked at the notices up to this one.
func (feed *Feed) SetSeen(account string, id int64) {
	feed.mutex.Lock()
	defer feed.mutex.Unlock()
	id = min(id, feed.last)
	if account == "" || id <= feed.seen[account] {
		return
	}
	if len(feed.seen) >= mostPeople {
		for name, old := range feed.seen {
			if len(feed.notices) == 0 || old < feed.notices[0].Id {
				delete(feed.seen, name) // Nothing that it was about is left.
			}
		}
	}
	feed.seen[account] = id
	feed.changed()
}

// Watch gives a channel that has something in it after each change, and the way to end it.
func (feed *Feed) Watch() (<-chan struct{}, func()) {
	watcher := make(chan struct{}, 1)
	feed.mutex.Lock()
	defer feed.mutex.Unlock()
	feed.watchers[watcher] = struct{}{}
	return watcher, func() {
		feed.mutex.Lock()
		defer feed.mutex.Unlock()
		delete(feed.watchers, watcher)
	}
}

// Save writes the notices to their file if there is anything new.
func (feed *Feed) Save() error {
	feed.mutex.Lock()
	if !feed.unsaved {
		feed.mutex.Unlock()
		return nil
	}
	data, err := json.MarshalIndent(savedFeed{feed.notices, feed.seen}, "", "  ")
	feed.unsaved = false
	feed.mutex.Unlock()
	if err == nil {
		err = os.MkdirAll(filepath.Dir(feed.path), 0o755)
	}
	if err == nil {
		err = os.WriteFile(feed.path+".new", data, 0o600)
	}
	if err == nil {
		err = os.Rename(feed.path+".new", feed.path)
	}
	if err != nil {
		feed.mutex.Lock()
		feed.unsaved = true
		feed.mutex.Unlock()
		return fmt.Errorf("the notices cannot be kept: %w", err)
	}
	return nil
}

func (feed *Feed) latest(key string) int {
	for i := len(feed.notices) - 1; i >= 0; i-- {
		if feed.notices[i].Key == key {
			return i
		}
	}
	return -1
}

func (feed *Feed) changed() {
	feed.unsaved = true
	for watcher := range feed.watchers {
		select {
		case watcher <- struct{}{}:
		default: // It has not looked since the last change.
		}
	}
}

// prune drops what is from another evening, and the oldest when there are too many. What is still so stays.
func (feed *Feed) prune(now time.Time) {
	feed.notices = slices.DeleteFunc(feed.notices, func(notice Notice) bool {
		return notice.OverAt != nil && now.Sub(*notice.OverAt) > keptFor
	})
	for len(feed.notices) > mostNotices {
		index := slices.IndexFunc(feed.notices, func(notice Notice) bool { return notice.OverAt != nil })
		index = max(index, 0)
		feed.notices = slices.Delete(feed.notices, index, index+1)
	}
}

func same(a, b Notice) bool {
	return a.Kind == b.Kind && a.Level == b.Level && a.Title == b.Title && a.Text == b.Text && a.Page == b.Page &&
		a.Team == b.Team && slices.Equal(a.For, b.For) && slices.Equal(a.Users, b.Users)
}

// clean makes one short line of words that may come from a computer or a robot anybody could have named. What turns the
// direction of writing around goes too, as it can make a name read as something else.
func clean(text string, most int) string {
	text = strings.Join(strings.Fields(strings.Map(func(letter rune) rune {
		switch {
		case unicode.IsSpace(letter):
			return ' '
		case !unicode.IsPrint(letter):
			return -1
		}
		return letter
	}, text)), " ")
	if letters := []rune(text); len(letters) > most {
		return string(letters[:most-1]) + "…"
	}
	return text
}
