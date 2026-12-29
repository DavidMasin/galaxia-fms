// Access by login: what a person's device may reach on the field network, decided by the account they sign in with.
//
// A device that joins the field devices' Wi-Fi is sent to a sign-in page this app serves (welcome.go in
// cmd/galaxia-field): its name lookups are answered with this computer's address until it chooses. It signs in with an account of
// this field, which Galaxia keeps and checks, or takes "Just use Wi-Fi", which is the internet and nothing of the
// field. Somebody signed in to Galaxia from a device, in a browser or the phone app, has that device let in as well.
//
// What a sign-in opens is the robot, through the relay in robotrelay.go. What it never does:
//   - It gives no role in Galaxia. An address can be taken over by another device on the same network, so Galaxia's
//     pages go on asking for their own sign-in (its cookie or token).
//   - It cuts nothing off. No firewall rule or VLAN is made from it, so a driver station, a stop button or a field
//     device works the same whether this app, Galaxia or neither is running.
//
// The sign-ins are kept in memory only: they end when this app closes.

package fieldctl

import (
	"bytes"
	"cmp"
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// The names the field answers to, with http:// before them. Galaxia answers the .local one on the network itself;
// this computer's name lookups answer both, for the devices that do not ask the network.
const (
	FieldName      = "galaxiafms.internal"
	FieldLocalName = "galaxiafms.local"
	RobotName      = "robot.galaxiafms.internal"
)

const (
	// The permissions of an account that open the robot: its pages, dashboards and NetworkTables, and its SSH.
	permRobot     = "robot"
	permRobotCode = "robot_code"

	defaultAccessHours = 12
	// How long after a device was last heard from its way to the robot closes.
	robotIdleLimit = 15 * time.Minute
	// How often sign-ins are checked against Galaxia.
	accessCheckInterval = 5 * time.Second
	maxAccessLog        = 200
	maxPasses           = 1000
)

// AccessSettings is access by login as the profile keeps it. Everything is off until it is switched on.
type AccessSettings struct {
	// The sign-in page, on port 80 of the field address, and the field's names.
	On bool `yaml:"on,omitempty" json:"on"`
	// Send a device that joins the Wi-Fi to the sign-in page.
	Welcome bool `yaml:"welcome,omitempty" json:"welcome"`
	// Let accounts that may reach the robot through to it, in normal mode.
	Robot bool `yaml:"robot,omitempty" json:"robot"`
	// How long a sign-in lasts; 0 is defaultAccessHours.
	Hours int `yaml:"hours,omitempty" json:"hours"`
	// The devices that are never sent to the sign-in page, by MAC address, with their names.
	NoSignIn map[string]string `yaml:"no_sign_in,omitempty" json:"noSignIn"`
	// The address the robot has on the field network while the relay is open, and this computer's address on the
	// robot's network (its last number).
	RobotDoor string `yaml:"robot_door,omitempty" json:"robotDoor"`
	OwnHost   int    `yaml:"own_host,omitempty" json:"ownHost"`
	// More things on the robot's network that may be reached, by the last number of their address, for example 11 for
	// a camera at 10.TE.AM.11. The robot, 2, always may. Only through a robot key.
	MoreHosts []int `yaml:"more_hosts,omitempty" json:"moreHosts"`
}

func (settings AccessSettings) duration() time.Duration {
	return time.Duration(cmp.Or(settings.Hours, defaultAccessHours)) * time.Hour
}

func (settings AccessSettings) robotDoor() string { return cmp.Or(settings.RobotDoor, "10.0.100.6") }

func (settings AccessSettings) ownHost() int { return cmp.Or(settings.OwnHost, 9) }

// AccessSettings returns a copy of the settings, safe to read while they change.
func (profile *Profile) AccessSettings() AccessSettings {
	networkMutex.Lock()
	defer networkMutex.Unlock()
	settings := profile.Access
	settings.NoSignIn = map[string]string{}
	for mac, name := range profile.Access.NoSignIn {
		settings.NoSignIn[mac] = name
	}
	return settings
}

func (profile *Profile) setAccessSettings(settings AccessSettings) error {
	if problems := profile.validateAccess(settings); len(problems) > 0 {
		return errors.New(strings.Join(problems, "; "))
	}
	networkMutex.Lock()
	previous := profile.Access
	profile.Access = settings
	networkMutex.Unlock()
	if err := profile.Save(); err != nil {
		networkMutex.Lock()
		profile.Access = previous
		networkMutex.Unlock()
		return err
	}
	return nil
}

func (profile *Profile) validateAccess(settings AccessSettings) []string {
	if !settings.On {
		return nil
	}
	var problems []string
	network := profile.fieldNetwork()
	if network == nil {
		return []string{"access: this computer needs a static field address first"}
	}
	own, _, gateway := profile.fieldAddressing()
	door := net.ParseIP(settings.robotDoor()).To4()
	taken := []string{own, gateway, profile.Internet.Router, profile.Switch.Address}
	if door == nil || !network.Contains(door) || door[3] == 0 || door[3] == 255 {
		problems = append(problems, fmt.Sprintf("access: the robot's address %q is not on the field network %s",
			settings.robotDoor(), network))
	} else if slices.Contains(taken, door.String()) {
		problems = append(problems, fmt.Sprintf("access: %s is taken by the field's own equipment", door))
	}
	if host := settings.ownHost(); host < 3 || host > 254 {
		problems = append(problems, "access: this computer's number on the robot's network is 3 to 254")
	}
	if settings.Hours < 0 || settings.Hours > 24*7 {
		problems = append(problems, "access: a sign-in lasts between an hour and a week")
	}
	for _, host := range settings.MoreHosts {
		if host < 1 || host > 254 || host == settings.ownHost() {
			problems = append(problems, fmt.Sprintf("access: %d is not the last number of an address on the robot's "+
				"network", host))
		}
	}
	return problems
}

// accessPass is a device that chose on the sign-in page, or that somebody is signed in to Galaxia from.
type accessPass struct {
	id           uint64
	address, mac string
	// The device, as its browser calls itself.
	device string
	// "Just use Wi-Fi": no account.
	wifiOnly       bool
	username, name string
	team           int
	permissions    []string
	// The sign-in's token in Galaxia and the browser's cookie here, for a sign-in on this app's page; empty for one
	// Galaxia reported.
	token, cookie string
	since, until  time.Time
	seen          time.Time
}

func (pass *accessPass) may(permission string) bool {
	return slices.Contains(pass.permissions, permission)
}

func (pass *accessPass) person() string {
	return cmp.Or(pass.name, pass.username)
}

// AccessEvent is a line of what happened.
type AccessEvent struct {
	At      time.Time `json:"at"`
	Text    string    `json:"text"`
	Address string    `json:"address"`
}

// LoginAccess is who has signed in on the field network, and what that opens.
type LoginAccess struct {
	controller *Controller
	// The sign-in page's handler, set by the app before Run.
	Page http.Handler

	mutex  sync.Mutex
	passes map[string]*accessPass
	// Devices waiting on the sign-in page: when each was last sent there.
	waiting map[string]time.Time
	log     []AccessEvent
	// When a device's address was found on another device: Galaxia's word on who uses it counts again only for
	// something it saw after that.
	taken map[string]time.Time
	// Whom the panel signed out of a device Galaxia reported, by address: Galaxia's word does not bring them back.
	refused map[string]string
	// Computers that asked to change the field and may not: when each last did.
	wanting map[string]time.Time
	// Which device had an address when Galaxia last saw somebody signed in there; see fieldcontrol.go.
	paired map[string]pairedDevice
	// The switch port each device is on, as last read, for who is sent to the page.
	portOf map[string]int
	lastId uint64
	// Failed sign-ins by address.
	failures map[string][]time.Time
	// Why the page is not served, and why Galaxia could not be asked; "" when they are well.
	pageError, fmsError string
	pageOpen            bool

	macMutex sync.Mutex
	macs     map[string]string
	macsRead time.Time
	// When each address missing from the table was last asked for.
	asked map[string]time.Time

	relay *robotRelay
	// Ports, for the tests.
	pagePort, securePort int
	signIns              chan struct{}
}

func newAccess(controller *Controller) *LoginAccess {
	access := &LoginAccess{controller: controller, passes: map[string]*accessPass{}, waiting: map[string]time.Time{},
		taken: map[string]time.Time{}, refused: map[string]string{}, wanting: map[string]time.Time{},
		paired: map[string]pairedDevice{},
		asked:  map[string]time.Time{}, failures: map[string][]time.Time{}, pagePort: 80, securePort: 443,
		signIns: make(chan struct{}, 4)}
	access.relay = newRobotRelay(access)
	return access
}

func (access *LoginAccess) settings() AccessSettings {
	return access.controller.Profile.AccessSettings()
}

func (access *LoginAccess) note(address, format string, args ...any) {
	event := AccessEvent{At: time.Now(), Text: fmt.Sprintf(format, args...), Address: address}
	log.Printf("Access: %s (%s)", event.Text, address)
	access.mutex.Lock()
	defer access.mutex.Unlock()
	access.log = append(access.log, event)
	access.log = access.log[max(0, len(access.log)-maxAccessLog):]
}

// macOf is the MAC address this computer reaches ip at now, at most two seconds old, or "" when it does not know.
func (access *LoginAccess) macOf(ip string) string {
	access.macMutex.Lock()
	defer access.macMutex.Unlock()
	if time.Since(access.macsRead) > 2*time.Second {
		access.readMacs()
	}
	if access.macs[ip] == "" && time.Since(access.asked[ip]) > 2*time.Second && !access.controller.Simulated &&
		access.onFieldNetwork(ip) {
		// A device that has been quiet drops out of the table, and one that just arrived is not in it: sending it
		// anything has this computer look for it again.
		if len(access.asked) > maxPasses {
			access.asked = map[string]time.Time{}
		}
		access.asked[ip] = time.Now()
		if conn, err := net.Dial("udp4", net.JoinHostPort(ip, "9")); err == nil {
			_, _ = conn.Write([]byte{0})
			_ = conn.Close()
			time.Sleep(50 * time.Millisecond)
			access.readMacs()
		}
	}
	return access.macs[ip]
}

// readMacs reads this computer's ARP table; the caller holds macMutex.
func (access *LoginAccess) readMacs() {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if neighbors, err := access.controller.Hardware.Neighbors(ctx); err == nil {
		access.macs = map[string]string{}
		for _, neighbor := range neighbors {
			access.macs[neighbor.Ip] = neighbor.Mac
		}
	}
	access.macsRead = time.Now()
}

// FieldAddress is this computer's address on the field network, where the sign-in page is.
func (access *LoginAccess) FieldAddress() string {
	own, _, _ := access.controller.Profile.fieldAddressing()
	return own
}

// isEquipment says whether ip is the field's own: this computer, the radio, the switch, the router. A sign-in is never
// tied to one, since many devices can stand behind it.
func (access *LoginAccess) isEquipment(ip string) bool {
	profile := access.controller.Profile
	own, _, gateway := profile.fieldAddressing()
	if slices.Contains([]string{own, gateway, profile.Internet.Router, profile.Switch.Address,
		access.settings().robotDoor()}, ip) {
		return true
	}
	return hasAddress(ip) || net.ParseIP(ip) == nil || net.ParseIP(ip).IsLoopback()
}

func (access *LoginAccess) onFieldNetwork(ip string) bool {
	network := access.controller.Profile.fieldNetwork()
	parsed := net.ParseIP(ip)
	return network != nil && parsed != nil && network.Contains(parsed)
}

// pass returns a copy of the sign-in of an address, or nil. Strict wants the device seen at the address now; otherwise
// a device that has been quiet is given the benefit of the doubt. An address found on another device loses its sign-
// in.
func (access *LoginAccess) pass(ip string, strict bool) *accessPass {
	access.mutex.Lock()
	current := access.passes[ip]
	if current == nil {
		access.mutex.Unlock()
		return nil
	}
	copied := *current
	access.mutex.Unlock()
	pass := &copied
	if !pass.until.IsZero() && time.Now().After(pass.until) {
		access.end(pass, "%s's time is up", pass)
		return nil
	}
	mac := access.macOf(ip)
	if mac != "" && mac != pass.mac {
		access.mutex.Lock()
		access.taken[ip] = time.Now()
		access.mutex.Unlock()
		access.end(pass, "Another device has the address %s had, so it is signed out", pass)
		return nil
	}
	if mac == "" && strict {
		return nil
	}
	return pass
}

func (pass *accessPass) String() string {
	if pass.wifiOnly {
		return "A device on Wi-Fi only"
	}
	return pass.person()
}

// end takes a sign-in away and closes what it had open.
func (access *LoginAccess) end(pass *accessPass, format string, args ...any) {
	access.mutex.Lock()
	if current := access.passes[pass.address]; current == nil || current.id != pass.id {
		access.mutex.Unlock()
		return
	}
	delete(access.passes, pass.address)
	access.mutex.Unlock()
	access.relay.sweep()
	access.note(pass.address, format, args...)
	if pass.token != "" {
		go access.forgetToken(pass.token)
	}
}

// forgetToken ends a sign-in in Galaxia.
func (access *LoginAccess) forgetToken(token string) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_, _, _ = access.fms(ctx, http.MethodPost, "/api/v1/auth/logout", token, "", nil)
}

