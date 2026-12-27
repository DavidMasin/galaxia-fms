package guard

import (
	"bytes"
	"cmp"
	"context"
	"crypto/ed25519"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
)

// DefaultField is where the field app is on every field.
const DefaultField = "10.0.100.5:8770"

// state is what a guard keeps between starts.
type state struct {
	Seed string `json:"seed"`
	// The field's address, and its key once a person at this computer confirmed its code.
	Address string `json:"address"`
	Field   []byte `json:"field,omitempty"`
	// The last policy.
	Policy *Policy `json:"policy,omitempty"`
}

// Status is how things stand, for the person at this computer.
type Status struct {
	At time.Time `json:"at"`
	// Asking, In or Out; empty when the field has not answered since the start.
	State string `json:"state"`
	Code  string `json:"code"`
	// The key of the field that answered, and whether a person at this computer confirmed its code.
	Field     []byte `json:"field"`
	Confirmed bool   `json:"confirmed"`
	Rule      string `json:"rule"`
	// Whether the firewall has the rule and works.
	Enforced bool   `json:"enforced"`
	Problem  string `json:"problem"`
}

// Guard is the program on one computer.
type Guard struct {
	Firewall Firewall
	// How often the field is asked; the other computers are tried a quarter as often.
	Every time.Duration
	// Where the camera program's list goes, or "" for none; see ViewersPath.
	ViewersFile string

	folder string
	client *http.Client
	key    ed25519.PrivateKey
	state  state
	status Status

	session string
	count   int64

	// The last test that was begun, and a word that it is done.
	testing string
	hurry   chan struct{}

	mutex  sync.Mutex
	try    []string
	tried  map[string]bool
	tested *Tested
}

// New reads what a guard keeps in a folder, and makes its key the first time. The folder must be closed to everybody
// but the system. A field address may be given, and otherwise is the last one or DefaultField.
func New(folder, field string, firewall Firewall) (*Guard, error) {
	if err := os.MkdirAll(folder, 0o700); err != nil {
		return nil, err
	}
	// The field app is on the field's network: never through a proxy, and nowhere it might send us on to.
	client := &http.Client{Timeout: 4 * time.Second, Transport: &http.Transport{Proxy: nil},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	guard := &Guard{Firewall: firewall, Every: 5 * time.Second, folder: folder, client: client,
		hurry: make(chan struct{}, 1)}
	data, err := os.ReadFile(filepath.Join(folder, "guard.json"))
	if err == nil {
		err = json.Unmarshal(data, &guard.state)
	}
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("%s does not read: %w", filepath.Join(folder, "guard.json"), err)
	}
	seed, err := hex.DecodeString(guard.state.Seed)
	if err != nil || len(seed) != ed25519.SeedSize {
		_, private, err := ed25519.GenerateKey(nil)
		if err != nil {
			return nil, err
		}
		seed, guard.state = private.Seed(), state{Seed: hex.EncodeToString(private.Seed())}
	}
	guard.key = ed25519.NewKeyFromSeed(seed)
	guard.state.Address = cmp.Or(field, guard.state.Address, DefaultField)
	return guard, guard.save()
}

func (guard *Guard) save() error {
	return write(filepath.Join(guard.folder, "guard.json"), guard.state)
}

func write(path string, value any) error {
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	if err = os.WriteFile(path+".new", data, 0o600); err != nil {
		return err
	}
	return os.Rename(path+".new", path)
}

// ReadStatus is how the guard that keeps its things in a folder stands.
func ReadStatus(folder string) (Status, error) {
	var status Status
	data, err := os.ReadFile(filepath.Join(folder, "status.json"))
	if err == nil {
		err = json.Unmarshal(data, &status)
	}
	return status, err
}

// Run goes on until ctx ends. The firewall's rules stay then: only the field, or Uninstall, takes them away.
func (guard *Guard) Run(ctx context.Context) {
	go guard.answerTries(ctx)
	go guard.tryOthers(ctx)
	for {
		guard.step(ctx)
		select {
		case <-ctx.Done():
			return
		case <-guard.hurry:
		case <-time.After(guard.Every):
		}
	}
}

