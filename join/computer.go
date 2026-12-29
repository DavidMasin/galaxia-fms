package join

import (
	"bytes"
	"cmp"
	"context"
	"crypto/ed25519"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/DavidMasin/galaxia-fms/guard"
	"io"
	"log"
	"net"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"sync"
	"time"
)

// How often the field is asked: often while somebody waits for an answer.
const (
	defaultEvery = 5 * time.Second
	askingEvery  = 2 * time.Second
	robotTimeout = 1200 * time.Millisecond
	// How long the address stays when the field app has stopped answering while the computer is still on its network.
	// The field app may be closed or updated while people work with the robot.
	quietLimit = 30 * time.Minute
)

// Addresses gives an adapter of this computer another address and takes it off again. An address given is gone after a
// restart, and leaves alone how the adapter gets its first one. Add returns ErrTaken, with nothing changed, when another
// computer answers to the address.
type Addresses interface {
	Add(adapter net.Interface, address netip.Prefix) error
	Remove(adapter net.Interface, address netip.Prefix) error
	// Lost says that an address which was added turned out later to be another computer's, so that it does not work here.
	Lost(adapter net.Interface, address netip.Prefix) bool
}

// Status is how things stand, for the page on this computer.
type Status struct {
	At   time.Time `json:"at"`
	Name string    `json:"name"`
	// The kind of system, as Go calls it: windows, darwin or linux.
	System string `json:"system"`
	// Whether the field answers, and otherwise why it may not.
	Found   bool   `json:"found"`
	Problem string `json:"problem"`
	// Asking, In or Out; empty when the field has not answered.
	State string `json:"state"`
	Code  string `json:"code"`
	// The key of the field that answers, and whether a person here confirmed its code. Replaced says that another field was
	// confirmed before.
	Key       []byte `json:"key"`
	Confirmed bool   `json:"confirmed"`
	Replaced  bool   `json:"replaced"`
	Field     string `json:"field"`
	Team      int    `json:"team"`
	// Its driver station app's key: that app shows the code, for both.
	Station string `json:"station"`
	// This program's own key, as the field knows it.
	Id string `json:"id"`
	// The address this computer has on the robot's network, and whether it was there before this program.
	Address string     `json:"address"`
	Own     bool       `json:"own"`
	Network string     `json:"network"`
	Why     string     `json:"why"`
	List    string     `json:"list"`
	Until   *time.Time `json:"until"`
	Ending  *Ending    `json:"ending"`
	// Asking for more time: "" while there is nothing to ask for, "can", or "asked" once the field has the wish.
	More string `json:"more"`
	// The robot takes code, and its program answers dashboards.
	Deploy    bool `json:"deploy"`
	Dashboard bool `json:"dashboard"`
	// What was tried on the way to the robot, once this computer has an address there.
	Checks []Check `json:"checks"`
	// While it waits: since when, and who can say yes, in words.
	Since *time.Time `json:"since"`
	Asked string     `json:"asked"`
}

// given is an address this program put on an adapter, kept so that it can be taken off after a restart of the program.
type given struct {
	Adapter string `json:"adapter"`
	Address string `json:"address"`
	// The computer's own address on the field's network then: with another one it may be somewhere else.
	Own string `json:"own"`
}

type kept struct {
	Seed string `json:"seed"`
	// The key of the field that a person at this computer confirmed.
	Field   []byte `json:"field,omitempty"`
	Station string `json:"station,omitempty"`
	// Where the field app is, when that is not guard.DefaultField.
	Address string `json:"address,omitempty"`
	Given   *given `json:"given,omitempty"`
}

// Computer is the program on one computer.
type Computer struct {
	Every time.Duration
	// Opens a connection to the robot; the tests replace it.
	Dial func(ctx context.Context, address string) error
	// Asks a computer whether it is there, and which address this one would send from to it; the tests replace both.
	Ping      func(ctx context.Context, address string) bool
	sendsFrom func(address string) string

	addresses Addresses
	// This computer's adapters and their addresses; the tests have their own.
	adapters func() ([]net.Interface, error)
	prefixes func(net.Interface) []netip.Prefix
	field    string
	folder   string
	client   *http.Client
	key      ed25519.PrivateKey
	kept     kept
	session  string
	count    int64
	// Addresses that turned out to be taken, and when the field last answered.
	taken    []string
	answered time.Time

	hurry   chan struct{}
	leaving chan chan error
	mutex   sync.Mutex
	// What a person confirmed and the next step takes.
	confirmed []byte
	again     bool
	// The end that somebody here was shown; see ending.go.
	sawEnd time.Time
	// The end past which somebody here asked to stay.
	moreThan time.Time
	left     bool
	status   Status
}