func (access *LoginAccess) set(pass *accessPass) error {
	access.mutex.Lock()
	previous := access.passes[pass.address]
	if previous == nil && len(access.passes) >= maxPasses {
		access.mutex.Unlock()
		return errors.New("too many devices are signed in; ask at the field")
	}
	access.lastId++
	pass.id = access.lastId
	access.passes[pass.address] = pass
	delete(access.waiting, pass.address)
	access.mutex.Unlock()
	access.relay.sweep()
	if previous != nil && previous.token != "" && previous.token != pass.token {
		go access.forgetToken(previous.token)
	}
	return nil
}

// touch notes that a device was heard from.
func (access *LoginAccess) touch(ip string) {
	access.mutex.Lock()
	defer access.mutex.Unlock()
	if pass := access.passes[ip]; pass != nil {
		pass.seen = time.Now()
	}
}

// Name lookups.

// localName is the address of one of the field's names, or "".
func (access *LoginAccess) localName(name string) string {
	settings := access.settings()
	if !settings.On {
		return ""
	}
	switch name {
	case FieldName, FieldLocalName:
		own, _, _ := access.controller.Profile.fieldAddressing()
		return own
	case RobotName:
		if settings.Robot {
			return settings.robotDoor()
		}
	}
	return ""
}

// mustChoose says whether an address is sent to the sign-in page.
func (access *LoginAccess) mustChoose(ip net.IP) bool {
	settings := access.settings()
	address := ip.String()
	// Without the page there is nowhere to send anybody: the Wi-Fi then works as it does without all this.
	if !settings.On || !settings.Welcome || !access.serving() || access.isEquipment(address) ||
		!access.onFieldNetwork(address) {
		return false
	}
	access.touch(address)
	if access.pass(address, false) != nil {
		return false
	}
	mac := access.macOf(address)
	if _, exempt := settings.NoSignIn[mac]; exempt {
		return false
	}
	if access.isFieldDevice(mac) || access.controller.robotComputerAt(mac) {
		return false
	}
	// A device with an internet rule of its own on the Network tab has been decided about already.
	if rule := access.controller.Profile.NetworkRules().Devices[mac]; mac != "" && rule != nil && rule.Internet != "" {
		return false
	}
	access.mutex.Lock()
	if len(access.waiting) > maxPasses {
		access.waiting = map[string]time.Time{}
	}
	access.waiting[address] = time.Now()
	access.mutex.Unlock()
	return true
}

