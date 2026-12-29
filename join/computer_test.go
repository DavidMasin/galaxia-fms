package join

import (
	"context"
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"github.com/DavidMasin/galaxia-fms/guard"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// pretendField answers as the field app does, with what the test says.
type pretendField struct {
	key    ed25519.PrivateKey
	answer Answer
	broken bool
	hellos []Hello
}

func (field *pretendField) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	var signed guard.Signed
	_ = json.NewDecoder(r.Body).Decode(&signed)
	hello, err := OpenHello(signed)
	if err != nil || field.broken {
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	field.hellos = append(field.hellos, hello)
	answer := Answer{Session: "word"}
	if hello.Session == "word" {
		answer = field.answer
		answer.Session, answer.Count = "word", hello.Count
	}
	_ = json.NewEncoder(w).Encode(SignAnswer(field.key, hello, answer))
}

func (field *pretendField) last() Hello { return field.hellos[len(field.hellos)-1] }

// pretendNetwork is the computer's adapters.
type pretendNetwork struct {
	own    []net.Interface
	have   map[string][]netip.Prefix
	taken  []string
	lost   string
	asked  []string // Everything that was changed.
	broken bool
}

func (network *pretendNetwork) Add(adapter net.Interface, address netip.Prefix) error {
	network.asked = append(network.asked, "add "+adapter.Name+" "+address.String())
	if slices.Contains(network.taken, address.Addr().String()) {
		return ErrTaken
	}
	network.have[adapter.Name] = append(network.have[adapter.Name], address)
	return nil
}

func (network *pretendNetwork) Lost(_ net.Interface, address netip.Prefix) bool {
	return address.Addr().String() == network.lost
}

func (network *pretendNetwork) Remove(adapter net.Interface, address netip.Prefix) error {
	if network.broken {
		return errors.New("Windows says no")
	}
	network.asked = append(network.asked, "remove "+adapter.Name+" "+address.String())
	network.have[adapter.Name] = slices.DeleteFunc(network.have[adapter.Name],
		func(prefix netip.Prefix) bool { return prefix == address })
	return nil
}

const givenIp = "10.59.87.220"

// newPretend is a laptop on the field's network, which is 127.0.0.0/8 here, on Wi-Fi. It has a cable elsewhere too.
func newPretend(t *testing.T) (*Computer, *pretendField, *pretendNetwork) {
	_, key, err := ed25519.GenerateKey(nil)
	require.NoError(t, err)
	field := &pretendField{key: key, answer: Answer{State: In, Team: 5987, Field: "Workshop", Address: givenIp, Network: Open}}
	server := httptest.NewServer(field)
	t.Cleanup(server.Close)
	network := &pretendNetwork{have: map[string][]netip.Prefix{
		"wifi": {netip.MustParsePrefix("127.0.0.77/8")}, "cable": {netip.MustParsePrefix("192.168.1.50/24")}}}
	for _, name := range []string{"cable", "wifi"} {
		network.own = append(network.own, net.Interface{Name: name, Flags: net.FlagUp,
			HardwareAddr: net.HardwareAddr{0xa4, 0x5e, 0x60, 0, 0, byte(len(name))}})
	}
	return onThis(t, t.TempDir(), strings.TrimPrefix(server.URL, "http://"), network), field, network
}

func onThis(t *testing.T, folder, address string, network *pretendNetwork) *Computer {
	computer, err := New(folder, address, network)
	require.NoError(t, err)
	computer.adapters = func() ([]net.Interface, error) { return network.own, nil }
	computer.prefixes = func(adapter net.Interface) []netip.Prefix { return slices.Clone(network.have[adapter.Name]) }
	computer.Dial = func(context.Context, string) error { return nil }
	computer.Ping = func(context.Context, string) bool { return false }
	computer.sendsFrom = func(string) string { return givenIp }
	return computer
}

func confirm(t *testing.T, computer *Computer) {
	require.NoError(t, computer.Confirm(computer.Status().Key))
}

func TestOnlyOneAddressOnTheFieldsAdapter(t *testing.T) {
	computer, field, network := newPretend(t)
	before := slices.Clone(network.have["cable"])
	status := computer.step(t.Context())
	assert.Equal(t, In, status.State)
	assert.Empty(t, network.asked, "nothing before a person here said that the code is the same")
	assert.NotEmpty(t, status.Code)
	confirm(t, computer)
	status = computer.step(t.Context())
	assert.Equal(t, []string{"add wifi 10.59.87.220/24"}, network.asked)
	assert.Equal(t, givenIp, status.Address)
	assert.True(t, status.Deploy)
	computer.step(t.Context())
	assert.Len(t, network.asked, 1, "once is enough")
	assert.Equal(t, givenIp, field.last().Address)
	assert.Equal(t, before, network.have["cable"])

	// It is taken off when the field says so, whichever way.
	for label, answer := range map[string]Answer{"the mode": {State: In, Team: 5987, Address: givenIp, Network: Closed},
		"taken off": {State: Out, Why: "no"}, "asking again": {State: Asking},
		"no address": {State: In, Team: 5987, Network: Open}} {
		field.answer = Answer{State: In, Team: 5987, Address: givenIp, Network: Open}
		require.Equal(t, givenIp, computer.step(t.Context()).Address, label)
		field.answer = answer
		assert.Empty(t, computer.step(t.Context()).Address, label)
		assert.Equal(t, "remove wifi 10.59.87.220/24", network.asked[len(network.asked)-1], label)
		assert.Len(t, network.have["wifi"], 1, label)
	}
	// And when the program ends.
	field.answer = Answer{State: In, Team: 5987, Address: givenIp, Network: Open}
	ctx, cancel := context.WithCancel(t.Context())
	computer.Every = 10 * time.Millisecond
	ended := make(chan struct{})
	go func() { computer.Run(ctx); close(ended) }()
	require.Eventually(t, func() bool { return computer.Status().Address == givenIp }, 5*time.Second, 5*time.Millisecond)
	cancel()
	<-ended
	assert.Len(t, network.have["wifi"], 1)
}

func TestTheFieldCannotGiveAnyAddress(t *testing.T) {
	computer, field, network := newPretend(t)
	computer.step(t.Context())
	confirm(t, computer)
	for _, address := range []string{"10.59.87.2", "10.59.87.1", "10.59.87.4", "10.59.87.9", "10.59.87.219", "10.59.87.250",
		"10.0.100.6", "10.0.100.5", "10.2.54.220", "192.168.1.1", "8.8.8.8", "", "10.59.87.220/8", "::1"} {
		field.answer.Address = address
		status := computer.step(t.Context())
		assert.Empty(t, status.Address, address)
		assert.NotEmpty(t, status.Problem, address)
	}
	assert.Empty(t, network.asked)
}

func TestAnotherComputerInTheFieldsPlace(t *testing.T) {
	computer, field, network := newPretend(t)
	computer.step(t.Context())
	confirm(t, computer)
	require.Equal(t, givenIp, computer.step(t.Context()).Address)

	// Even with the same address of its own there.
	_, stranger, _ := ed25519.GenerateKey(nil)
	own := field.key
	field.key = stranger
	assert.Empty(t, computer.step(t.Context()).Address)
	assert.Len(t, network.have["wifi"], 1)
	field.key = own
	require.Equal(t, givenIp, computer.step(t.Context()).Address)

	// At home somebody else has the field computer's address: it learns nothing but a key, and nothing it says is done.
	network.have["wifi"] = []netip.Prefix{netip.MustParsePrefix("127.0.0.99/8"), netip.MustParsePrefix(givenIp + "/24")}
	field.key, field.hellos, network.asked = stranger, nil, nil
	status := computer.step(t.Context())
	assert.True(t, status.Replaced)
	assert.Empty(t, status.Address)
	assert.Equal(t, []string{"remove wifi 10.59.87.220/24"}, network.asked)
	computer.step(t.Context())
	assert.Len(t, network.asked, 1)
	for _, hello := range field.hellos {
		assert.Empty(t, hello.Name+hello.System+hello.Mac+hello.Address+hello.Station)
	}
	// A press that was meant for the field before does not follow this one.
	assert.Error(t, computer.Confirm(own.Public().(ed25519.PublicKey)))

	field.key = own
	assert.Equal(t, givenIp, computer.step(t.Context()).Address, "back at the field it goes on by itself")
}

func TestOnAnotherNetworkItDoesNothing(t *testing.T) {
	computer, field, network := newPretend(t)
	computer.step(t.Context())
	confirm(t, computer)
	computer.step(t.Context())
	network.have["wifi"] = []netip.Prefix{netip.MustParsePrefix("192.168.1.7/24"), netip.MustParsePrefix(givenIp + "/24")}
	asked := len(field.hellos)
	status := computer.step(t.Context())
	assert.False(t, status.Found)
	assert.Contains(t, status.Problem, "not on the field's network")
	assert.Equal(t, []netip.Prefix{netip.MustParsePrefix("192.168.1.7/24")}, network.have["wifi"])
	computer.step(t.Context())
	assert.Len(t, field.hellos, asked, "nobody is asked anything there")
}

func TestAnAddressThatSomebodyHas(t *testing.T) {
	computer, field, network := newPretend(t)
	computer.step(t.Context())
	confirm(t, computer)
	network.taken = []string{givenIp}
	status := computer.step(t.Context())
	assert.Empty(t, status.Address)
	assert.Contains(t, status.Problem, "another computer's")
	computer.step(t.Context())
	assert.Contains(t, field.last().Taken, givenIp)
	field.answer.Address = "10.59.87.221"
	assert.Equal(t, "10.59.87.221", computer.step(t.Context()).Address)
}

// Two computers can take one address in the same moment, and Windows takes it from one of them only afterwards.
func TestAnAddressThatIsLostLater(t *testing.T) {
	computer, field, network := newPretend(t)
	computer.step(t.Context())
	confirm(t, computer)
	assert.Equal(t, givenIp, computer.step(t.Context()).Address)
	network.lost = givenIp
	status := computer.step(t.Context())
	assert.Empty(t, status.Address)
	assert.False(t, status.Deploy)
	assert.Contains(t, status.Problem, "another computer's")
	assert.Equal(t, []string{"add wifi 10.59.87.220/24", "remove wifi 10.59.87.220/24"}, network.asked)
	field.answer.Address = "10.59.87.221"
	assert.Equal(t, "10.59.87.221", computer.step(t.Context()).Address)
	assert.Contains(t, field.last().Taken, givenIp, "the field knows it, and gives another one")
}

func TestAnAddressSetByHandIsLeftAlone(t *testing.T) {
	computer, _, network := newPretend(t)
	network.have["wifi"] = append(network.have["wifi"], netip.MustParsePrefix("10.59.87.20/24"))
	computer.step(t.Context())
	confirm(t, computer)
	status := computer.step(t.Context())
	assert.Equal(t, "10.59.87.20", status.Address)
	assert.True(t, status.Own)
	computer.giveBack("the end")
	assert.Empty(t, network.asked)
}

func TestAfterARestartAndTakingItOff(t *testing.T) {
	computer, _, network := newPretend(t)
	computer.step(t.Context())
	confirm(t, computer)
	computer.step(t.Context())

	// The program was killed: the next start knows its key, its field and its address.
	again := onThis(t, computer.folder, "", network)
	again.field = computer.field
	assert.Equal(t, computer.Status().Id, again.step(t.Context()).Id)
	assert.Equal(t, givenIp, again.Status().Address)
	assert.Len(t, network.asked, 1)

	// Taking it off needs no field, and says so when Windows does not let go.
	network.broken = true
	last := onThis(t, computer.folder, "", network)
	last.giveBack("test")
	assert.NotNil(t, last.kept.Given, "it is tried again")
	network.broken = false
	last.giveBack("test")
	assert.Len(t, network.have["wifi"], 1)
	assert.Nil(t, last.kept.Given)

	// Setting it up anew asks for the code again.
	require.NoError(t, Prepare(computer.folder, "", ""))
	assert.False(t, onThis(t, computer.folder, computer.field, network).step(t.Context()).Confirmed)
}

func TestTheFieldAppIsClosedForAWhile(t *testing.T) {
	computer, field, network := newPretend(t)
	computer.step(t.Context())
	confirm(t, computer)
	computer.step(t.Context())
	field.broken = true
	status := computer.step(t.Context())
	assert.Equal(t, givenIp, status.Address, "whoever works on the robot goes on")
	assert.Equal(t, Unknown, status.Network)
	assert.Equal(t, givenIp, computer.step(t.Context()).Address)
	computer.answered = time.Now().Add(-quietLimit - time.Second)
	assert.Empty(t, computer.step(t.Context()).Address)
	assert.Len(t, network.have["wifi"], 1)

	// Not beyond its own end.
	field.broken = false
	soon := time.Now().Add(-time.Second)
	field.answer.Until = &soon
	require.Equal(t, givenIp, computer.step(t.Context()).Address)
	field.broken = true
	assert.Empty(t, computer.step(t.Context()).Address)
}

func TestAskingAgain(t *testing.T) {
	computer, field, _ := newPretend(t)
	field.answer = Answer{State: Out, Why: "Somebody said no."}
	assert.Equal(t, "Somebody said no.", computer.step(t.Context()).Why)
	assert.False(t, field.last().Again)
	computer.AskAgain()
	computer.step(t.Context())
	assert.True(t, field.last().Again)
	computer.step(t.Context())
	assert.False(t, field.last().Again)
}

func TestAnswersAreForOneQuestion(t *testing.T) {
	_, field, _ := ed25519.GenerateKey(nil)
	_, key, _ := ed25519.GenerateKey(nil)
	hello := Hello{Key: key.Public().(ed25519.PublicKey), Nonce: "one"}
	signed := SignAnswer(field, hello, Answer{State: In})
	_, err := OpenAnswer(signed, hello)
	assert.NoError(t, err)
	hello.Nonce = "two"
	_, err = OpenAnswer(signed, hello)
	assert.Error(t, err)
	_, err = OpenHello(signed)
	assert.Error(t, err)
}

func TestThePageIsForThisComputer(t *testing.T) {
	computer, _, _ := newPretend(t)
	computer.step(t.Context())
	page := computer.Page()
	ask := func(method, path, host string, headers map[string]string, body string) int {
		request := httptest.NewRequest(method, path, strings.NewReader(body))
		request.Host = host
		for name, value := range headers {
			request.Header.Set(name, value)
		}
		recorder := httptest.NewRecorder()
		page.ServeHTTP(recorder, request)
		return recorder.Code
	}
	for _, path := range []string{"/", "/page.js", "/icon.svg", "/tokens.css", "/api/status"} {
		assert.Equal(t, 200, ask("GET", path, PageAddress, nil, ""), path)
	}
	data, _ := json.Marshal(map[string][]byte{"key": computer.Status().Key})
	for label, headers := range map[string]map[string]string{"another site": {"Origin": "http://evil.example"},
		"no origin, but told by the browser": {"Sec-Fetch-Site": "cross-site"}} {
		assert.Equal(t, 403, ask("POST", "/api/confirm", PageAddress, headers, string(data)), label)
	}
	assert.Equal(t, 403, ask("GET", "/api/status", "evil.example:8775", nil, ""), "a name that was made to lead here")
	assert.Equal(t, 409, ask("POST", "/api/confirm", PageAddress, nil, `{"key":"AAAA"}`))
	assert.Nil(t, computer.confirmed)
	assert.Equal(t, 200, ask("POST", "/api/confirm", PageAddress, map[string]string{"Origin": "http://" + PageAddress}, string(data)))
	assert.NotNil(t, computer.confirmed)
}

func TestADamagedFileIsSaid(t *testing.T) {
	folder := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(folder, "join.json"), []byte("{"), 0o600))
	_, err := New(folder, "", nil)
	assert.ErrorContains(t, err, "does not read")
}
