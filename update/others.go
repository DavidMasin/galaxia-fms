package update

import (
	"encoding/json"
	"log"
	"net"
	"net/http"
	"os"
	"slices"
	"strings"
	"sync"
	"time"
)

// The programs say their version to each other in their ordinary requests, so that each computer can show whether the
// field's versions fit together. A program from before this says nothing, and neither does one that was copied by hand.
const (
	versionHeader  = "X-Galaxia-Version"
	computerHeader = "X-Galaxia-Computer"
	idHeader       = "X-Galaxia-Id"
)

// Other is a program of Galaxia on another computer.
type Other struct {
	Title   string    `json:"title"`             // What it is, for people.
	Name    string    `json:"name,omitempty"`    // The computer's name, if it says so.
	Id      string    `json:"id,omitempty"`      // What it is known by here, which older programs say too.
	Address string    `json:"address,omitempty"` // The computer's.
	Version string    `json:"version,omitempty"` // "" for one that does not say.
	Order   int       `json:"order"`             // Negative when it is older than this program, positive when newer.
	Seen    time.Time `json:"seen,omitzero"`     // When it was last heard from.
	Away    bool      `json:"away"`              // It has not been heard from for a while: it is probably off.
}

const (
	awayAfter   = 2 * time.Minute
	forgetAfter = 30 * 24 * time.Hour
	// saveAfter is how old the time in the file may get while nothing else changes.
	saveAfter = time.Hour
)

// Others are the programs that were heard from. They are kept in a file: right after this computer was updated, the ones
// that are off are the ones to remember.
type Others struct {
	mutex sync.Mutex
	file  string
	heard map[string]Other // By computer name, or by id for one that does not say its name.
	saved time.Time
}

// Keep reads who was heard from before from a file, and writes changes there from now on.
func (others *Others) Keep(file string) {
	others.mutex.Lock()
	defer others.mutex.Unlock()
	others.file, others.saved = file, time.Now()
	data, err := os.ReadFile(file)
	if err != nil {
		return
	}
	if err = json.Unmarshal(data, &others.heard); err != nil {
		log.Printf("%s is not read: %v", file, err)
		others.heard = nil
	}
}

func (others *Others) saveLocked() {
	others.saved = time.Now()
	if others.file == "" {
		return
	}
	data, err := json.MarshalIndent(others.heard, "", "  ")
	if err == nil {
		err = writeFile(others.file, data)
	}
	if err != nil {
		log.Printf("The computers' versions could not be kept: %v", err)
	}
}

// Announce puts this program's version, and the id it joins under, on a request to another program.
func Announce(request *http.Request, version, id string) {
	request.Header.Set(idHeader, id)
	request.Header.Set(versionHeader, version)
	if name, err := os.Hostname(); err == nil {
		request.Header.Set(computerHeader, name)
	}
}

// plain is what is taken of what another computer says, since it is shown on this one's page: no more than a name.
func plain(text string) string {
	return strings.Map(func(r rune) rune {
		if r < ' ' || r > '~' {
			return -1
		}
		return r
	}, text[:min(len(text), 40)])
}

// Heard notes who a request to this program came from.
func (others *Others) Heard(r *http.Request, title string) {
	others.note(r, title, plain(r.Header.Get(idHeader)))
}

// Joined is for a request that only a Galaxia program makes, with the id it joins under. The id stays the same when the
// computer's program or its address changes, and older programs, which do not say their name, have it too.
func (others *Others) Joined(r *http.Request, title, id string) { others.note(r, title, plain(id)) }

func (others *Others) note(r *http.Request, title, id string) {
	address, _, _ := net.SplitHostPort(r.RemoteAddr)
	name, version := plain(r.Header.Get(computerHeader)), r.Header.Get(versionHeader)
	if !ValidVersion(version) {
		version = ""
	}
	others.mutex.Lock()
	defer others.mutex.Unlock()
	if name == "" && id == "" {
		for key, entry := range others.heard {
			if entry.Address == address && entry.Name == "" {
				entry.Seen = time.Now()
				others.heard[key] = entry
			}
		}
		return
	}
	key := name
	if key == "" {
		key = "id " + id
	}
	before, was := others.heard[key]
	if !was && len(others.heard) >= 100 {
		return
	}
	if others.heard == nil {
		others.heard = map[string]Other{}
	}
	if id == "" {
		id = before.Id
	}
	changed := !was || before.Version != version || before.Address != address || before.Id != id
	for other, entry := range others.heard {
		if other != key && id != "" && entry.Id == id && (entry.Name == "" || name == "") {
			// The same computer, from before its program said a name or after it went back to one that does not.
			delete(others.heard, other)
			changed = true
		}
	}
	others.heard[key] = Other{Title: title, Name: name, Id: id, Address: address, Version: version, Seen: time.Now()}
	if changed || time.Since(others.saved) > saveAfter {
		others.saveLocked()
	}
}

// Forget leaves out a computer that is no longer the field's. One that runs is back with its next request.
func (others *Others) Forget(address string) {
	others.mutex.Lock()
	defer others.mutex.Unlock()
	for key, other := range others.heard {
		if other.Address == address {
			delete(others.heard, key)
		}
	}
	others.saveLocked()
}

// List is who was heard from, by address.
func (others *Others) List() []Other {
	others.mutex.Lock()
	defer others.mutex.Unlock()
	var list []Other
	for key, other := range others.heard {
		if time.Since(other.Seen) > forgetAfter {
			delete(others.heard, key)
			continue
		}
		other.Away = time.Since(other.Seen) > awayAfter
		list = append(list, other)
	}
	slices.SortFunc(list, func(a, b Other) int { return strings.Compare(a.Address+a.Name, b.Address+b.Name) })
	return list
}