// isFieldDevice says whether a device is one that nobody signs in on: a board that field devices are built with, or
// something plugged into the switch elsewhere than at the Wi-Fi router. Its clock and updates need real names.
func (access *LoginAccess) isFieldDevice(mac string) bool {
	if vendor := Vendor(mac); strings.HasPrefix(vendor, "Raspberry Pi") || strings.HasPrefix(vendor, "Espressif") {
		return true
	}
	wifi := access.controller.Profile.Switch.Ports["devices"]
	access.mutex.Lock()
	defer access.mutex.Unlock()
	port, known := access.portOf[mac]
	return known && wifi > 0 && port != wifi
}

// readPorts asks the switch which port each device is on. One set up by hand cannot say, and then only what is on the
// lists is spared.
func (access *LoginAccess) readPorts(ctx context.Context) {
	inspector, ok := access.controller.Hardware.Switch().(SwitchInspector)
	if !ok || access.controller.Busy() {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	snapshot, err := inspector.Inspect(ctx)
	if err != nil || snapshot == nil {
		return
	}
	ports := map[string]int{}
	for _, port := range snapshot.Ports {
		for _, entry := range port.Macs {
			ports[NormalizeMac(entry.Mac)] = port.Port
		}
	}
	access.mutex.Lock()
	access.portOf = ports
	access.mutex.Unlock()
}

func (access *LoginAccess) serving() bool {
	access.mutex.Lock()
	defer access.mutex.Unlock()
	return access.pageOpen
}

// The sign-in page.

// AccessVisit is what the sign-in page shows a device.
type AccessVisit struct {
	FieldName string
	// The device chose already: with an account, or Wi-Fi only.
	SignedIn, WifiOnly bool
	Person             string
	Until              time.Time
	// This browser is the one that signed in, so it may do more than look.
	SameBrowser bool
	// Whether the Wi-Fi's internet is on and this device gets it.
	Internet bool
	// Whether "Just use Wi-Fi" is offered: the internet is set up for the Wi-Fi.
	OffersWifi bool
	// Whether the robot can be reached, and why not.
	Robot      bool
	RobotWhy   string
	RobotCode  bool
	RobotTeam  int
	RobotDoor  string
	RobotAt    string
	FmsRunning bool
}

// Visit says how things stand for the device at ip, whose browser holds cookie.
func (access *LoginAccess) Visit(ip, cookie string) AccessVisit {
	controller := access.controller
	settings := access.settings()
	visit := AccessVisit{FieldName: controller.Profile.FieldName, RobotDoor: settings.robotDoor(),
		RobotTeam: controller.Profile.RobotRadio.TeamNumber, OffersWifi: controller.Profile.Internet.Router != "" &&
			controller.Profile.Internet.Wifi, FmsRunning: controller.State().Fms.Running}
	visit.RobotAt = robotAddress(visit.RobotTeam, 2)
	access.touch(ip)
	pass := access.pass(ip, false)
	controller.mutex.Lock()
	on := controller.internetOn
	controller.mutex.Unlock()
	if pass == nil {
		return visit
	}
	visit.Internet = on && controller.InternetAllowed(net.ParseIP(ip))
	visit.SignedIn, visit.WifiOnly = !pass.wifiOnly, pass.wifiOnly
	visit.Person, visit.Until = pass.person(), pass.until
	visit.SameBrowser = pass.hasCookie(cookie)
	if visit.SignedIn && settings.Robot {
		_, err := access.relay.check(ip, robotWebPort, 2)
		visit.Robot = err == nil
		if err != nil {
			visit.RobotWhy = capitalize(err.Error()) + "."
		}
		visit.RobotCode = pass.may(permRobotCode)
	}
	return visit
}

func (pass *accessPass) hasCookie(cookie string) bool {
	return pass.cookie != "" && subtle.ConstantTimeCompare([]byte(pass.cookie), []byte(cookie)) == 1
}

// newDevice checks that a device can be told apart at all, and returns its MAC address.
func (access *LoginAccess) newDevice(ip string) (string, error) {
	if !access.settings().On {
		return "", errors.New("signing in is switched off at the field")
	}
	if access.isEquipment(ip) || !access.onFieldNetwork(ip) {
		return "", errors.New("sign in on a device that is on the field's own Wi-Fi or switch")
	}
	mac := access.macOf(ip)
	if mac == "" {
		return "", errors.New("the field cannot tell your device apart yet; try again in a few seconds")
	}
	return mac, nil
}

// JustWifi lets a device use the Wi-Fi's internet and nothing of the field.
func (access *LoginAccess) JustWifi(ip, device string) error {
	mac, err := access.newDevice(ip)
	if err != nil {
		return err
	}
	now := time.Now()
	err = access.set(&accessPass{address: ip, mac: mac, device: device, wifiOnly: true, since: now, seen: now,
		until: now.Add(access.settings().duration())})
	if err == nil {
		access.note(ip, "%s chose Wi-Fi only", cmp.Or(device, "A device"))
	}
	return err
}

// ErrTooManySignIns is an address that got the password wrong too often.
var ErrTooManySignIns = errors.New("too many wrong passwords; wait a minute, then try again")

const (
	signInFailures = 5
	signInWindow   = time.Minute
)

// SignIn signs a device in with an account of this field, and returns the cookie for its browser.
func (access *LoginAccess) SignIn(ctx context.Context, ip, device, username, password string) (string, error) {
	mac, err := access.newDevice(ip)
	if err != nil {
		return "", err
	}
	access.mutex.Lock()
	recent := slices.DeleteFunc(access.failures[ip], func(at time.Time) bool { return time.Since(at) > signInWindow })
	access.failures[ip] = recent
	blocked := len(recent) >= signInFailures
	if !blocked {
		// Counted before Galaxia answers, so that many at once do not get more tries.
		access.failures[ip] = append(recent, time.Now())
	}
	if len(access.failures) > maxPasses {
		access.failures = map[string][]time.Time{}
	}
	access.mutex.Unlock()
	if blocked {
		return "", ErrTooManySignIns
	}
	// Checking a password is slow on purpose; a crowd at the door must not keep Galaxia busy.
	select {
	case access.signIns <- struct{}{}:
		defer func() { <-access.signIns }()
	case <-ctx.Done():
		return "", ctx.Err()
	}
	status, data, err := access.fms(ctx, http.MethodPost, "/api/v1/auth/login", "", ip,
		map[string]string{"username": username, "password": password, "device": cmp.Or(device, "Device") + " on the Wi-Fi"})
	if err != nil {
		return "", errors.New("signing in does not work right now, because Galaxia FMS is not running")
	}
	var answer struct {
		Token   string        `json:"token"`
		Account accessAccount `json:"account"`
		Error   string        `json:"error"`
	}
	readErr := json.Unmarshal(data, &answer)
	switch {
	case status == http.StatusNotFound || status == http.StatusMethodNotAllowed:
		return "", errors.New("this field's Galaxia FMS has no accounts yet; it needs the version that has them")
	case status/100 != 2:
		return "", errors.New(cmp.Or(answer.Error, "Galaxia FMS did not take the sign-in"))
	case readErr != nil || answer.Token == "":
		return "", errors.New("Galaxia FMS's answer could not be read; it may be another version than the field app")
	}
	access.mutex.Lock()
	delete(access.failures, ip)
	access.mutex.Unlock()
	secret := make([]byte, 24)
	if _, err = rand.Read(secret); err != nil {
		return "", err
	}
	now := time.Now()
	pass := &accessPass{address: ip, mac: mac, device: device, token: answer.Token, cookie: hex.EncodeToString(secret),
		since: now, seen: now, until: now.Add(access.settings().duration())}
	pass.take(answer.Account)
	if err = access.set(pass); err != nil {
		go access.forgetToken(answer.Token)
		return "", err
	}
	access.mutex.Lock()
	delete(access.refused, ip)
	access.mutex.Unlock()
	access.note(ip, "%s signed in on %s", pass.person(), cmp.Or(device, "a device"))
	return pass.cookie, nil
}

// accessAccount is the part of Galaxia's account this uses.
type accessAccount struct {
	Username    string   `json:"username"`
	Name        string   `json:"name"`
	Role        string   `json:"role"`
	Team        int      `json:"team"`
	Permissions []string `json:"permissions"`
}

func (pass *accessPass) take(account accessAccount) {
	pass.username, pass.name, pass.team = account.Username, account.Name, account.Team
	pass.permissions = account.Permissions
	if account.Role == "team" && account.Team == 0 {
		// A team's account without its team has no robot of its own.
		pass.permissions = slices.DeleteFunc(slices.Clone(account.Permissions), func(permission string) bool {
			return permission == permRobot || permission == permRobotCode
		})
	}
}

// SignOut ends a device's sign-in. Only the browser that signed in may, or anyone on the device for Wi-Fi only.
func (access *LoginAccess) SignOut(ip, cookie string) error {
	pass := access.pass(ip, false)
	if pass == nil {
		return nil
	}
	if !pass.wifiOnly && !pass.hasCookie(cookie) {
		return errors.New("sign out in the browser or app you signed in with")
	}
	access.end(pass, "%s signed out", pass)
	return nil
}

// GalaxiaLink is a page address in Galaxia that opens signed in, once, for the browser that signed in here.
func (access *LoginAccess) GalaxiaLink(ctx context.Context, ip, cookie string) (string, error) {
	pass := access.pass(ip, true)
	if pass == nil || !pass.hasCookie(cookie) {
		return "/", nil
	}
	status, data, err := access.fms(ctx, http.MethodPost, "/api/v1/auth/web-session", pass.token, ip,
		map[string]string{"path": "/"})
	if err != nil {
		return "", errors.New("Galaxia FMS is not running")
	}
	var answer struct {
		Url string `json:"url"`
	}
	if status/100 != 2 || json.Unmarshal(data, &answer) != nil || !strings.HasPrefix(answer.Url, "/") ||
		strings.HasPrefix(answer.Url, "//") {
		return "/", nil // Galaxia's own page then asks for the sign-in.
	}
	return answer.Url, nil
}

// fms asks Galaxia something as the holder of token, or for the device at address before it has one. Galaxia sees every
// request come from this computer, so it is told which device it is for; it believes that because of the app's token.
func (access *LoginAccess) fms(ctx context.Context, method, path, token, address string, body any) (int, []byte,
	error) {
	settings := access.controller.Profile.FmsAccess()
	var reader io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return 0, nil, err
		}
		reader = bytes.NewReader(data)
	}
	fms := NewFms(settings)
	request, err := http.NewRequestWithContext(ctx, method, fms.Url+path, reader)
	if err != nil {
		return 0, nil, err
	}
	request.Header.Set("Accept", "application/json")
	if body != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		request.Header.Set("Authorization", "Bearer "+token)
	}
	if address != "" && settings.Token != "" {
		request.Header.Set("X-Galaxia-Device", address)
		request.Header.Set("X-Galaxia-Field-Token", settings.Token)
	}
	response, err := fms.Client.Do(request)
	if err != nil {
		return 0, nil, err
	}
	defer response.Body.Close()
	data, err := io.ReadAll(io.LimitReader(response.Body, 1<<20))
	return response.StatusCode, data, err
}

