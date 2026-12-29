// The driver station app's own key.
//
// The driver station app has no browser and no sign-in, so until now it could change the field's mode only by its
// computer's address, which another computer can copy, or with the field key typed in. It therefore has a key of its own
// (Ed25519), made on its computer at the first start. It says hello to this app every few seconds; a person at the field
// computer lets it in once; and from then on it signs what it asks for.
//
// The key replaces the sign-in and the field key, and nothing else: a computer the network map keeps out stays out,
// and the key says nothing in Galaxia or on the way to the robot. No stop, no stop panel and no match waits on it: a
// request without a signature, or with one that does not count, is treated as one from an app of before.
//
// What is signed carries a word this app gave to that key less than half a minute ago and a number that goes up, so that
// a recorded or withheld request does not count later, and the whole request, so that nobody on the way can make another
// one of it. The word stands in for the time, since the clocks of computers without internet drift.

package fieldctl

import (
	"cmp"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"github.com/DavidMasin/galaxia-fms/guard"
	"github.com/DavidMasin/galaxia-fms/secrets"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	// StationHeader carries the signature of a driver station app's request.
	StationHeader = "X-Galaxia-Station"
	// StationHelloPath is where driver station apps say hello.
	StationHelloPath = "/api/ds/hello"

	StationAsking = "asking"
	StationIn     = "in"

	// How long a driver station app may be quiet before it no longer counts as here. It says hello at least every ten seconds.
	stationQuiet = 35 * time.Second
	// How long a word counts, and how old it is before a hello gets another one.
	wordLasts   = 30 * time.Second
	wordFresh   = 5 * time.Second
	maxStations = 64
)

// KnownStation is a driver station app that was let in, by its key under NetworkSettings.DriverStations.
type KnownStation struct {
	Name string `yaml:"name" json:"name"`
}

// StationHello is what a driver station app says of itself.
type StationHello struct {
	Name string `json:"name"`
	// The key of galaxia-join on the same computer, or "": the two are then let in as one (joining.go).
	Join string `json:"join,omitempty"`
}

// StationAnswer is what it gets back. The app only shows it, and does nothing by it but sign with the word.
type StationAnswer struct {
	// StationAsking or StationIn; empty when the hello did not have the word yet, and has to be sent again with it.
	State string `json:"state"`
	// The word and the number its next signature has to have and to be above.
	Session string `json:"session"`
	Count   int64  `json:"count"`
	// This field's key, for the code that both computers show.
	Field []byte `json:"field"`
	// It may change the field already, by its address on the network map.
	ByAddress bool `json:"byAddress"`
}

// StationView is a driver station app as the Access tab shows it.
type StationView struct {
	Key  string `json:"key"`
	Name string `json:"name"`
	// What it calls itself now, when that is not the name it was let in with.
	NameNow string `json:"nameNow"`
	// StationAsking or StationIn.
	State string `json:"state"`
	Code  string `json:"code"`
	Here  bool   `json:"here"`
	// Where it said hello from, as this computer sees it.
	Address string `json:"address"`
	Mac     string `json:"mac"`
	// Its address lets it change the field, too; AddressRule says that a rule of the device itself does, which
	// StationKeyOnly takes away, and not its port's.
	ByAddress   bool `json:"byAddress"`
	AddressRule bool `json:"addressRule"`
	// Its key has been seen to work since it was let in and this app started.
	Works bool `json:"works"`
}

type stationWord struct {
	text string
	at   time.Time
}

type seenStation struct {
	key ed25519.PublicKey
	// The words that count, the newest last.
	words []stationWord
	count int64
	// When it was first heard, and when a hello with a word last came.
	made, at           time.Time
	name, address, mac string
	works              bool
	// Its computer's galaxia-join, and when somebody refused it.
	join    string
	refused time.Time
}

// word returns the word for the next signatures. It is another one only when the last has some age, so that nobody who
// sends old hellos again can push out the word that the driver station has.
func (seen *seenStation) word() string {
	seen.words = slices.DeleteFunc(seen.words, func(word stationWord) bool { return time.Since(word.at) > wordLasts })
	if last := len(seen.words) - 1; last < 0 || time.Since(seen.words[last].at) > wordFresh {
		seen.words = append(seen.words, stationWord{rand.Text(), time.Now()})
	}
	return seen.words[len(seen.words)-1].text
}

