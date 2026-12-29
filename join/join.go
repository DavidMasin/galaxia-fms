// Package join brings a computer to the robot: a programmer's laptop that comes to the field to put code on it and to see
// its data.
//
// In normal mode the robot is on the field's one network with an address of its own, 10.TE.AM.2, and a computer reaches
// it only with an address on that network too. A small program on the computer (cmd/galaxia-join) asks the field app to
// be let in, with a key of its own. A person at the field says yes once, after comparing the code both show. From then on
// the program takes the address the field gives it whenever it is on the field's network in normal mode, and gives it
// back when it leaves, when the field changes mode and when the field says that its time is over. The field app also
// keeps the computer on the robot's own list, which is what really holds others back (fieldctl/joining.go).
//
// The program runs as the system, so it does what the field tells it in one thing only: that address, which has to be on
// the robot's network and among the numbers kept for this. It does it only for the field whose code a person at the
// computer confirmed, told by its key, since another computer can take the field computer's address.
package join

import (
	"crypto/ed25519"
	"errors"
	"github.com/DavidMasin/galaxia-fms/guard"
	"net/netip"
	"time"
)

// Path is where the field app answers, and PagePath where it helps a new computer along.
const (
	Path        = "/api/join/hello"
	PagePath    = "/join"
	ProgramPath = "/join/galaxia-join.exe"
	// GetPath has the program for a Mac or Linux, by what uname -s and uname -m say there, such as Darwin-arm64.
	GetPath = "/join/get/"
	// PageAddress is the program's own page, for this computer alone.
	PageAddress = "127.0.0.1:8775"
)

// The last numbers of the addresses on the robot's network that the field gives out. The robot's radio gives out 200 to 219
// by itself and the field's 20 to 199, and what is set by hand is below 20.
const (
	FirstHost = 220
	LastHost  = 249
)

// What the field says about a computer.
const (
	Asking = "asking" // Nobody at the field has let it in yet.
	In     = "in"
	Out    = "out" // Somebody at the field said no, or took it off. It asks again only when a person at the computer wants that.
)

// Whether the robot's network is there now.
const (
	Open    = "open"
	Closed  = "closed"
	Unknown = "unknown" // The field cannot tell now, so things stay as they are.
)

// How the computer stands on the robot's own list.
const (
	ListOff     = "off"     // The list does not hold anybody back.
	ListOn      = "on"      // It is on the list.
	ListWaiting = "waiting" // The list may be on, and the field has not put the computer on it yet.
)

// Hello is what a computer says of itself, a few times a minute.
type Hello struct {
	Key []byte `json:"key"`
	// As in guard.Report: a recorded one does not count again.
	Count   int64  `json:"count"`
	Nonce   string `json:"nonce"`
	Session string `json:"session"`

	Name   string `json:"name"`
	System string `json:"system"`
	// The adapter it reaches the field with, and the address on the robot's network it has there.
	Mac     string `json:"mac"`
	Address string `json:"address"`
	// It reaches the robot.
	Robot   bool   `json:"robot"`
	Problem string `json:"problem"`
	// A person at the computer said that the field that answers shows the same code. Without that it takes no address.
	Confirmed bool `json:"confirmed"`
	// Addresses the field gave that another computer turned out to have.
	Taken []string `json:"taken,omitempty"`
	// A person at the computer asks again after Out.
	Again bool `json:"again,omitempty"`
	// The key of the driver station app on this computer, or "": the two are let in as one (fieldctl/joining.go).
	Station string `json:"station,omitempty"`
	// The end of its time that its page showed to somebody; see Ending.
	EndSeen *time.Time `json:"endSeen,omitempty"`
	// The end past which somebody at the computer asks to stay.
	More *time.Time `json:"more,omitempty"`
	// A person at the computer takes the program off: the field forgets it.
	Leaving bool `json:"leaving,omitempty"`
}

// Answer is what the field says to it.
type Answer struct {
	// Empty when the hello did not have the field's word yet, and has to be sent again with it.
	State   string `json:"state"`
	Session string `json:"session"`
	Count   int64  `json:"count"`

	// The field's name and the robot's team.
	Field string `json:"field"`
	Team  int    `json:"team"`
	// The rest is only there once it is let in. Address is the one to take on the robot's network, a /24.
	Address string `json:"address,omitempty"`
	Network string `json:"network,omitempty"`
	// Why the robot cannot be reached now, or what somebody has to do, in plain words.
	Why  string `json:"why,omitempty"`
	List string `json:"list,omitempty"`
	// When it ends by itself, or nil.
	Until *time.Time `json:"until,omitempty"`
	// Only shortly before that end, and after it while the robot may be driving.
	Ending *Ending `json:"ending,omitempty"`
	// While it waits: since when, and who can say yes, in words for whoever sits at the computer.
	Since *time.Time `json:"since,omitempty"`
	Asked string     `json:"asked,omitempty"`
}

const (
	helloPurpose  = "galaxia-join hello\n"
	answerPurpose = "galaxia-join answer\n"
)

type boundAnswer struct {
	Answer
	For   []byte `json:"for"`
	Nonce string `json:"nonce"`
}

var errOther = errors.New("the answer is to another question")

// SignHello signs a hello with the computer's key.
func SignHello(key ed25519.PrivateKey, hello Hello) guard.Signed {
	hello.Key = key.Public().(ed25519.PublicKey)
	return guard.Sign(key, helloPurpose, hello)
}

// OpenHello returns a hello whose signature is right.
func OpenHello(signed guard.Signed) (Hello, error) {
	var hello Hello
	if err := signed.Open(helloPurpose, &hello); err != nil {
		return hello, err
	}
	if string(hello.Key) != string(signed.Key) {
		return hello, errors.New("the key is another one than the signature's")
	}
	return hello, nil
}

// SignAnswer signs the answer to a hello with the field's key.
func SignAnswer(key ed25519.PrivateKey, hello Hello, answer Answer) guard.Signed {
	return guard.Sign(key, answerPurpose, boundAnswer{Answer: answer, For: hello.Key, Nonce: hello.Nonce})
}

// OpenAnswer returns the answer to a hello.
func OpenAnswer(signed guard.Signed, hello Hello) (Answer, error) {
	var bound boundAnswer
	if err := signed.Open(answerPurpose, &bound); err != nil {
		return Answer{}, err
	}
	if string(bound.For) != string(hello.Key) || bound.Nonce != hello.Nonce {
		return Answer{}, errOther
	}
	return bound.Answer, nil
}

// GivenAddress says whether an address is one that a field gives out for a team's robot.
func GivenAddress(address string, team int) bool {
	ip, err := netip.ParseAddr(address)
	if err != nil || !ip.Is4() || team <= 0 {
		return false
	}
	numbers := ip.As4()
	return numbers[0] == 10 && int(numbers[1]) == team/100 && int(numbers[2]) == team%100 &&
		numbers[3] >= FirstHost && numbers[3] <= LastHost
}