// The upkeep.

// Run serves the sign-in page and keeps the sign-ins true to Galaxia until ctx ends.
func (access *LoginAccess) Run(ctx context.Context) {
	if access.controller.Simulated {
		// The pretend field has no addresses to serve on: only the panel is shown.
		return
	}
	defer access.Close()
	go access.servePage(ctx)
	go access.keepPorts(ctx)
	var checked time.Time
	for {
		access.relay.keep(ctx)
		if time.Since(checked) >= accessCheckInterval {
			if access.settings().On {
				access.checkGalaxia(ctx)
			} else if access.controller.Profile.Key == "" {
				_, _ = access.galaxiaDevices(ctx) // For who may change the field.
			}
			checked = time.Now()
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(500 * time.Millisecond):
		}
	}
}

// keepPorts reads the switch once a minute while devices are sent to the sign-in page.
func (access *LoginAccess) keepPorts(ctx context.Context) {
	for {
		wait := 2 * time.Second
		if settings := access.settings(); settings.On && settings.Welcome {
			access.readPorts(ctx)
			wait = time.Minute
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
	}
}

// Close shuts the way to the robot and takes this computer's extra addresses off again.
func (access *LoginAccess) Close() {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	access.relay.shut(ctx, "the field app is closing")
}

// checkGalaxia ends the sign-ins that Galaxia no longer knows, takes over changed permissions, and lets in the devices
// somebody is signed in to Galaxia from. While Galaxia does not answer, everything stays as it is until its end time.
func (access *LoginAccess) checkGalaxia(ctx context.Context) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	passes := access.all()
	for _, pass := range passes {
		if current := access.pass(pass.address, false); current == nil || current.id != pass.id || pass.token == "" {
			continue
		}
		status, data, err := access.fms(ctx, http.MethodGet, "/api/v1/auth", pass.token, pass.address, nil)
		if err != nil {
			break
		}
		var answer struct {
			Account *accessAccount `json:"account"`
		}
		switch {
		case status == http.StatusUnauthorized || status == http.StatusForbidden:
			access.end(pass, "%s was signed out in Galaxia", pass)
		case status == http.StatusOK && json.Unmarshal(data, &answer) == nil:
			if answer.Account == nil {
				access.end(pass, "%s was signed out in Galaxia", pass)
				continue
			}
			access.mutex.Lock()
			if current := access.passes[pass.address]; current != nil && current.id == pass.id {
				current.take(*answer.Account)
			}
			access.mutex.Unlock()
		}
	}
	access.takeGalaxiaDevices(ctx, passes)
	access.relay.sweep()
}