func (seen *seenStation) knows(text string) bool {
	return slices.ContainsFunc(seen.words, func(word stationWord) bool {
		return word.text == text && time.Since(word.at) <= wordLasts
	})
}

// driverStations is the controller's part of it.
type driverStations struct {
	mutex sync.Mutex
	seen  map[string]*seenStation
}

// StationProof is a request's signature that was right.
type StationProof struct {
	Id string
	// Whether its key was let in, and this very request was not seen before.
	In bool

	key   ed25519.PublicKey
	fresh bool
}

func stationMessage(session string, count int64, method, path string, body []byte) []byte {
	sum := sha256.Sum256(body)
	return []byte(strings.Join([]string{"galaxia driver station", session, strconv.FormatInt(count, 10), method, path,
		hex.EncodeToString(sum[:])}, "\n"))
}

// CheckStation reads the signature of a request, and returns nil for none or a wrong one. A signature counts once.
func (controller *Controller) CheckStation(header, method, path string, body []byte) *StationProof {
	parts := strings.Split(header, " ")
	if len(parts) != 4 {
		return nil
	}
	key, keyErr := base64.RawURLEncoding.DecodeString(parts[0])
	count, countErr := strconv.ParseInt(parts[2], 10, 64)
	signature, signatureErr := base64.RawURLEncoding.DecodeString(parts[3])
	if keyErr != nil || countErr != nil || signatureErr != nil || len(key) != ed25519.PublicKeySize ||
		!ed25519.Verify(key, stationMessage(parts[1], count, method, path, body), signature) {
		return nil
	}
	// Written anew: base64 can spell the same key in more than one way.
	proof := &StationProof{Id: guard.KeyId(key), key: key}
	known := controller.Profile.NetworkRules().DriverStations[proof.Id] != nil
	stations := &controller.stations
	stations.mutex.Lock()
	defer stations.mutex.Unlock()
	if seen := stations.seen[proof.Id]; seen != nil && seen.knows(parts[1]) && count > seen.count {
		seen.count = count
		seen.works = known
		proof.fresh, proof.In = true, known
	}
	return proof
}

// StationSaysHello answers a driver station app, whose signature was right, at an address.
func (controller *Controller) StationSaysHello(proof *StationProof, hello StationHello, address string) (StationAnswer,
	error) {
	mac := controller.Access.macOf(address)
	rules := controller.Profile.NetworkRules()
	field, err := controller.fieldKey()
	if err != nil {
		return StationAnswer{}, err
	}
	answer := StationAnswer{Field: field, ByAddress: controller.FieldAppAccess(address) == "control"}
	stations := &controller.stations
	stations.mutex.Lock()
	defer stations.mutex.Unlock()
	seen := stations.seen[proof.Id]
	if seen == nil {
		if rules.DriverStations[proof.Id] == nil && !stations.roomFor(address, rules) {
			return StationAnswer{}, errors.New("too many driver stations are asking to be let in")
		}
		if stations.seen == nil {
			stations.seen = map[string]*seenStation{}
		}
		seen = &seenStation{key: proof.key, made: time.Now(), address: address}
		stations.seen[proof.Id] = seen
	}
	answer.Session, answer.Count = seen.word(), seen.count
	if !proof.fresh {
		// It may be an old one that somebody recorded, so nothing is learned from it.
		return answer, nil
	}
	seen.at, seen.address, seen.mac, seen.name, seen.join = time.Now(), address, mac, guardName(hello.Name),
		hello.Join
	answer.State = StationAsking
	if rules.DriverStations[proof.Id] != nil {
		answer.State = StationIn
	}
	return answer, nil
}

