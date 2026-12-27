package camera

import (
	"bytes"
	"cmp"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base32"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"log"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"
)

// Every computer with cameras makes a key of its own and signs what it sends with it. Only the public half goes over the
// network, so listening there does not help anybody to send pictures in its place. The receiver takes a computer's
// pictures once a person on the receiver's computer has let it in, and remembers its public key then.
//
// What is signed has a word of the receiver's in it, the challenge, which changes every few minutes, and a number that
// counts only once. So nothing can be recorded and sent again, and no computer's clock has to be right.
//
// Cameras that were there before there were keys are "open": they are taken without one, as they always were, until
// their computer is let in with its key.

const (
	proofHeader     = "X-Galaxia-Camera"
	challengeHeader = "X-Galaxia-Challenge"
	challengeFor    = 5 * time.Minute

	notLetIn = "this computer has not been let in yet"

	maxAsking        = 16
	maxAskingFromOne = 4
	maxTrusted       = 64
)

// ComputerKey is a computer's own key.
type ComputerKey struct {
	ID string // The computer's, as in Settings.

	private    ed25519.PrivateKey
	mutex      sync.Mutex
	challenges map[string]string // The newest of each receiver, by its host:port.
}

func newComputerKey(id, seed string) (*ComputerKey, error) {
	data, err := hex.DecodeString(strings.TrimSpace(seed))
	if err != nil || len(data) != ed25519.SeedSize {
		return nil, errors.New("this is not a camera computer's key")
	}
	return &ComputerKey{ID: id, private: ed25519.NewKeyFromSeed(data), challenges: map[string]string{}}, nil
}

func newSeed() string {
	_, private, _ := ed25519.GenerateKey(nil)
	return hex.EncodeToString(private.Seed())
}

// KeptComputerKey reads a key from a file, and makes it the first time. It is for sending without any settings.
func KeptComputerKey(path string) (*ComputerKey, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	seed, err := keptFile(path, func() ([]byte, error) { return []byte(newSeed()), nil })
	if err != nil {
		return nil, err
	}
	key, err := newComputerKey("", string(seed))
	if err == nil {
		key.ID = hashOf(key.public())
	}
	return key, err
}

func (key *ComputerKey) public() ed25519.PublicKey { return key.private.Public().(ed25519.PublicKey) }

// Code is what both computers show, so that a person sees that they let the right one in.
func (key *ComputerKey) Code() string { return codeOf(key.public()) }

func hashOf(public ed25519.PublicKey) string {
	sum := sha256.Sum256(public)
	return hex.EncodeToString(sum[:8])
}

func codeOf(public ed25519.PublicKey) string {
	sum := sha256.Sum256(public)
	text := base32.StdEncoding.EncodeToString(sum[:5])
	return text[:4] + "-" + text[4:]
}

// proof is what a request says about who sent it.
type proof struct {
	id               string
	public           ed25519.PublicKey
	challenge, nonce string
	signature        []byte
}

// signedText is all that a signature is about. A video goes on for hours, so it has no body here. The receiver's address
// is in it, so that somebody who poses as the receiver cannot pass a request on to the real one as their own.
func (proof proof) signedText(r *http.Request, target string, body []byte) []byte {
	sum := "-"
	if body != nil {
		hash := sha256.Sum256(body)
		sum = hex.EncodeToString(hash[:])
	}
	return []byte(strings.Join([]string{"galaxia-camera", url.QueryEscape(proof.id), proof.challenge, proof.nonce, r.Method,
		r.Host, target, sum}, "\n"))
}

func (proof proof) String() string {
	return strings.Join([]string{url.QueryEscape(proof.id), base64.RawURLEncoding.EncodeToString(proof.public),
		proof.challenge, proof.nonce, base64.RawURLEncoding.EncodeToString(proof.signature)}, ",")
}

func readProof(text string) (proof, bool) {
	parts := strings.Split(text, ",")
	if len(text) > 1000 || len(parts) != 5 {
		return proof{}, false
	}
	id, idErr := url.QueryUnescape(parts[0])
	public, keyErr := base64.RawURLEncoding.DecodeString(parts[1])
	signature, signatureErr := base64.RawURLEncoding.DecodeString(parts[4])
	return proof{id: id, public: public, challenge: parts[2], nonce: parts[3], signature: signature},
		errors.Join(idErr, keyErr, signatureErr) == nil && id != "" && len(id) <= 64 && len(public) == ed25519.PublicKeySize &&
			len(parts[3]) <= 64
}