// step puts the last policy on, asks the field for the next one, and puts that on. The first part comes first, so
// that a computer that starts without the field is guarded at once.
func (guard *Guard) step(ctx context.Context) {
	guard.takeConfirmation()
	addresses, applied, problem := guard.enforce(ctx)
	if len(guard.state.Field) == 0 {
		problem = cmp.Or(problem, notConfirmed)
	}
	report := Report{Key: guard.key.Public().(ed25519.PublicKey), Nonce: newNonce(), System: runtime.GOOS,
		Addresses: addresses, Applied: applied, Problem: problem, Field: guard.state.Field}
	if guard.ViewersFile != "" {
		report.Viewers = ReadViewers(guard.ViewersFile)
	}
	report.Name, _ = os.Hostname()
	guard.mutex.Lock()
	report.Tried, report.Tested = guard.tried, guard.tested
	guard.mutex.Unlock()
	verdict, field, err := guard.ask(ctx, report)
	if err == nil && verdict.State == "" {
		report.Nonce = newNonce()
		verdict, field, err = guard.ask(ctx, report)
	}
	if err != nil {
		guard.note("", nil, applied != "", cmp.Or(problem, err.Error()))
		return
	}
	if len(guard.state.Field) > 0 && !bytes.Equal(guard.state.Field, field) {
		guard.note("", field, applied != "", "another field computer answers than the one that let this computer in, "+
			"so the last list stays; to follow the new one, install the guard again")
		return
	}
	guard.mutex.Lock()
	guard.try = verdict.Try
	guard.mutex.Unlock()
	if len(guard.state.Field) == 0 {
		// Whoever has the field's address now could have answered, so nothing it says counts yet.
		guard.note(verdict.State, field, applied != "", notConfirmed)
		return
	}
	switch verdict.State {
	case In:
		if verdict.Policy != nil {
			guard.state.Policy = verdict.Policy
		}
		if err = guard.setViewers(verdict.Viewers); err != nil {
			log.Printf("The camera program's list: %v", err)
		}
		guard.test(ctx, verdict.Test)
	case Out:
		_ = guard.setViewers([]string{})
		if guard.state.Policy != nil {
			// Kept as a rule and not forgotten, so that it is tried again when the firewall refuses.
			guard.state.Policy = &Policy{Rule: Everybody}
		}
	}
	if err = guard.save(); err != nil {
		log.Printf("Could not keep the state: %v", err)
	}
	_, applied, problem = guard.enforce(ctx)
	guard.note(verdict.State, field, applied != "", problem)
}

func (guard *Guard) note(state string, field []byte, enforced bool, problem string) {
	status := Status{At: time.Now(), State: state, Enforced: enforced, Problem: problem}
	if len(field) == ed25519.PublicKeySize {
		status.Code, status.Field = Code(guard.key.Public().(ed25519.PublicKey), field), field
	}
	status.Confirmed = len(guard.state.Field) > 0
	if guard.state.Policy != nil {
		status.Rule = guard.state.Policy.Rule
	}
	if last := guard.status; last.State != state || last.Problem != problem || last.Rule != status.Rule ||
		last.Enforced != enforced {
		log.Printf("State %q, rule %q, enforced %v, problem %q", state, status.Rule, enforced, problem)
	}
	guard.status = status
	_ = write(filepath.Join(guard.folder, "status.json"), status)
}

// enforce makes the firewall as the policy says, and returns the policy's revision when it is.
func (guard *Guard) enforce(ctx context.Context) (addresses []Address, applied, problem string) {
	addresses, own := ownAddresses()
	policy := guard.state.Policy
	if policy == nil {
		return addresses, "", ""
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	if policy.Rule != Nobody && policy.Rule != Chosen {
		if err := guard.Firewall.Clear(ctx); err != nil {
			return addresses, "", err.Error()
		}
		if policy.Rule != Everybody {
			// A field newer than this guard: half a rule could close what has to stay open.
			return addresses, "", "this guard is too old for the field's rule, so this computer is open as without one: " +
				"put the new galaxia-guard on"
		}
		return addresses, policy.Revision(), ""
	}
	floored := policy.withFloor(guard.state.Address)
	err := guard.Firewall.Check(ctx, floored, own)
	if errors.Is(err, errMissing) {
		if err = guard.Firewall.Apply(ctx, floored, own); err == nil {
			err = guard.Firewall.Check(ctx, floored, own)
		}
	}
	if err != nil {
		return addresses, "", err.Error()
	}
	return addresses, policy.Revision(), ""
}

// ask sends the report, and returns the answer and the key it was signed with.
func (guard *Guard) ask(ctx context.Context, report Report) (Verdict, []byte, error) {
	guard.count++
	report.Count, report.Session = guard.count, guard.session
	data, _ := json.Marshal(SignReport(guard.key, report))
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, "http://"+guard.state.Address+Path,
		bytes.NewReader(data))
	if err != nil {
		return Verdict{}, nil, err
	}
	request.Header.Set("Content-Type", "application/json")
	response, err := guard.client.Do(request)
	if err != nil {
		return Verdict{}, nil, errors.New("the field app does not answer at " + guard.state.Address)
	}
	defer response.Body.Close()
	data, err = io.ReadAll(io.LimitReader(response.Body, 1<<20))
	if err != nil {
		return Verdict{}, nil, err
	}
	if response.StatusCode == http.StatusNotFound || response.StatusCode == http.StatusMethodNotAllowed {
		return Verdict{}, nil, errors.New("the field app is older than this guard: update the field computer")
	}
	if response.StatusCode != http.StatusOK {
		return Verdict{}, nil, fmt.Errorf("the field app refused: %.200s", data)
	}
	var signed Signed
	if err = json.Unmarshal(data, &signed); err != nil {
		return Verdict{}, nil, err
	}
	verdict, err := OpenVerdict(signed, report)
	if err == nil {
		guard.session, guard.count = verdict.Session, max(guard.count, verdict.Count)
	}
	return verdict, signed.Key, err
}