// New reads what the program keeps in a folder, and makes its key the first time. The folder must be closed to everybody
// but the system.
func New(folder, field string, addresses Addresses) (*Computer, error) {
	if err := os.MkdirAll(folder, 0o700); err != nil {
		return nil, err
	}
	// The field is on this very network: never through a proxy, and nowhere it might send us on to.
	client := &http.Client{Timeout: 4 * time.Second, Transport: &http.Transport{Proxy: nil},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	computer := &Computer{Every: defaultEvery, Dial: dialRobot, Ping: ping, sendsFrom: sendsFrom, addresses: addresses, folder: folder, client: client,
		hurry: make(chan struct{}, 1), leaving: make(chan chan error), adapters: net.Interfaces, prefixes: prefixes}
	data, err := os.ReadFile(computer.path())
	if err == nil {
		err = json.Unmarshal(data, &computer.kept)
	}
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("%s does not read: %w", computer.path(), err)
	}
	seed, err := hex.DecodeString(computer.kept.Seed)
	if err != nil || len(seed) != ed25519.SeedSize {
		_, private, err := ed25519.GenerateKey(nil)
		if err != nil {
			return nil, err
		}
		seed, computer.kept.Seed = private.Seed(), hex.EncodeToString(private.Seed())
	}
	computer.key = ed25519.NewKeyFromSeed(seed)
	computer.field = cmp.Or(field, computer.kept.Address, guard.DefaultField)
	return computer, computer.save()
}

func (computer *Computer) path() string { return filepath.Join(computer.folder, "join.json") }

func (computer *Computer) save() error {
	data, err := json.MarshalIndent(computer.kept, "", "  ")
	if err != nil {
		return err
	}
	if err = os.WriteFile(computer.path()+".new", data, 0o600); err != nil {
		return err
	}
	return os.Rename(computer.path()+".new", computer.path())
}

// Status is how things stand now.
func (computer *Computer) Status() Status {
	computer.mutex.Lock()
	defer computer.mutex.Unlock()
	return computer.status
}

// Confirm says that a person at this computer saw the field with this key show the same code, so that this computer
// follows that field from then on. It has to be the one that answers now.
func (computer *Computer) Confirm(key []byte) error {
	computer.mutex.Lock()
	defer computer.mutex.Unlock()
	if len(key) != ed25519.PublicKeySize || !bytes.Equal(key, computer.status.Key) {
		return errors.New("another computer answers in the field's place than a moment ago: compare the codes again")
	}
	computer.confirmed = bytes.Clone(key)
	select {
	case computer.hurry <- struct{}{}:
	default:
	}
	return nil
}

// AskAgain asks the field once more to be let in, after it said no.
func (computer *Computer) AskAgain() {
	computer.mutex.Lock()
	defer computer.mutex.Unlock()
	computer.askForMore()
	computer.again = true
	select {
	case computer.hurry <- struct{}{}:
	default:
	}
}

func (computer *Computer) takeConfirmation() {
	computer.mutex.Lock()
	key := computer.confirmed
	computer.confirmed = nil
	computer.mutex.Unlock()
	if key == nil || bytes.Equal(key, computer.kept.Field) {
		return
	}
	computer.giveBack("this computer follows another field now")
	computer.kept.Field = key
	if err := computer.save(); err != nil {
		log.Printf("Could not keep the state: %v", err)
	}
}

// Prepare is for putting the program on a computer, while it does not run: where the field app is, or "" for the usual
// address, and the key of the driver station app on the computer, or "".
// The field has to be confirmed anew, which is the way to follow a field computer that was replaced.
func Prepare(folder, field, station string) error {
	computer, err := New(folder, field, nil)
	if err != nil {
		return err
	}
	computer.kept.Field, computer.kept.Address, computer.kept.Station = nil, field, station
	return computer.save()
}