// roomFor says whether one more may ask, and forgets those that stopped. The caller holds the mutex.
func (stations *driverStations) roomFor(address string, rules NetworkSettings) bool {
	asking, fromOne := 0, 0
	for id, seen := range stations.seen {
		last := seen.made
		if seen.at.After(last) {
			last = seen.at
		}
		switch {
		case rules.DriverStations[id] != nil:
		case time.Since(last) > 5*time.Minute:
			delete(stations.seen, id)
		default:
			asking++
			if seen.address == address {
				fromOne++
			}
		}
	}
	return asking < maxAsking && fromOne < maxAskingFromOne
}

// fieldKey is the public half of this field's key.
func (controller *Controller) fieldKey() (ed25519.PublicKey, error) {
	controller.guards.mutex.Lock()
	defer controller.guards.mutex.Unlock()
	key, err := controller.guardKey()
	if err != nil {
		return nil, err
	}
	return key.Public().(ed25519.PublicKey), nil
}

// DriverStations are the driver station apps that ask to be let in, and those that were.
func (controller *Controller) DriverStations() ([]StationView, error) {
	field, err := controller.fieldKey()
	if err != nil {
		return nil, err
	}
	rules := controller.Profile.NetworkRules()
	views := []StationView{}
	stations := &controller.stations
	stations.mutex.Lock()
	for id, known := range rules.DriverStations {
		view := StationView{Key: id, Name: known.Name, State: StationIn}
		if seen := stations.seen[id]; seen != nil && !seen.at.IsZero() {
			view.Here = time.Since(seen.at) < stationQuiet
			view.Address, view.Mac, view.Code = seen.address, seen.mac, guard.Code(seen.key, field)
			view.Works = seen.works
			if seen.name != known.Name {
				view.NameNow = seen.name
			}
		}
		views = append(views, view)
	}
	for id, seen := range stations.seen {
		if rules.DriverStations[id] == nil && time.Since(seen.at) < stationQuiet {
			views = append(views, StationView{Key: id, Name: seen.name, State: StationAsking, Here: true,
				Address: seen.address, Mac: seen.mac, Code: guard.Code(seen.key, field)})
		}
	}
	stations.mutex.Unlock()
	for i := range views {
		rule := rules.Devices[views[i].Mac]
		views[i].AddressRule = rule != nil && rule.FieldApp == "control"
		views[i].ByAddress = views[i].Address != "" && controller.FieldAppAccess(views[i].Address) == "control"
	}
	slices.SortFunc(views, func(a, b StationView) int {
		return cmp.Or(strings.Compare(a.State, b.State), strings.Compare(a.Name, b.Name), strings.Compare(a.Key, b.Key))
	})
	return views, nil
}

// StationCode is the code of the driver station app a request came from, or "".
func (controller *Controller) StationCode(proof *StationProof) string {
	field, err := controller.fieldKey()
	if proof == nil || err != nil {
		return ""
	}
	return guard.Code(proof.key, field)
}

// hasStation says whether a driver station app with a key says hello from an address.
func (controller *Controller) hasStation(address string) bool {
	stations := &controller.stations
	stations.mutex.Lock()
	defer stations.mutex.Unlock()
	for _, seen := range stations.seen {
		if seen.address == address && time.Since(seen.at) < stationQuiet {
			return true
		}
	}
	return false
}

// LetStationIn takes a driver station app that asks, by its key, and keeps that.
func (controller *Controller) LetStationIn(key string) error {
	stations := &controller.stations
	stations.mutex.Lock()
	name := ""
	if seen := stations.seen[key]; seen != nil && time.Since(seen.at) < stationQuiet {
		name = seen.name
	}
	stations.mutex.Unlock()
	if name == "" {
		return errors.New("this driver station is not asking any more: see whether Galaxia Driver Station runs there")
	}
	profile := controller.Profile
	networkMutex.Lock()
	if profile.Network.DriverStations[key] == nil && len(profile.Network.DriverStations) >= maxStations {
		networkMutex.Unlock()
		return fmt.Errorf("there are %d driver stations already: remove one first", maxStations)
	}
	if profile.Network.DriverStations == nil {
		profile.Network.DriverStations = map[string]*KnownStation{}
	}
	profile.Network.DriverStations[key] = &KnownStation{Name: name}
	networkMutex.Unlock()
	log.Printf("The driver station app of %s was let in", name)
	return profile.Save()
}