// all returns a copy of every sign-in.
func (access *LoginAccess) all() []*accessPass {
	access.mutex.Lock()
	defer access.mutex.Unlock()
	passes := make([]*accessPass, 0, len(access.passes))
	for _, pass := range access.passes {
		copied := *pass
		passes = append(passes, &copied)
	}
	return passes
}

// galaxiaDevice is a device somebody is signed in to Galaxia from.
type galaxiaDevice struct {
	accessAccount
	Address    string    `json:"address"`
	LastSeenAt time.Time `json:"lastSeenAt"`
}

// galaxiaDevices asks Galaxia for them, and says in plain words why it could not.
func (access *LoginAccess) galaxiaDevices(ctx context.Context) (devices []galaxiaDevice, problem string) {
	status, data, err := access.fms(ctx, http.MethodGet, "/api/v1/auth/devices",
		access.controller.Profile.FmsAccess().Token, "", nil)
	var answer struct {
		Devices []galaxiaDevice `json:"devices"`
	}
	switch {
	case err != nil:
		problem = "Galaxia FMS is not running, so nobody can sign in. Wi-Fi only still works."
	case status == http.StatusNotFound:
		problem = "This Galaxia FMS has no accounts yet: it needs the version that has them."
	case status == http.StatusUnauthorized || status == http.StatusForbidden:
		problem = "Galaxia FMS did not take the field app's token: make a new admin API token and put it on Setup."
	case status != http.StatusOK || json.Unmarshal(data, &answer) != nil:
		problem = "Galaxia FMS did not say who is signed in."
	}
	access.pair(answer.Devices)
	return answer.Devices, problem
}

