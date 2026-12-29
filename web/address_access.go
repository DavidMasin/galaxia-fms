// Access by address, set by the field app from its network map: a computer on a given switch port can be kept out of
// Galaxia, or let in as a role without logging in. The field app knows which address is on which port; Galaxia only
// holds the list it is sent (in memory: the field app sends it again whenever it changes, and within seconds when
// Galaxia has restarted).
//
// An address is only as trustworthy as the network it comes from. On the field network the switch decides which
// computer is on which port, so the field app gives roles to the computers on ports David chose; anyone who can plug
// into such a port gets that role.
//
// Galaxia also remembers who has been asking for pages lately, so that the map can show which computers are looking
// at Galaxia.

package web

import (
	"encoding/json"
	"fmt"
	"github.com/DavidMasin/galaxia-fms/model"
	"net"
	"net/http"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"
)

// AddressBlocked keeps an address out of Galaxia altogether.
const AddressBlocked = "blocked"

// addressGrant is what one address may do.
type addressGrant struct {
	Address string `json:"address"`
	// What the map calls the computer, shown as who is logged in.
	Name string `json:"name"`
	// "blocked", or a role: admin, scorer, referee, read-only.
	Access string `json:"access"`
}

// webClient is an address that asked for a page.
type webClient struct {
	Address  string    `json:"address"`
	LastSeen time.Time `json:"lastSeen"`
	// Who it was: a login, a token, or a grant's name; empty for nobody in particular.
	Who  string `json:"who"`
	Page string `json:"page"`
	// Requests since Galaxia started.
	Requests int `json:"requests"`
}

// addressAccess holds the grants and the recent clients.
type addressAccess struct {
	mutex   sync.Mutex
	grants  map[string]addressGrant
	clients map[string]*webClient
}

// webClientMemory is how long a client stays listed after its last request.
const webClientMemory = 10 * time.Minute

func (access *addressAccess) grant(address string) (addressGrant, bool) {
	access.mutex.Lock()
	defer access.mutex.Unlock()
	grant, ok := access.grants[address]
	return grant, ok
}

// known reports whether the field app has sent the grants since Galaxia started, be it an empty list.
func (access *addressAccess) known() bool {
	access.mutex.Lock()
	defer access.mutex.Unlock()
	return access.grants != nil
}

func (access *addressAccess) note(address, who, page string, now time.Time) {
	access.mutex.Lock()
	defer access.mutex.Unlock()
	if access.clients == nil {
		access.clients = map[string]*webClient{}
	}
	client := access.clients[address]
	if client == nil {
		client = &webClient{Address: address}
		access.clients[address] = client
	}
	client.LastSeen, client.Page = now, page
	client.Requests++
	if who != "" {
		client.Who = who
	}
	for other, seen := range access.clients {
		if now.Sub(seen.LastSeen) > webClientMemory {
			delete(access.clients, other)
		}
	}
}

func (access *addressAccess) list() ([]addressGrant, []webClient) {
	access.mutex.Lock()
	defer access.mutex.Unlock()
	grants := make([]addressGrant, 0, len(access.grants))
	for _, grant := range access.grants {
		grants = append(grants, grant)
	}
	sort.Slice(grants, func(i, j int) bool { return grants[i].Address < grants[j].Address })
	clients := make([]webClient, 0, len(access.clients))
	for _, client := range access.clients {
		clients = append(clients, *client)
	}
	sort.Slice(clients, func(i, j int) bool { return clients[i].Address < clients[j].Address })
	return grants, clients
}

// isLoopback reports whether the address is this computer's own, which no grant may block.
func isLoopback(address string) bool {
	ip := net.ParseIP(address)
	return ip != nil && ip.IsLoopback()
}

// addressGuard turns blocked addresses away and notes who asks for pages.
func (web *Web) addressGuard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "" {
			// iOS keeps an answer that may be kept in a file of the app, together with the request and its token.
			w.Header().Set("Cache-Control", "no-store")
		}
		address := clientAddress(r)
		if isLoopback(address) {
			next.ServeHTTP(w, r)
			return
		}
		if at, ok := r.Context().Value(http.LocalAddrContextKey).(*net.TCPAddr); ok {
			// The field app also keeps this computer's own addresses on the robot's network closed: a computer that is kept
			// out by its address on the field's network has another one there.
			if own, ok := web.access.grant(at.IP.String()); ok && own.Access == AddressBlocked {
				turnAway(w, r, "Not from here", "Galaxia is not open from the robot's network. Use this computer's address on "+
					"the field's network")
				return
			}
		}
		grant, granted := web.access.grant(address)
		who := ""
		if granted {
			who = grant.Name
		}
		// Field devices and the cameras' computer ask all the time, and are listed on their own.
		if r.Header.Get("Authorization") == "" && !strings.HasPrefix(r.URL.Path, "/api/v1/devices") &&
			!(r.UserAgent() == cameraUserAgent && slices.Contains(cameraPaths, r.URL.Path)) {
			web.access.note(address, who, r.URL.Path, time.Now())
		}
		if granted && grant.Access == AddressBlocked {
			turnAway(w, r, "Not on this port", "The field has not let this computer into Galaxia FMS. Ask whoever runs the "+
				"field to give its port access")
			return
		}
		next.ServeHTTP(w, r)
	})
}

// turnAway refuses a request in words, for a page or for a program.
func turnAway(w http.ResponseWriter, r *http.Request, title, why string) {
	if strings.HasPrefix(r.URL.Path, "/api/") {
		writeJsonError(w, http.StatusForbidden, why)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusForbidden)
	_, _ = fmt.Fprintf(w, blockedPage, title, why)
}

