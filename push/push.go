// Package push tells phones through Apple's push service that something at the field needs somebody. What goes there is the
// phone's push token and one fixed line, whatever the notice is about: the app reads the rest from the field's computer.
//
// It needs a key from the Apple account that owns the app, which somebody puts in on the field's computer. Without one
// nothing is sent. The key stays in a file of its own there: it is not in the database, in a backup or in any answer.
package push

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	// Line is all that Apple and the lock screen get to read.
	Line = "Something at the field needs you"

	appleAddress = "https://api.push.apple.com" // The one for apps from TestFlight and the App Store.
	appId        = "com.frcbom.galaxiafms"

	// Apple takes a signature for an hour, and no new one within 20 minutes.
	signatureFor = 40 * time.Minute
	// A phone that is off or away gets it later than this only by accident. What was then is no news any more.
	deliverFor = 10 * time.Minute

	mostWifi = 5
)

var (
	// ErrGone means that this phone's token is no good any more, and nothing should be sent to it again.
	ErrGone = errors.New("the app is no longer on that phone, or it has another token by now")
	// ErrNoKey means that nobody has put a key in.
	ErrNoKey = errors.New("there is no key for Apple's push service")

	appleId    = regexp.MustCompile(`^[A-Z0-9]{10}$`)
	phoneToken = regexp.MustCompile(`^[0-9a-f]{32,400}$`)

	theLine = []byte(`{"aps":{"alert":"` + Line + `","sound":"default"}}`)
)

// Setup is what somebody set, as the file has it.
type Setup struct {
	// The names of the field's Wi-Fi networks, on which iPhones listen to the field's computer itself.
	Wifi   []string `json:"wifi"`
	KeyId  string   `json:"keyId"`
	TeamId string   `json:"teamId"`
	Key    string   `json:"key"` // PEM, as Apple gives it.
}

// State is what may be shown.
type State struct {
	Wifi   []string `json:"wifi"`
	HasKey bool     `json:"hasKey"`
	KeyId  string   `json:"keyId"`
	TeamId string   `json:"teamId"`
	// When Apple last took a message, and what went wrong with the last one if it did not.
	SentAt  time.Time `json:"sentAt"`
	Problem string    `json:"problem"`
}

// Sender sends to phones. It has a lock of its own and can be used from anywhere.
type Sender struct {
	path    string
	address string
	client  *http.Client
	now     func() time.Time

	mutex       sync.Mutex
	setup       Setup
	key         *ecdsa.PrivateKey
	signature   string
	signatureAt time.Time
	sentAt      time.Time
	problem     string
}

// New makes a sender with what is in the file at path, if there is one.
func New(path string) *Sender {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.ForceAttemptHTTP2 = true // Apple speaks nothing older.
	sender := &Sender{path: path, address: appleAddress, now: time.Now, client: &http.Client{
		Transport: transport, Timeout: 10 * time.Second,
		// The token is in the address, and goes nowhere else.
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
	data, err := os.ReadFile(path)
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			log.Printf("The set-up of notices on phones cannot be read: %v", err)
		}
		return sender
	}
	var setup Setup
	if err = json.Unmarshal(data, &setup); err == nil {
		sender.setup = setup
		if setup.Key != "" {
			sender.key, err = readKey(setup.Key)
		}
	}
	if err != nil {
		log.Printf("The set-up of notices on phones cannot be read: %v", err)
	}
	return sender
}

func readKey(text string) (*ecdsa.PrivateKey, error) {
	notOne := errors.New("this is not the key file from Apple, whose name is AuthKey_ and ends with .p8")
	block, _ := pem.Decode([]byte(text))
	if block == nil {
		return nil, notOne
	}
	parsed, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		return nil, notOne
	}
	key, ok := parsed.(*ecdsa.PrivateKey)
	if !ok || key.Curve != elliptic.P256() {
		return nil, notOne
	}
	return key, nil
}

// SetKey takes the key into use and keeps it, in place of another one.
func (sender *Sender) SetKey(text, keyId, teamId string) error {
	key, err := readKey(text)
	if err != nil {
		return err
	}
	keyId, teamId = strings.ToUpper(strings.TrimSpace(keyId)), strings.ToUpper(strings.TrimSpace(teamId))
	if !appleId.MatchString(keyId) {
		return errors.New("the Key ID has 10 letters and digits, and is on the key's page")
	}
	if !appleId.MatchString(teamId) {
		return errors.New("the Team ID has 10 letters and digits, and is on the membership page")
	}
	return sender.change(key, func(setup *Setup) { setup.Key, setup.KeyId, setup.TeamId = text, keyId, teamId })
}

// RemoveKey forgets the key, after which nothing is sent.
func (sender *Sender) RemoveKey() error {
	return sender.change(nil, func(setup *Setup) { setup.Key, setup.KeyId, setup.TeamId = "", "", "" })
}

// SetWifi keeps the names of the field's Wi-Fi networks.
func (sender *Sender) SetWifi(names []string) error {
	var kept []string
	for _, name := range names {
		if name = strings.TrimSpace(name); name == "" || slices.Contains(kept, name) {
			continue
		}
		if len(name) > 32 {
			return fmt.Errorf("%q is too long for the name of a Wi-Fi", name)
		}
		kept = append(kept, name)
	}
	if len(kept) > mostWifi {
		return fmt.Errorf("%d names are the most", mostWifi)
	}
	sender.mutex.Lock()
	key := sender.key
	sender.mutex.Unlock()
	return sender.change(key, func(setup *Setup) { setup.Wifi = kept })
}