// Clear takes off the address that a program which ended left on this computer.
func Clear(folder string, addresses Addresses) error {
	computer, err := New(folder, "", addresses)
	if err != nil {
		return err
	}
	if computer.giveBack("this program is taken off"); computer.kept.Given != nil {
		return errors.New("the address " + computer.kept.Given.Address + " could not be taken off: restart this computer")
	}
	return nil
}

// Run goes on until ctx ends, and gives the address back then.
func (computer *Computer) Run(ctx context.Context) {
	defer computer.giveBack("this program ended")
	for {
		status := computer.step(ctx)
		if ctx.Err() != nil {
			return
		}
		wait := computer.Every
		if status.State == Asking || status.Network == Open && status.Address == "" {
			// Somebody waits, or the next address has to be tried.
			wait = min(wait, askingEvery)
		}
		select {
		case <-ctx.Done():
			return
		case <-computer.hurry:
		case done := <-computer.leaving:
			err := computer.leave(ctx)
			if done <- err; err == nil {
				return
			}
		case <-time.After(wait):
		}
	}
}

// step asks the field once, does what follows, and tries the robot.
func (computer *Computer) step(ctx context.Context) Status {
	computer.takeConfirmation()
	status := Status{At: time.Now(), System: runtime.GOOS, Station: computer.kept.Station,
		Id: guard.KeyId(computer.key.Public().(ed25519.PublicKey))}
	status.Name, _ = os.Hostname()
	last := computer.Status()
	adapter, own := computer.wayToField()
	if adapter == nil {
		computer.giveBack("this computer left the field's network")
		computer.taken, computer.session = nil, ""
		status.Problem = "This computer is not on the field's network. Join the field's Wi-Fi, or plug a cable into the " +
			"field's switch."
		return computer.note(status)
	}
	if mine := computer.kept.Given; mine != nil && mine.Own != own.String() {
		computer.giveBack("this computer may be on another network")
		last, computer.session = Status{}, ""
	}
	hello := Hello{Name: status.Name, System: runtime.GOOS, Mac: adapter.HardwareAddr.String(), Address: last.Address,
		Robot: last.Deploy, Problem: last.Problem, Confirmed: len(computer.kept.Field) > 0, Taken: computer.taken,
		Station: computer.kept.Station, EndSeen: computer.endSeen(), More: computer.wishForMore()}
	computer.mutex.Lock()
	hello.Again, computer.again = computer.again, false
	computer.mutex.Unlock()
	var answer Answer
	var field ed25519.PublicKey
	var err error
	// The first question says nothing of this computer: who answers it decides whether there is a second. At home another
	// computer may have the field computer's address.
	for try := 0; try < 3 && err == nil && answer.State == ""; try++ {
		question := hello
		if computer.session == "" {
			question = Hello{}
		}
		answer, field, err = computer.ask(ctx, question)
		if err == nil && len(computer.kept.Field) > 0 && !bytes.Equal(field, computer.kept.Field) {
			computer.session = ""
			break
		}
	}
	if err != nil {
		computer.session = ""
	}
	other := err == nil && len(computer.kept.Field) > 0 && !bytes.Equal(field, computer.kept.Field)
	if err == nil && answer.State == "" && !other {
		err = errors.New("the field app did not take this computer's word yet; it is asked again")
	}
	if err == nil {
		status.Found, status.Key = true, field
		status.Code = guard.Code(computer.key.Public().(ed25519.PublicKey), field)
		status.Field, status.Team, status.State = answer.Field, answer.Team, answer.State
		status.Confirmed, status.Replaced = bytes.Equal(field, computer.kept.Field), other
	}
	switch {
	case err == nil && status.Confirmed:
		computer.answered = time.Now()
		status.Network, status.Why, status.List, status.Until = answer.Network, answer.Why, answer.List, answer.Until
		status.Ending, status.More = answer.Ending, answer.Ending.more()
		status.Asked, status.Since = answer.Asked, answer.Since
	case err == nil && status.Replaced:
		// Another computer has the field computer's address, as may be at home: nothing of the field's stays.
		computer.giveBack("another field answers")
		return computer.note(status)
	case err == nil:
		// Whoever has the field's address now could have answered, so nothing it says is done yet.
		computer.giveBack("nobody here has confirmed the field's code")
		status.Why, status.Asked, status.Since = answer.Why, answer.Asked, answer.Since
		return computer.note(status)
	default:
		// The field app may only be starting again, so whoever is at work with the robot goes on for a while.
		status.Problem = capital(err.Error()) + "."
		status.Key, status.Code = last.Key, last.Code
		status.Confirmed, status.Replaced = last.Confirmed, last.Replaced
		status.Field, status.Team = last.Field, last.Team
		if time.Since(computer.answered) > quietLimit || last.Address == "" ||
			last.stopsAt() != nil && !time.Now().Before(*last.stopsAt()) {
			computer.giveBack("the field does not answer")
			return computer.note(status)
		}
		// Its own field said this last.
		status.State, status.Network = In, Unknown
		status.List, status.Until, status.Ending, status.More = last.List, last.Until, last.Ending, last.More
	}
	address := last.Address
	if status.Network != Unknown || err == nil && status.Confirmed {
		address = answer.Address
	}
	switch {
	case status.State != In:
		computer.giveBack("the field has not let this computer in")
	case status.Network == Closed:
		computer.giveBack("the robot's network is closed")
	default:
		status.Address, status.Own, err = computer.keepAddress(adapter, own, address,
			status.Team, status.Network)
		if err != nil {
			status.Problem = capital(err.Error()) + "."
		}
	}
	if status.Address != "" {
		saw := computer.tryRobot(ctx, status.Team)
		status.Deploy, status.Dashboard, status.Checks = saw.deploy, saw.dashboard, append(checks(status, saw), computer.leftOver()...)
	}
	return computer.note(status)
}