func (access *LoginAccess) takeGalaxiaDevices(ctx context.Context, passes []*accessPass) {
	devices, problem := access.galaxiaDevices(ctx)
	access.mutex.Lock()
	access.fmsError = problem
	access.mutex.Unlock()
	if problem != "" {
		return
	}
	// The newest sign-in of an address counts: a shared tablet can have several.
	newest := map[string]galaxiaDevice{}
	for _, device := range devices {
		if seen, ok := newest[device.Address]; !ok || device.LastSeenAt.After(seen.LastSeenAt) {
			newest[device.Address] = device
		}
	}
	for _, pass := range passes {
		if device, ok := newest[pass.address]; pass.token == "" && !pass.wifiOnly &&
			(!ok || !strings.EqualFold(device.Username, pass.username)) {
			access.end(pass, "%s signed out of Galaxia", pass)
		}
	}
	for address, device := range newest {
		if access.isEquipment(address) || !access.onFieldNetwork(address) {
			continue
		}
		access.mutex.Lock()
		pass, taken := access.passes[address], access.taken[address]
		refused := strings.EqualFold(access.refused[address], device.Username)
		if pass != nil && pass.token == "" && !pass.wifiOnly {
			pass.take(device.accessAccount)
			if device.LastSeenAt.After(pass.seen) {
				pass.seen = device.LastSeenAt
			}
		}
		present := pass != nil && !pass.wifiOnly
		older := pass != nil && device.LastSeenAt.Before(pass.since)
		access.mutex.Unlock()
		if present || older || refused || !device.LastSeenAt.After(taken) ||
			time.Since(device.LastSeenAt) > robotIdleLimit {
			continue
		}
		mac := access.macOf(address)
		if mac == "" {
			continue
		}
		added := &accessPass{address: address, mac: mac, since: time.Now(), seen: device.LastSeenAt}
		added.take(device.accessAccount)
		if access.set(added) == nil {
			access.note(address, "%s is signed in to Galaxia", added.person())
		}
	}
}