// sign needs the request as it will go out. The body is nil for a video.
func (key *ComputerKey) sign(r *http.Request, body []byte) {
	if key == nil {
		return
	}
	key.mutex.Lock()
	challenge := key.challenges[r.Host]
	key.mutex.Unlock()
	made := proof{id: key.ID, public: key.public(), challenge: challenge, nonce: newID()}
	made.signature = ed25519.Sign(key.private, made.signedText(r, r.URL.RequestURI(), body))
	r.Header.Set(proofHeader, made.String())
}

// learn takes the receiver's newest challenge from its answer. A receiver from before there were keys gives none.
func (key *ComputerKey) learn(r *http.Request, response *http.Response) {
	if challenge := response.Header.Get(challengeHeader); key != nil && challenge != "" {
		key.mutex.Lock()
		key.challenges[r.Host] = challenge
		key.mutex.Unlock()
	}
}

// post sends a body with a signature, and once more when the receiver has another challenge now.
func (key *ComputerKey) post(client *http.Client, r *http.Request, body []byte) (*http.Response, error) {
	for again := false; ; again = true {
		r.Body, _ = r.GetBody()
		key.sign(r, body)
		response, err := client.Do(r)
		if err != nil {
			return nil, err
		}
		key.learn(r, response)
		if response.StatusCode != http.StatusUnauthorized || again || key == nil {
			return response, nil
		}
		_ = response.Body.Close()
	}
}

// challenges are the receiver's.
type challenges struct {
	now, before         string
	since               time.Time
	usedNow, usedBefore map[string]bool // The numbers that counted already.
}

func (challenges *challenges) newest(at time.Time) string {
	if age := at.Sub(challenges.since); challenges.now == "" || age > challengeFor || age < 0 {
		challenges.before, challenges.usedBefore = challenges.now, challenges.usedNow
		if age > 2*challengeFor || age < 0 {
			challenges.before = ""
		}
		challenges.now, challenges.usedNow, challenges.since = newID(), map[string]bool{}, at
	}
	return challenges.now
}

func (challenges *challenges) used(challenge string) map[string]bool {
	switch {
	case challenge == "":
		return nil
	case challenge == challenges.now:
		return challenges.usedNow
	case challenge == challenges.before:
		return challenges.usedBefore
	}
	return nil
}

// trusted is a computer that a person let in.
type trusted struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Key  []byte `json:"key"` // The public one.
}

// asking is a computer that wants to send pictures and that nobody has let in.
type asking struct {
	ID      string   `json:"id"` // Of this wish: a computer that comes with another key makes another one.
	Name    string   `json:"name"`
	From    string   `json:"from"`
	Code    string   `json:"code"` // Empty for a program from before there were keys.
	Cameras []string `json:"cameras"`
	Sending bool     `json:"sending"` // Its cameras' pictures come already, without a key, and from its address.
	// Replaces is the name of the computer that was let in with this one's ID and another key.
	Replaces string `json:"replaces"`
	// Elsewhere is who has cameras of the same names now: a computer that was let in, or an address that sends them.
	Elsewhere string `json:"elsewhere"`
	computer  string
	key       ed25519.PublicKey
	seen      time.Time
}

// refusal is why a request is not taken.
type refusal struct {
	code int
	text string
}

// admit says whether a camera computer's request may be taken, and answers it when not. The report is nil for a picture
// or a video, and the body for a video.
func (receiver *Receiver) admit(w http.ResponseWriter, r *http.Request, from string, body []byte, report *Report,
	cameras ...string) bool {
	receiver.mutex.Lock()
	defer receiver.mutex.Unlock()
	w.Header().Set(challengeHeader, receiver.challenges.newest(receiver.now()))
	if refused := receiver.refuses(r, from, body, report, cameras); refused != nil {
		http.Error(w, refused.text, refused.code)
		return false
	}
	return true
}

func isThisComputer(from string) bool {
	address, err := netip.ParseAddr(from)
	return err == nil && address.IsLoopback()
}