func (computer *Computer) note(status Status) Status {
	computer.mutex.Lock()
	defer computer.mutex.Unlock()
	last := computer.status
	if last.State != status.State || last.Problem != status.Problem || last.Address != status.Address ||
		last.Network != status.Network || last.Deploy != status.Deploy {
		log.Printf("State %q, robot's network %q, address %q, robot %v, problem %q", status.State, status.Network,
			status.Address, status.Deploy, status.Problem)
	}
	computer.status = status
	return status
}

// wayToField is the adapter that is on the field's network, with its address there. One that reaches the field through
// a router, as on a station's port, is not on it: the robot's network is another one there.
func (computer *Computer) wayToField() (*net.Interface, netip.Prefix) {
	host, _, err := net.SplitHostPort(computer.field)
	if err != nil {
		return nil, netip.Prefix{}
	}
	field, err := netip.ParseAddr(host)
	if err != nil {
		return nil, netip.Prefix{}
	}
	adapters, _ := computer.adapters()
	for _, adapter := range adapters {
		if adapter.Flags&net.FlagUp == 0 || adapter.Flags&net.FlagLoopback != 0 {
			continue
		}
		for _, prefix := range computer.prefixes(adapter) {
			// The computer the field app runs on needs none of this.
			if prefix.Contains(field) && prefix.Addr() != field {
				return &adapter, prefix
			}
		}
	}
	return nil, netip.Prefix{}
}

func prefixes(adapter net.Interface) []netip.Prefix {
	addresses, _ := adapter.Addrs()
	var found []netip.Prefix
	for _, address := range addresses {
		if prefix, err := netip.ParsePrefix(address.String()); err == nil && prefix.Addr().Is4() {
			found = append(found, prefix)
		}
	}
	return found
}