// servePage serves the sign-in page on the field address while access is on, and closes connections to the secure
// port at once, so that a browser that tries https first does not wait for it.
func (access *LoginAccess) servePage(ctx context.Context) {
	server := &http.Server{Handler: access.Page, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 20 * time.Second,
		IdleTimeout: 30 * time.Second, MaxHeaderBytes: 32 << 10}
	var page, secure net.Listener
	closeAll := func() {
		for _, listener := range []net.Listener{page, secure} {
			if listener != nil {
				_ = listener.Close()
			}
		}
		page, secure = nil, nil
		access.setPage(false, "")
	}
	defer closeAll()
	for {
		own, _, _ := access.controller.Profile.fieldAddressing()
		wanted := net.JoinHostPort(own, strconv.Itoa(access.pagePort))
		switch {
		case !access.settings().On || own == "":
			if page != nil {
				closeAll()
				_ = access.controller.Hardware.SetAccessFirewall(ctx, false)
			}
		case page == nil || page.Addr().String() != wanted || !hasAddress(own):
			closeAll()
			listener, err := net.Listen("tcp4", wanted)
			if err != nil {
				access.setPage(false, fmt.Sprintf("The sign-in page cannot open on %s: %v. Another program may use the "+
					"port, or the field cable is out.", wanted, err))
				break
			}
			page = listener
			if err = access.controller.Hardware.SetAccessFirewall(ctx, true); err != nil {
				access.setPage(true, "The firewall was not opened for the sign-in page: "+err.Error())
			} else {
				access.setPage(true, "")
			}
			go func() { _ = server.Serve(listener) }()
			if secure, err = net.Listen("tcp4", net.JoinHostPort(own, strconv.Itoa(access.securePort))); err != nil {
				secure = nil
			} else {
				go refuseAll(secure)
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Second):
		}
	}
}

func refuseAll(listener net.Listener) {
	for {
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		if tcp, ok := conn.(*net.TCPConn); ok {
			_ = tcp.SetLinger(0)
		}
		_ = conn.Close()
	}
}

func (access *LoginAccess) setPage(open bool, problem string) {
	access.mutex.Lock()
	defer access.mutex.Unlock()
	access.pageOpen, access.pageError = open, problem
}

// The field app's own panel.

// AccessRequest is one change from the panel.
type AccessRequest struct {
	// settings (On, Welcome, Robot, Hours), signout (Address), signoutall, exempt (Mac, Name), unexempt (Mac),
	// removekey (Key) or control (Mac: that computer may change the field from now on). Empty only reads.
	Action  string `json:"action"`
	On      bool   `json:"on"`
	Welcome bool   `json:"welcome"`
	Robot   bool   `json:"robot"`
	Hours   int    `json:"hours"`
	Address string `json:"address"`
	Mac     string `json:"mac"`
	Name    string `json:"name"`
	Key     string `json:"key"`
}

// AccessView is what the panel shows.
type AccessView struct {
	Settings AccessSettings `json:"settings"`
	Hours    int            `json:"hours"`
	Names    []string       `json:"names"`
	Address  string         `json:"address"`
	// What does not go well, in plain words.
	Problems []string `json:"problems"`
	// The way to the robot: open, or why not.
	RobotOpen bool           `json:"robotOpen"`
	RobotWhy  string         `json:"robotWhy"`
	RobotTeam int            `json:"robotTeam"`
	Devices   []AccessDevice `json:"devices"`
	Waiting   []AccessDevice `json:"waiting"`
	// Computers that asked to change the field and may not.
	Wanting []AccessDevice `json:"wanting"`
	Keys    []RobotKeyView `json:"keys"`
	Log     []AccessEvent  `json:"log"`
}

// AccessDevice is a device on the panel.
type AccessDevice struct {
	Address     string    `json:"address"`
	Mac         string    `json:"mac"`
	Device      string    `json:"device"`
	Person      string    `json:"person"`
	WifiOnly    bool      `json:"wifiOnly"`
	Robot       bool      `json:"robot"`
	RobotCode   bool      `json:"robotCode"`
	Until       time.Time `json:"until"`
	Connections int       `json:"connections"`
}