func (sender *Sender) change(key *ecdsa.PrivateKey, change func(setup *Setup)) error {
	sender.mutex.Lock()
	defer sender.mutex.Unlock()
	setup := sender.setup
	change(&setup)
	data, err := json.MarshalIndent(setup, "", "  ")
	if err == nil {
		err = os.MkdirAll(filepath.Dir(sender.path), 0o755)
	}
	if err == nil {
		// Written whole under another name first, so that a computer switched off now does not leave half a file.
		err = os.WriteFile(sender.path+".new", data, 0o600)
	}
	if err == nil {
		err = os.Rename(sender.path+".new", sender.path)
	}
	if err != nil {
		return fmt.Errorf("the set-up of notices on phones cannot be kept: %w", err)
	}
	if key != sender.key {
		sender.signature, sender.problem, sender.sentAt = "", "", time.Time{}
		sender.client.CloseIdleConnections() // Apple holds a connection to the key it began with.
	}
	sender.setup, sender.key = setup, key
	return nil
}

// State is what is set and how the last message went, without the key.
func (sender *Sender) State() State {
	sender.mutex.Lock()
	defer sender.mutex.Unlock()
	return State{
		Wifi: slices.Clone(sender.setup.Wifi), HasKey: sender.key != nil, KeyId: sender.setup.KeyId,
		TeamId: sender.setup.TeamId, SentAt: sender.sentAt, Problem: sender.problem,
	}
}

// IsToken reports whether this can be a phone's push token. Only such a thing gets into an address at Apple.
func IsToken(text string) bool { return phoneToken.MatchString(text) }

// sign has the signature that Apple takes for a while.
func (sender *Sender) sign() (string, error) {
	sender.mutex.Lock()
	defer sender.mutex.Unlock()
	if sender.key == nil {
		return "", ErrNoKey
	}
	now := sender.now()
	if age := now.Sub(sender.signatureAt); sender.signature != "" && age >= 0 && age < signatureFor {
		return sender.signature, nil
	}
	encode := base64.RawURLEncoding.EncodeToString
	words := encode([]byte(`{"alg":"ES256","kid":"`+sender.setup.KeyId+`"}`)) + "." +
		encode([]byte(`{"iss":"`+sender.setup.TeamId+`","iat":`+strconv.FormatInt(now.Unix(), 10)+`}`))
	hash := sha256.Sum256([]byte(words))
	r, s, err := ecdsa.Sign(rand.Reader, sender.key, hash[:])
	if err != nil {
		return "", err
	}
	both := make([]byte, 64)
	r.FillBytes(both[:32])
	s.FillBytes(both[32:])
	sender.signature, sender.signatureAt = words+"."+encode(both), now
	return sender.signature, nil
}

// Send has Apple show the line on the phone with this token.
func (sender *Sender) Send(ctx context.Context, token string) error {
	if !IsToken(token) {
		return ErrGone
	}
	signature, err := sender.sign()
	if err != nil {
		return err
	}
	err = sender.post(ctx, token, signature)
	sender.mutex.Lock()
	defer sender.mutex.Unlock()
	switch {
	case sender.signature != signature:
		// The key was changed meanwhile, and this says nothing about the new one.
	case err == nil:
		sender.sentAt, sender.problem = sender.now(), ""
	case !errors.Is(err, ErrGone):
		sender.problem = err.Error()
	}
	return err
}

func (sender *Sender) post(ctx context.Context, token, signature string) error {
	request, err := http.NewRequestWithContext(ctx, "POST", sender.address+"/3/device/"+token, bytes.NewReader(theLine))
	if err != nil {
		return errors.New("the message to Apple cannot be made")
	}
	request.Header.Set("Authorization", "bearer "+signature)
	request.Header.Set("Apns-Topic", appId)
	request.Header.Set("Apns-Push-Type", "alert")
	request.Header.Set("Apns-Priority", "10")
	request.Header.Set("Apns-Expiration", strconv.FormatInt(sender.now().Add(deliverFor).Unix(), 10))
	response, err := sender.client.Do(request)
	if err != nil {
		// Not the error itself: the address in it has the phone's token.
		return errors.New("Apple cannot be reached: the field's computer has no internet, or a firewall is in the way")
	}
	defer response.Body.Close()
	var answer struct {
		Reason string `json:"reason"`
	}
	_ = json.NewDecoder(io.LimitReader(response.Body, 4096)).Decode(&answer)
	switch {
	case response.StatusCode == http.StatusOK:
		return nil
	case response.StatusCode == http.StatusGone, answer.Reason == "BadDeviceToken", answer.Reason == "DeviceTokenNotForTopic":
		return ErrGone
	case response.StatusCode == http.StatusForbidden && answer.Reason == "BadEnvironmentKeyIdInToken":
		return errors.New("the key is for trying things out only (Sandbox): make one for Production")
	case response.StatusCode == http.StatusForbidden && answer.Reason == "ExpiredProviderToken":
		return errors.New("Apple says that the time is wrong: set the clock of the field's computer")
	case response.StatusCode == http.StatusForbidden:
		return fmt.Errorf("Apple does not take the key (%s): check the Key ID and the Team ID, and that it was not revoked",
			reason(answer.Reason))
	}
	return fmt.Errorf("Apple did not take the message (%d, %s)", response.StatusCode, reason(answer.Reason))
}

// reason is a word from Apple, or none if it is something else.
func reason(text string) string {
	if text == "" || len(text) > 40 || strings.ContainsFunc(text, func(r rune) bool { return r < 'A' || r > 'z' }) {
		return "no reason given"
	}
	return text
}