// answerTries takes connections from the others' tries and closes them: getting that far is the answer.
func (guard *Guard) answerTries(ctx context.Context) {
	listener, err := net.Listen("tcp4", ":"+strconv.Itoa(TryPort))
	if err != nil {
		log.Printf("The others cannot try this computer: %v", err)
		return
	}
	go func() {
		<-ctx.Done()
		listener.Close()
	}()
	for {
		connection, err := listener.Accept()
		if ctx.Err() != nil {
			return
		}
		if err != nil {
			time.Sleep(time.Second)
			continue
		}
		connection.Close()
	}
}

func (guard *Guard) tryOthers(ctx context.Context) {
	for {
		guard.mutex.Lock()
		addresses := guard.try
		guard.mutex.Unlock()
		tried := map[string]bool{}
		for _, address := range addresses[:min(len(addresses), 32)] {
			connection, err := net.DialTimeout("tcp4", net.JoinHostPort(address, strconv.Itoa(TryPort)), 1500*time.Millisecond)
			tried[address] = err == nil
			if err == nil {
				connection.Close()
			}
		}
		guard.mutex.Lock()
		guard.tried = tried
		guard.mutex.Unlock()
		wait := 4 * guard.Every
		if len(addresses) == 0 {
			wait = guard.Every
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
	}
}

const (
	confirmation = "confirmed.key"
	notConfirmed = "nobody at that computer has confirmed the code yet: run galaxia-guard there"
)

// Confirm says that the field shows this code for this computer, so that the guard in a folder follows that field
// from then on. The code is the one of the field that answers now, or it is refused.
func Confirm(folder, code string) error {
	status, err := ReadStatus(folder)
	if err != nil {
		return err
	}
	if status.Code == "" {
		return errors.New("the field has not answered yet")
	}
	if tidy := strings.ToUpper(strings.TrimSpace(code)); tidy != status.Code {
		return fmt.Errorf("the code here is %s and not %s: another computer may be answering in the field's place",
			status.Code, tidy)
	}
	return write(filepath.Join(folder, confirmation), status.Field)
}

// takeConfirmation follows the field that a person confirmed.
func (guard *Guard) takeConfirmation() {
	path := filepath.Join(guard.folder, confirmation)
	data, err := os.ReadFile(path)
	if err != nil {
		return
	}
	var field []byte
	if json.Unmarshal(data, &field) == nil && len(field) == ed25519.PublicKeySize && len(guard.state.Field) == 0 {
		guard.state.Field = field
		if err = guard.save(); err != nil {
			log.Printf("Could not keep the state: %v", err)
			return
		}
	}
	_ = os.Remove(path)
}

// FollowAnew makes the guard in a folder take the next field that lets its computer in, for a field computer that was
// replaced. The last list stays until then.
func FollowAnew(folder, field string) error {
	guard, err := New(folder, field, nil)
	if err != nil {
		return err
	}
	guard.state.Field = nil
	_ = os.Remove(filepath.Join(folder, confirmation))
	_ = os.Remove(filepath.Join(folder, "status.json"))
	return guard.save()
}
