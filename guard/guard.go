// Package guard keeps other computers of the field out of the computer it runs on.
//
// Two computers on the field's network reach each other through the switch alone, which cannot tell them apart, so
// only the computer that is reached can turn another one away. A small program does that there (cmd/galaxia-guard):
// it asks the field app who may open its computer, and sets that computer's own firewall.
//
// Who is asked matters, since another computer can take the field computer's address. Both sides therefore have a key.
// The field app takes a computer once a person there has let it in, and the computer takes the field once a person at the
// computer has confirmed that both show the same code. It follows nobody else from then on. When the field does not answer, the last list stays.
//
// What comes in is what the firewall looks at. What this computer opens itself, such as the FMS or the robot, always
// works, and the field's own equipment is never turned away.
package guard

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base32"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
)

// Path is where the field app answers.
const Path = "/api/guard"

// TryPort is where every guard answers, for the others to try whether they can get in.
const TryPort = 8774

// What the field says about a computer.
const (
	Asking = "asking" // Nobody at the field has let it in yet.
	In     = "in"     // Let in; without a policy, the field does not know yet, and the last one stays.
	Out    = "out"    // Taken off the list at the field: everything the guard did is undone.
)

// The rules, as in the field app's Access.Computers. A new meaning needs a new name: a guard that does not know a rule
// leaves its computer open.
const (
	Everybody = ""
	Nobody    = "none"
	Chosen    = "chosen"
)

// Address is an address of a computer, and the network adapter it is on.
type Address struct {
	Ip  string `json:"ip"`
	Mac string `json:"mac,omitempty"`
}

// Policy is who may open a computer.
type Policy struct {
	Rule string `json:"rule"`
	// The networks the rule is about. Others, such as the one at home, stay as Windows has them.
	Networks []string `json:"networks,omitempty"`
	// Who may, on those networks.
	Allow []Address `json:"allow,omitempty"`
}

// Revision tells one policy from another.
func (policy Policy) Revision() string {
	data, _ := json.Marshal(policy)
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:6])
}

// Report is what a computer says of itself, a few times a minute.
type Report struct {
	Key []byte `json:"key"`
	// Goes up with every report, so that an old one that somebody recorded does not count.
	Count int64  `json:"count"`
	Nonce string `json:"nonce"`
	// The word the field gave in its last answer, which is another one each time the field app starts: a report
	// from before that does not count either.
	Session string `json:"session"`

	Name      string    `json:"name"`
	System    string    `json:"system"`
	Addresses []Address `json:"addresses"`
	// The revision of the policy its firewall has now, and what is wrong with it.
	Applied string `json:"applied"`
	Problem string `json:"problem"`
	// The field's key it follows, or nothing before the first.
	Field []byte `json:"field,omitempty"`
	// Which of the computers it was asked to try let it in, by address.
	Tried map[string]bool `json:"tried,omitempty"`
	// The addresses that its camera program lets look.
	Viewers []string `json:"viewers,omitempty"`
	// The last test it was asked for.
	Tested *Tested `json:"tested,omitempty"`
}

// Verdict is the field's answer.
type Verdict struct {
	// Empty when the report did not have the field's word yet, and has to be sent again with it.
	State   string `json:"state"`
	Session string `json:"session"`
	// The number of the last report that counted.
	Count  int64   `json:"count"`
	Policy *Policy `json:"policy,omitempty"`
	// Addresses of other computers with a guard, to try: whether one can open another is best known by trying.
	Try []string `json:"try,omitempty"`
	// The addresses that may look at its cameras, or null when the field does not know yet.
	Viewers []string `json:"viewers"`
	// Something to try now.
	Test *Test `json:"test,omitempty"`
}

// Signed is a report or a verdict on its way.
type Signed struct {
	Body      []byte `json:"body"`
	Key       []byte `json:"key"`
	Signature []byte `json:"signature"`
}

const (
	reportPurpose  = "galaxia-guard report\n"
	verdictPurpose = "galaxia-guard verdict\n"
)

var errSignature = errors.New("the signature is not right")

func sign(key ed25519.PrivateKey, purpose string, value any) Signed {
	body, _ := json.Marshal(value)
	return Signed{Body: body, Key: key.Public().(ed25519.PublicKey),
		Signature: ed25519.Sign(key, append([]byte(purpose), body...))}
}

func (signed Signed) open(purpose string, value any) error {
	if len(signed.Key) != ed25519.PublicKeySize ||
		!ed25519.Verify(signed.Key, append([]byte(purpose), signed.Body...), signed.Signature) {
		return errSignature
	}
	return json.Unmarshal(signed.Body, value)
}

// SignReport signs a report with the computer's key.
func SignReport(key ed25519.PrivateKey, report Report) Signed {
	report.Key = key.Public().(ed25519.PublicKey)
	return sign(key, reportPurpose, report)
}

// OpenReport returns a report whose signature is right.
func OpenReport(signed Signed) (Report, error) {
	var report Report
	if err := signed.open(reportPurpose, &report); err != nil {
		return report, err
	}
	if string(report.Key) != string(signed.Key) {
		return report, errSignature
	}
	return report, nil
}

// boundVerdict is a verdict with the one report it answers, so that it cannot be given to another computer or later.
type boundVerdict struct {
	Verdict
	For   []byte `json:"for"`
	Nonce string `json:"nonce"`
}

// SignVerdict signs the answer to a report with the field's key.
func SignVerdict(key ed25519.PrivateKey, report Report, verdict Verdict) Signed {
	return sign(key, verdictPurpose, boundVerdict{Verdict: verdict, For: report.Key, Nonce: report.Nonce})
}

// OpenVerdict returns the answer to a report, and does not say whose key signed it: that is signed.Key.
func OpenVerdict(signed Signed, report Report) (Verdict, error) {
	var bound boundVerdict
	if err := signed.open(verdictPurpose, &bound); err != nil {
		return Verdict{}, err
	}
	if string(bound.For) != string(report.Key) || bound.Nonce != report.Nonce {
		return Verdict{}, errors.New("the answer is to another question")
	}
	return bound.Verdict, nil
}

// Code is shown on both computers. It comes from both keys, so it differs when somebody stands between the two.
func Code(computer, field ed25519.PublicKey) string {
	sum := sha256.Sum256(append(append([]byte("galaxia-guard code\n"), computer...), field...))
	text := base32.StdEncoding.EncodeToString(sum[:5])
	return text[:4] + "-" + text[4:]
}

// KeyId writes a computer's key as text.
func KeyId(key ed25519.PublicKey) string { return base64.RawURLEncoding.EncodeToString(key) }

func newNonce() string {
	data := make([]byte, 16)
	_, _ = rand.Read(data)
	return hex.EncodeToString(data)
}

// Sign signs a value for another of the field's programs that asks with a key of its own (package join). The purpose
// keeps a signature made for one thing from counting for another.
func Sign(key ed25519.PrivateKey, purpose string, value any) Signed { return sign(key, purpose, value) }

// Open reads what Sign signed, and does not say whose key that was: that is signed.Key.
func (signed Signed) Open(purpose string, value any) error { return signed.open(purpose, value) }

// NewNonce is a word nobody can guess, for telling one question from another.
func NewNonce() string { return newNonce() }