// RemoveStation takes a driver station app off the list, from its next request on.
func (controller *Controller) RemoveStation(key string) error {
	profile := controller.Profile
	networkMutex.Lock()
	known := profile.Network.DriverStations[key]
	delete(profile.Network.DriverStations, key)
	networkMutex.Unlock()
	if known == nil {
		return errors.New("this driver station is not on the list")
	}
	log.Printf("The driver station app of %s was taken off the list", known.Name)
	return profile.Save()
}

// StationKeyOnly takes away that the computer of a driver station app that was let in may change the field by its
// address alone.
func (controller *Controller) StationKeyOnly(ctx context.Context, key string) error {
	views, err := controller.DriverStations()
	if err != nil {
		return err
	}
	for _, view := range views {
		if view.Key != key || view.State != StationIn || !view.AddressRule {
			continue
		}
		if !view.Works || !view.Here {
			// The old way goes only once the new one is seen to work.
			return errors.New("its key has not been seen to work yet: start Galaxia Driver Station there, wait ten " +
				"seconds and try again")
		}
		rule := *controller.Profile.NetworkRules().Devices[view.Mac]
		rule.FieldApp = ""
		if err = controller.Profile.SetDeviceAccess(view.Mac, &rule); err != nil {
			return err
		}
		if err = controller.Profile.Save(); err != nil {
			return err
		}
		controller.RefreshNetwork(ctx)
		log.Printf("%s may change the field by its key only from now on", view.Name)
		return nil
	}
	return errors.New("this driver station has no rule of its own that goes by its address")
}

// StationKey is the key on the driver station's side.
type StationKey struct {
	key     ed25519.PrivateKey
	mutex   sync.Mutex
	address string
	session string
	count   int64
}

// LoadStationKey reads this computer's key, and makes it the first time.
func LoadStationKey() (*StationKey, error) {
	folder, err := secrets.Folder()
	if err != nil {
		return nil, err
	}
	path := filepath.Join(folder, "driver-station.key")
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		_, key, err := ed25519.GenerateKey(nil)
		if err != nil {
			return nil, err
		}
		return &StationKey{key: key}, secrets.Write(path, []byte(hex.EncodeToString(key.Seed())))
	}
	if err != nil {
		return nil, err
	}
	seed, err := hex.DecodeString(strings.TrimSpace(string(data)))
	if err != nil || len(seed) != ed25519.SeedSize {
		return nil, fmt.Errorf("%s is damaged: delete it, start this app again and let this computer in again", path)
	}
	return &StationKey{key: ed25519.NewKeyFromSeed(seed)}, nil
}

// Id is how the field names this key.
func (key *StationKey) Id() string { return guard.KeyId(key.key.Public().(ed25519.PublicKey)) }

// Sign returns the StationHeader of a request to the field app at an address, or "" while that has not given its word:
// the request then goes as one from an app of before. A hello is signed without the word, too, to get it.
func (key *StationKey) Sign(address, method, path string, body []byte) string {
	key.mutex.Lock()
	defer key.mutex.Unlock()
	session := key.session
	if key.address != address {
		session = ""
	}
	if session == "" && path != StationHelloPath {
		return ""
	}
	key.count++
	public := key.key.Public().(ed25519.PublicKey)
	signature := ed25519.Sign(key.key, stationMessage(session, key.count, method, path, body))
	return strings.Join([]string{guard.KeyId(public), session, strconv.FormatInt(key.count, 10),
		base64.RawURLEncoding.EncodeToString(signature)}, " ")
}

// Take keeps the word of the field app at an address for the next signatures, and returns the code to show.
func (key *StationKey) Take(address string, answer StationAnswer) string {
	key.mutex.Lock()
	defer key.mutex.Unlock()
	key.address, key.session, key.count = address, answer.Session, max(key.count, answer.Count)
	if len(answer.Field) != ed25519.PublicKeySize {
		return ""
	}
	return guard.Code(key.key.Public().(ed25519.PublicKey), answer.Field)
}
