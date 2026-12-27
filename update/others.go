package update

import (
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
)

// Other is a program of Galaxia on another computer.
type Other struct {
	Title   string `json:"title"`             // What it is, for people.
	Address string `json:"address,omitempty"` // The computer's.
	Version string `json:"version,omitempty"` // "" for one that does not say.
	Order   int    `json:"order"`             // Negative when it is older than this program, positive when newer.

	seen time.Time
}

// otherFor is how long a computer that says nothing any more is still shown.
const otherFor = 10 * time.Minute

// Others are the programs that were heard from.
type Others struct {
	mutex sync.Mutex
	heard map[string]Other
}

// Announce puts this program's version on a request to another program.
func Announce(request *http.Request, version string) {
	request.Header.Set(versionHeader, version)
	if name, err := os.Hostname(); err == nil {
		request.Header.Set(computerHeader, name)
	}
}

// Heard notes who a request to this program came from. known says that it is a Galaxia program even when it does not
// say so itself, as one from before does not.
func (others *Others) Heard(r *http.Request, title string, known bool) {
	address, _, _ := net.SplitHostPort(r.RemoteAddr)
	name, version := r.Header.Get(computerHeader), r.Header.Get(versionHeader)
	others.mutex.Lock()
	defer others.mutex.Unlock()
	before, was := others.heard[address]
	if name == "" && !known {
		if was && before.Version == "" {
			before.seen = time.Now()
			others.heard[address] = before
		}
		return
	}
	// What another computer says is shown on this one's page: no more than a name is taken.
	name = strings.Map(func(r rune) rune {
		if r < ' ' || r > '~' {
			return -1
		}
		return r
	}, name[:min(len(name), 40)])
	if name != "" {
		title += " " + name
	}
	if !ValidVersion(version) {
		version = ""
	}
	if others.heard == nil {
		others.heard = map[string]Other{}
	}
	if len(others.heard) < 100 || was {
		others.heard[address] = Other{Title: title, Address: address, Version: version, seen: time.Now()}
	}
}

// List is who was heard from lately.
func (others *Others) List() []Other {
	others.mutex.Lock()
	defer others.mutex.Unlock()
	var list []Other
	for address, other := range others.heard {
		if time.Since(other.seen) > otherFor {
			delete(others.heard, address)
			continue
		}
		list = append(list, other)
	}
	slices.SortFunc(list, func(a, b Other) int { return strings.Compare(a.Address, b.Address) })
	return list
}