// refuses needs the lock.
func (receiver *Receiver) refuses(r *http.Request, from string, body []byte, report *Report, cameras []string) *refusal {
	// Whoever has a program on this computer can change everything here anyway.
	if isThisComputer(from) {
		return nil
	}
	wish := asking{From: from, Cameras: cameras}
	if report != nil {
		wish.computer, wish.Name = report.ID, report.Name
	}
	header := r.Header.Get(proofHeader)
	if header != "" {
		proof, ok := readProof(header)
		if !ok || !receiver.isForHere(r) ||
			!ed25519.Verify(proof.public, proof.signedText(r, r.URL.RequestURI(), body), proof.signature) ||
			report != nil && report.ID != proof.id {
			return &refusal{http.StatusForbidden, "the signature is not right"}
		}
		used := receiver.challenges.used(proof.challenge)
		if used == nil || used[proof.nonce] {
			return &refusal{http.StatusUnauthorized, "sign it again, with the newest challenge"}
		}
		if known, ok := receiver.trusted[proof.id]; ok && bytes.Equal(known.Key, proof.public) {
			used[proof.nonce] = true
			return nil
		}
		wish.computer, wish.key = proof.id, proof.public
		wish.Code = codeOf(proof.public)
	}

	_, hasKey := receiver.trusted[wish.computer]
	taken := false
	for _, name := range cameras {
		one := receiver.feeds[name]
		if one == nil {
			continue
		}
		taken = taken || receiver.isTaken(one, from)
		if one.open && !hasKey && (report == nil || one.computerID == "" || one.computerID == report.ID) {
			wish.Sending = true
		}
	}
	// One with a key can be let in all the same, and gets its cameras other names then.
	if taken && (report == nil || wish.key == nil && !wish.Sending) {
		return &refusal{http.StatusConflict, nameTaken}
	}
	// A video does not ask: its pictures do.
	if (wish.key != nil || !wish.Sending) && body != nil {
		receiver.ask(wish)
	}
	if wish.Sending {
		return nil
	}
	return &refusal{http.StatusForbidden, notLetIn + ": open the cameras page on the driver station PC and press Let it in"}
}

// isForHere says whether a request was made for this computer's own address. One made for a name cannot be checked.
func (receiver *Receiver) isForHere(r *http.Request) bool {
	meant, err := netip.ParseAddrPort(r.Host)
	here, ok := r.Context().Value(http.LocalAddrContextKey).(interface{ String() string })
	if err != nil || !ok {
		return true
	}
	own, err := netip.ParseAddrPort(here.String())
	return err == nil && own.Port() == meant.Port() && own.Addr().Unmap() == meant.Addr().Unmap()
}

// isTaken says whether a camera's name is another computer's now. While its computer is there, a camera that is off for a
// moment stays that computer's: the follow program and the measured places go by the name.
func (receiver *Receiver) isTaken(one *feed, from string) bool {
	home := receiver.computers[one.computerID]
	return one.From != from && (one.Live || home != nil && home.from != from && receiver.isLive(home))
}

// ask puts a computer among those that a person can let in. Call it with the lock.
func (receiver *Receiver) ask(wish asking) {
	receiver.forgetSilentAsking()
	if wish.ID = "without-key-" + strings.ReplaceAll(wish.From, ":", "-"); wish.key != nil {
		wish.ID = hashOf(wish.key)
	}
	wish.seen = receiver.now()
	before := receiver.asking[wish.ID]
	if before == nil {
		fromOne := 0
		for _, one := range receiver.asking {
			if one.From == wish.From {
				fromOne++
			}
		}
		if len(receiver.asking) >= maxAsking || fromOne >= maxAskingFromOne {
			return
		}
		if !receiver.notNow[wish.ID] {
			log.Printf("%s at %s wants to send pictures, and nobody has let it in yet. %s",
				cmp.Or(wish.Name, "A computer"), wish.From, wish.Code)
		}
	} else {
		// A report has all of it, a picture only its own camera.
		if wish.Name == "" {
			wish.Name, wish.Sending = before.Name, before.Sending || wish.Sending
			wish.computer = cmp.Or(wish.computer, before.computer)
			for _, name := range before.Cameras {
				if !slices.Contains(wish.Cameras, name) && len(wish.Cameras) < maxCameras {
					wish.Cameras = append(wish.Cameras, name)
				}
			}
		}
	}
	sort.Strings(wish.Cameras)
	receiver.asking[wish.ID] = &wish
}