// Change does what the panel asks and returns how things are afterwards.
func (access *LoginAccess) Change(ctx context.Context, request AccessRequest) (*AccessView, error) {
	settings := access.settings()
	switch request.Action {
	case "":
	case "settings":
		starting := request.On && request.Welcome && !(settings.On && settings.Welcome)
		settings.On, settings.Welcome, settings.Robot, settings.Hours = request.On, request.Welcome, request.Robot,
			request.Hours
		if starting {
			access.exemptPresent(ctx, settings.NoSignIn)
		}
		if err := access.controller.Profile.setAccessSettings(settings); err != nil {
			return nil, err
		}
		if !settings.On || !settings.Robot {
			access.relay.shut(ctx, "it is switched off")
		}
		if !settings.On {
			access.endAll("Access by login was switched off")
		}
		access.controller.configureDns()
	case "signout":
		if pass := access.pass(request.Address, false); pass != nil {
			if pass.token == "" && !pass.wifiOnly {
				access.mutex.Lock()
				access.refused[pass.address] = pass.username
				access.mutex.Unlock()
			}
			access.end(pass, "%s was signed out at the field", pass)
		}
	case "signoutall":
		// Whoever is signed in to Galaxia would come back at the next look, so the way to the robot closes too.
		settings.Robot = false
		if err := access.controller.Profile.setAccessSettings(settings); err != nil {
			return nil, err
		}
		access.relay.shut(ctx, "it is switched off")
		access.endAll("Everybody was signed out at the field")
	case "exempt", "unexempt":
		mac := NormalizeMac(request.Mac)
		if mac == "" {
			return nil, errors.New("that is not a MAC address")
		}
		delete(settings.NoSignIn, mac)
		if request.Action == "exempt" {
			name := []rune(strings.TrimSpace(request.Name))
			settings.NoSignIn[mac] = cmp.Or(string(name[:min(len(name), 60)]), Vendor(mac), "Device")
		}
		if err := access.controller.Profile.setAccessSettings(settings); err != nil {
			return nil, err
		}
	case "removekey":
		if err := access.relay.removeKey(request.Key); err != nil {
			return nil, err
		}
	case "control":
		if err := access.letControl(ctx, request.Mac); err != nil {
			return nil, err
		}
	default:
		return nil, fmt.Errorf("unknown action %q", request.Action)
	}
	return access.view(), nil
}

func (access *LoginAccess) endAll(why string) {
	for _, pass := range access.all() {
		access.end(pass, "%s", why)
	}
}

// exemptPresent spares what is on the network now, but for phones, from the sign-in page: nothing that works when it is
// switched on may stop.
func (access *LoginAccess) exemptPresent(ctx context.Context, exempt map[string]string) {
	for _, node := range access.controller.RefreshNetwork(ctx).Nodes {
		mac := NormalizeMac(node.Mac)
		if mac == "" || node.Kind == "phone" || strings.HasPrefix(Vendor(mac), "private address") {
			continue
		}
		if _, have := exempt[mac]; !have {
			exempt[mac] = cmp.Or(node.Name, Vendor(mac), "Device")
		}
	}
}

func (access *LoginAccess) view() *AccessView {
	profile := access.controller.Profile
	settings := access.settings()
	own, _, _ := profile.fieldAddressing()
	view := &AccessView{Settings: settings, Hours: int(settings.duration() / time.Hour), Address: own,
		Names: []string{FieldLocalName, FieldName}, RobotTeam: profile.RobotRadio.TeamNumber, Problems: []string{},
		Devices: []AccessDevice{}, Waiting: []AccessDevice{},
		Wanting: []AccessDevice{}, Log: []AccessEvent{}, Keys: access.relay.keyViews()}
	_, err := access.relay.gate()
	view.RobotOpen = err == nil
	if err != nil {
		view.RobotWhy = capitalize(err.Error()) + "."
	}
	counts := access.relay.counts()
	access.mutex.Lock()
	for _, pass := range access.passes {
		view.Devices = append(view.Devices, AccessDevice{Address: pass.address, Mac: pass.mac, Device: pass.device,
			Person: pass.person(), WifiOnly: pass.wifiOnly, Robot: pass.may(permRobot),
			RobotCode: pass.may(permRobot) && pass.may(permRobotCode), Until: pass.until,
			Connections: counts[pass.address]})
	}
	for address, at := range access.waiting {
		if time.Since(at) < 10*time.Minute {
			view.Waiting = append(view.Waiting, AccessDevice{Address: address})
		}
	}
	for address, at := range access.wanting {
		// A driver station app with a key is let in by that, which is surer than its address.
		if time.Since(at) < 10*time.Minute && !access.controller.hasStation(address) {
			view.Wanting = append(view.Wanting, AccessDevice{Address: address})
		}
	}
	for i := len(access.log) - 1; i >= 0 && len(view.Log) < 50; i-- {
		view.Log = append(view.Log, access.log[i])
	}
	pageError, fmsError := access.pageError, access.fmsError
	access.mutex.Unlock()
	for _, devices := range [][]AccessDevice{view.Waiting, view.Wanting} {
		for i := range devices {
			devices[i].Mac = access.macOf(devices[i].Address)
			devices[i].Device = Vendor(devices[i].Mac)
		}
	}
	byAddress := func(a, b AccessDevice) int {
		return bytes.Compare(net.ParseIP(a.Address).To16(), net.ParseIP(b.Address).To16())
	}
	slices.SortFunc(view.Devices, byAddress)
	slices.SortFunc(view.Waiting, byAddress)
	slices.SortFunc(view.Wanting, byAddress)
	if settings.On {
		for _, problem := range append([]string{pageError, fmsError}, access.relay.problems()...) {
			if problem != "" {
				view.Problems = append(view.Problems, problem)
			}
		}
		if settings.Welcome && !access.controller.Simulated && !access.controller.dns.View().Listening {
			view.Problems = append(view.Problems, "This computer does not answer name lookups yet, so nobody is sent to "+
				"the sign-in page by itself: "+cmp.Or(access.controller.dns.View().Error, "wait a few seconds")+".")
		}
	}
	return view
}
