// How a phone finds this field on the network without its address: see the discovery package.

package web

import (
	"context"
	"fmt"
	"github.com/DavidMasin/galaxia-fms/discovery"
	"strings"
	"sync"
	"time"
)

const (
	// FieldHostname is the name the field's computer answers to on its own network, before .local.
	FieldHostname = "galaxiafms"
	// FieldServiceType is what the app looks for.
	FieldServiceType = "_galaxia-fms._tcp"
	// How long the field's name is said as it was last read, so that a busy network does not hold the arena up.
	fieldDescriptionAge = 10 * time.Second
)

// announceField answers phones and computers that look for the field, until the context ends.
func (web *Web) announceField(ctx context.Context, port int) {
	var mutex sync.Mutex
	var read time.Time
	var name string
	var texts []string
	service := discovery.Service{
		Host: FieldHostname, Type: FieldServiceType, Port: port,
		Describe: func() (string, []string) {
			mutex.Lock()
			defer mutex.Unlock()
			if now := time.Now(); now.Sub(read) > fieldDescriptionAge {
				web.arena.Do(func() { name, texts = web.describeField() })
				read = now
			}
			return name, texts
		},
	}
	service.Announce(ctx)
}

// describeField returns the field's name for a list of fields, with a part of its id as two may have the same name, and
// what the app reads before it connects.
func (web *Web) describeField() (string, []string) {
	info := web.fieldInfo()
	id := info.FieldId
	name := info.Name
	if len(id) >= 4 {
		// The end is what a long name loses, so the name is cut and not the id.
		runes := []rune(name)
		for len(string(runes)) > 50 {
			runes = runes[:len(runes)-1]
		}
		name = fmt.Sprintf("%s (%s)", strings.TrimSpace(string(runes)), id[:4])
	}
	return name, []string{
		"id=" + id, "name=" + info.Name, "v=" + galaxiaVersion(), fmt.Sprintf("api=%d", AppApiVersion),
	}
}