func (receiver *Receiver) forgetSilentAsking() {
	for id, one := range receiver.asking {
		if receiver.now().Sub(one.seen) > computerSilentAfter {
			delete(receiver.asking, id)
		}
	}
}

// askingList is for the page. Call it with the lock.
func (receiver *Receiver) askingList() []asking {
	receiver.forgetSilentAsking()
	result := []asking{}
	for id, one := range receiver.asking {
		if !receiver.notNow[id] {
			result = append(result, receiver.compared(*one))
		}
	}
	sort.Slice(result, func(i, j int) bool { return result[i].Name+result[i].ID < result[j].Name+result[j].ID })
	return result
}

// compared says how a wish fits what is known here. A stranger can say any name and ID, so a person has to see when they
// are somebody else's. Call it with the lock.
func (receiver *Receiver) compared(wish asking) asking {
	if known, ok := receiver.trusted[wish.computer]; ok {
		wish.Replaces = cmp.Or(known.Name, known.ID)
	}
	wish.Sending = false
	for _, name := range wish.Cameras {
		one := receiver.feeds[name]
		if one == nil {
			continue
		}
		if owner, ok := receiver.trusted[one.computerID]; ok && one.computerID != wish.computer {
			wish.Elsewhere = cmp.Or(owner.Name, owner.ID)
		} else if one.Live && one.From != wish.From {
			wish.Elsewhere = one.From
		} else if one.Live && one.open {
			wish.Sending = true
		}
	}
	wish.Sending = wish.Sending && wish.Elsewhere == "" && wish.Replaces == ""
	return wish
}

// answerAsking lets a computer in, or does not show its wish any more until this program starts again. Call it with the
// lock.
func (receiver *Receiver) answerAsking(id string, letIn bool) error {
	wish := receiver.asking[id]
	if wish == nil {
		return errors.New("this computer does not ask any more. Is it still on?")
	}
	if !letIn {
		receiver.notNow[id] = true
		return nil
	}
	if wish.key == nil {
		if err := receiver.openTo(wish); err != nil {
			return err
		}
	} else {
		if _, known := receiver.trusted[wish.computer]; !known && len(receiver.trusted) >= maxTrusted {
			return errors.New("too many computers have a key here. Take one back first")
		}
		receiver.trusted[wish.computer] = trusted{wish.computer, wish.Name, wish.key}
		for name, one := range receiver.feeds {
			if one.computerID == wish.computer || one.computerID == "" && slices.Contains(wish.Cameras, name) {
				one.open = false
			}
		}
	}
	log.Printf("%s at %s was let in", cmp.Or(wish.Name, "A computer"), wish.From)
	delete(receiver.asking, id)
	receiver.saveKnown()
	return nil
}

// openTo takes the cameras of a program from before there were keys. If its computer had one, an older program was put
// back on it.
func (receiver *Receiver) openTo(wish *asking) error {
	added := 0
	for _, name := range wish.Cameras {
		one := receiver.feeds[name]
		if one == nil {
			added++
		} else if one.Kind == KindPhone || receiver.isTaken(one, wish.From) {
			return errors.New("another camera is called " + name + ". Give one of them another name")
		}
	}
	if len(receiver.feeds)+added > maxCameras {
		return errors.New("there are already as many cameras as there can be")
	}
	delete(receiver.trusted, wish.computer)
	for _, name := range wish.Cameras {
		if receiver.feeds[name] == nil {
			receiver.feeds[name] = &feed{Name: name}
		}
		receiver.feeds[name].open = true
		if wish.computer != "" {
			receiver.feeds[name].computerID = wish.computer
		}
	}
	return nil
}

// takeKeyBack makes a computer ask again. Call it with the lock.
func (receiver *Receiver) takeKeyBack(id string) error {
	if _, known := receiver.trusted[id]; !known {
		return errors.New("this computer has no key here")
	}
	delete(receiver.trusted, id)
	delete(receiver.computers, id)
	for _, one := range receiver.feeds {
		if one.computerID == id && one.video != nil {
			one.video.end()
		}
	}
	receiver.saveKnown()
	return nil
}

// keyOf says how a camera's pictures are known to be its own: "own" with its computer's key, "none" without any, and
// empty where none is needed, as on this computer itself.
func (receiver *Receiver) keyOf(one *feed) string {
	if one.open {
		return "none"
	}
	if _, known := receiver.trusted[one.computerID]; known {
		return "own"
	}
	return ""
}