const blockedPage = `<!DOCTYPE html><html><head><meta charset="utf-8"><meta name="viewport" content="width=device-width">` +
	`<title>Galaxia FMS</title></head><body style="font-family:sans-serif;background:#0b0f1e;color:#dfe6ff;` +
	`display:grid;place-items:center;height:100vh;margin:0"><div style="text-align:center"><h1>%s</h1>` +
	`<p>%s.</p></div></body></html>`

// addressIdentity is who a request is by its address alone, when the field app gave the address a role.
func (web *Web) addressIdentity(r *http.Request) *identity {
	grant, ok := web.access.grant(clientAddress(r))
	if !ok || !model.Role(grant.Access).Valid() {
		return nil
	}
	name := grant.Name
	if name == "" {
		name = grant.Address
	}
	return &identity{Name: name, Role: model.Role(grant.Access)}
}

// addressAccessGetHandler answers with the grants and the recent clients.
func (web *Web) addressAccessGetHandler(w http.ResponseWriter, r *http.Request) {
	if !web.userIsAdmin(w, r) {
		return
	}
	grants, clients := web.access.list()
	writeJson(w, http.StatusOK, map[string]any{"grants": grants, "clients": clients})
}

// addressAccessPutHandler replaces every grant: [{"address": "10.0.100.20", "name": "Scoring laptop",
// "access": "scorer"}, ...]. An empty list takes them all away.
func (web *Web) addressAccessPutHandler(w http.ResponseWriter, r *http.Request) {
	if !web.userIsAdmin(w, r) {
		return
	}
	if who := web.requestIdentity(r); who != nil && who.byAddress {
		// What an address was given does not let it give the same to others.
		writeJsonError(w, http.StatusForbidden, "sign in to change what other computers may do")
		return
	}
	var request []addressGrant
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&request); err != nil {
		writeJsonError(w, http.StatusBadRequest, "send a list of {address, name, access}")
		return
	}
	grants := map[string]addressGrant{}
	for _, grant := range request {
		grant.Address = strings.TrimSpace(grant.Address)
		if net.ParseIP(grant.Address) == nil {
			writeJsonError(w, http.StatusBadRequest, "\""+grant.Address+"\" is not an address")
			return
		}
		if isLoopback(grant.Address) {
			writeJsonError(w, http.StatusBadRequest, "this computer's own address cannot be given access")
			return
		}
		if grant.Access != AddressBlocked && !model.Role(grant.Access).Valid() {
			writeJsonError(w, http.StatusBadRequest,
				"\""+grant.Access+"\" is not blocked, admin, scorer, referee or read-only")
			return
		}
		grants[grant.Address] = grant
	}
	web.access.mutex.Lock()
	web.access.grants = grants
	web.access.mutex.Unlock()
	web.recheckConnections()
	web.addressAccessGetHandler(w, r)
}

// fieldClient is everything connected to Galaxia, for the field app's map.
type fieldClient struct {
	DriverStations []driverStationClient `json:"driverStations"`
	Devices        []deviceClient        `json:"devices"`
	Web            []webClient           `json:"web"`
	Cameras        camerasView           `json:"cameras"`
	// Whether the grants were sent since the start; the field app sends them at once when they were not.
	AccessSet bool `json:"accessSet"`
}

type driverStationClient struct {
	Station     string `json:"station"`
	Team        int    `json:"team"`
	Address     string `json:"address"`
	RobotLinked bool   `json:"robotLinked"`
	RadioLinked bool   `json:"radioLinked"`
}

type deviceClient struct {
	Id      string `json:"id"`
	Name    string `json:"name"`
	State   string `json:"state"`
	Sdk     string `json:"sdk"`
	Online  bool   `json:"online"`
	Address string `json:"address"`
}

// fieldClientsHandler lists the driver stations, field devices and web pages connected to Galaxia, with addresses.
func (web *Web) fieldClientsHandler(w http.ResponseWriter, r *http.Request) {
	if !web.userIsAdmin(w, r) {
		return
	}
	clients := fieldClient{DriverStations: []driverStationClient{}, Devices: []deviceClient{}}
	for _, id := range []string{"R1", "R2", "R3", "B1", "B2", "B3"} {
		station := web.arena.AllianceStations[id]
		if station == nil || station.DsConn == nil {
			continue
		}
		ds := station.DsConn
		clients.DriverStations = append(clients.DriverStations, driverStationClient{Station: id, Team: ds.TeamId,
			Address: ds.RemoteAddress(), RobotLinked: ds.RobotLinked, RadioLinked: ds.RadioLinked})
	}
	if web.arena.Devices != nil {
		for _, info := range web.arena.Devices.Devices() {
			if info.BuiltIn {
				continue
			}
			client := deviceClient{Id: info.ID, Name: info.Name, State: info.State, Online: info.Online}
			if info.Manifest != nil {
				client.Sdk = info.Manifest.SDK
			}
			for _, presence := range info.Presence {
				if host, _, err := net.SplitHostPort(presence.Remote); err == nil {
					client.Address = host
				} else if presence.Remote != "" {
					client.Address = presence.Remote
				}
			}
			clients.Devices = append(clients.Devices, client)
		}
	}
	_, clients.Web = web.access.list()
	clients.AccessSet = web.access.known()
	clients.Cameras = web.cameras.view(clientAddress(r))
	writeJson(w, http.StatusOK, clients)
}