// keepAddress makes sure of an address on the robot's network, and returns the one there is. A person who gave this
// computer one by hand keeps it.
func (computer *Computer) keepAddress(adapter *net.Interface, own netip.Prefix, wanted string, team int,
	network string) (address string, byHand bool, err error) {
	have := computer.prefixes(*adapter)
	robot, _ := netip.ParseAddr(RobotAddress(team))
	mine := computer.kept.Given
	for _, prefix := range have {
		if prefix != own && prefix.Contains(robot) && (mine == nil || prefix.String() != mine.Address) {
			computer.giveBack("this computer has an address there already")
			return prefix.Addr().String(), true, nil
		}
	}
	if !GivenAddress(wanted, team) {
		computer.giveBack("the field gave no address")
		return "", false, errors.New("the field gave no address for its robot's network that this program may take")
	}
	want := netip.PrefixFrom(netip.MustParseAddr(wanted), 24)
	if mine != nil && (mine.Address != want.String() || mine.Adapter != adapter.Name) {
		computer.giveBack("the address or the adapter is another one now")
	}
	if slices.Contains(computer.prefixes(*adapter), want) {
		if !computer.addresses.Lost(*adapter, want) {
			return wanted, false, nil
		}
		// The other one did not answer yet when this computer asked, such as one whose Wi-Fi had only just come up.
		computer.giveBack("another computer has it too")
		return "", false, computer.isTaken(wanted)
	}
	if network != Open {
		return "", false, nil
	}
	// Written down first, so that it is taken off again whatever happens to this program.
	computer.kept.Given = &given{Adapter: adapter.Name, Address: want.String(), Own: own.String()}
	if err = computer.save(); err != nil {
		return "", false, err
	}
	if err = computer.addresses.Add(*adapter, want); err != nil {
		if errors.Is(err, ErrTaken) {
			return "", false, computer.isTaken(wanted)
		}
		return "", false, fmt.Errorf("this computer did not take the address %s: %w", wanted, err)
	}
	log.Printf("Took the address %s on %s", want, adapter.Name)
	return wanted, false, nil
}

// isTaken keeps an address for the next question, so that the field gives another one, and says so.
func (computer *Computer) isTaken(address string) error {
	computer.taken = append(computer.taken[max(0, len(computer.taken)-LastHost+FirstHost):], address)
	return errors.New("the address " + address + " is another computer's, so the field gives another one")
}

// giveBack takes off the address this program gave the computer, if there is one.
func (computer *Computer) giveBack(why string) {
	mine := computer.kept.Given
	if mine == nil {
		return
	}
	prefix, err := netip.ParsePrefix(mine.Address)
	adapters, _ := computer.adapters()
	for _, adapter := range adapters {
		if err != nil || adapter.Name != mine.Adapter || !slices.Contains(computer.prefixes(adapter), prefix) {
			continue
		}
		if err = computer.addresses.Remove(adapter, prefix); err != nil {
			log.Printf("Could not take the address %s off: %v", mine.Address, err)
			return // It is tried again.
		}
		log.Printf("Took the address %s off: %s", mine.Address, why)
	}
	computer.kept.Given = nil
	if err = computer.save(); err != nil {
		log.Printf("Could not keep the state: %v", err)
	}
}

// ask sends a hello, and returns the answer and the key it was signed with.
func (computer *Computer) ask(ctx context.Context, hello Hello) (Answer, ed25519.PublicKey, error) {
	computer.count++
	hello.Key, hello.Nonce = computer.key.Public().(ed25519.PublicKey), guard.NewNonce()
	hello.Count, hello.Session = computer.count, computer.session
	data, _ := json.Marshal(SignHello(computer.key, hello))
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, "http://"+computer.field+Path, bytes.NewReader(data))
	if err != nil {
		return Answer{}, nil, err
	}
	request.Header.Set("Content-Type", "application/json")
	response, err := computer.client.Do(request)
	if err != nil {
		return Answer{}, nil, errors.New("this computer is on the field's network, but Galaxia Field does not answer at " +
			computer.field + ": see whether it runs on the field computer")
	}
	defer response.Body.Close()
	data, err = io.ReadAll(io.LimitReader(response.Body, 1<<20))
	if err != nil {
		return Answer{}, nil, err
	}
	if response.StatusCode == http.StatusNotFound || response.StatusCode == http.StatusMethodNotAllowed {
		return Answer{}, nil, errors.New("Galaxia Field on the field computer is older than this program: update it there")
	}
	if response.StatusCode != http.StatusOK {
		var refusal struct{ Error string }
		_ = json.Unmarshal(data, &refusal)
		return Answer{}, nil, errors.New(cmp.Or(refusal.Error, "the field app refused: "+response.Status))
	}
	var signed guard.Signed
	if err = json.Unmarshal(data, &signed); err != nil {
		return Answer{}, nil, err
	}
	answer, err := OpenAnswer(signed, hello)
	if err == nil {
		computer.session, computer.count = answer.Session, max(computer.count, answer.Count)
	}
	return answer, signed.Key, err
}

func capital(text string) string {
	if text == "" {
		return ""
	}
	return string(bytes.ToUpper([]byte(text[:1]))) + text[1:]
}
