package join

import (
	"context"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestWhatIsBetweenHereAndTheRobot(t *testing.T) {
	refused := &net.OpError{Op: "dial", Err: os.NewSyscallError("connect", syscall.ECONNREFUSED)}
	for name, test := range map[string]struct {
		open    string // The ports that answer.
		refuses bool
		pings   string
		from    string
		list    string
		states  string
		says    string
	}{
		"all is well":             {open: "22 5810 80", states: "robot ok, code ok, program ok, page ok", says: "is running"},
		"no program":              {open: "22", refuses: true, states: "robot ok, code ok, program warn", says: "Deploy one"},
		"no place for code":       {open: "5810", states: "robot ok, code bad", says: "Restart the robot"},
		"it only says no":         {refuses: true, states: "robot ok, code bad", says: "Restart the robot"},
		"the list holds it back":  {pings: "10.59.87.2", list: ListWaiting, states: "robot ok, code bad", says: "robot's list"},
		"something holds it back": {pings: "10.59.87.2", list: ListOn, states: "robot ok, code bad", says: "who can reach"},
		"the radio only":          {pings: "10.59.87.1", states: "robot bad", says: "cable between its radio"},
		"nothing":                 {states: "robot bad", says: "Switch the robot on"},
		"a VPN":                   {from: "10.8.0.3", states: "way bad", says: "VPN"},
		"a VPN that is no matter": {open: "22 5810", from: "10.8.0.3", states: "robot ok, code ok, program ok", says: "takes code"},
	} {
		computer, field, _ := newPretend(t)
		field.answer.List = test.list
		computer.Dial = func(_ context.Context, address string) error {
			_, port, _ := net.SplitHostPort(address)
			switch {
			case strings.Contains(" "+test.open+" ", " "+port+" "):
				return nil
			case test.refuses:
				return refused
			}
			return os.ErrDeadlineExceeded
		}
		computer.Ping = func(_ context.Context, address string) bool { return test.pings == address }
		if test.from != "" {
			computer.sendsFrom = func(string) string { return test.from }
		}
		computer.step(t.Context())
		confirm(t, computer)
		status := computer.step(t.Context())
		var states, says []string
		for _, check := range status.Checks {
			states = append(states, check.Id+" "+check.State)
			says = append(says, check.Words+" "+check.Fix)
			assert.Equal(t, check.State != CheckOk, check.Fix != "", "%s: whatever is missing has a way to fix it", name)
		}
		assert.Equal(t, test.states, strings.Join(states, ", "), name)
		assert.Contains(t, strings.Join(says, " "), test.says, name)
		assert.Equal(t, strings.Contains(test.open, "22"), status.Deploy, name)
	}
}

func TestLeavingAtThePage(t *testing.T) {
	computer, field, network := newPretend(t)
	computer.Every = time.Hour
	ended := make(chan struct{})
	go func() { computer.Run(t.Context()); close(ended) }()
	require.Eventually(t, func() bool { return computer.Status().Code != "" }, 5*time.Second, 5*time.Millisecond)
	confirm(t, computer)
	require.Eventually(t, func() bool { return computer.Status().Address != "" }, 5*time.Second, 5*time.Millisecond)

	leave := func(headers map[string]string) int {
		request := httptest.NewRequest(http.MethodPost, "/api/leave", nil)
		request.Host = PageAddress
		for name, value := range headers {
			request.Header.Set(name, value)
		}
		recorder := httptest.NewRecorder()
		computer.Page().ServeHTTP(recorder, request)
		return recorder.Code
	}
	assert.Equal(t, http.StatusForbidden, leave(map[string]string{"Origin": "http://evil.example"}))
	network.broken = true
	assert.Equal(t, http.StatusConflict, leave(nil), "it says so when the address stays")
	assert.False(t, computer.Left())
	network.broken = false
	assert.Equal(t, http.StatusOK, leave(nil))
	<-ended
	assert.True(t, computer.Left())
	assert.Len(t, network.have["wifi"], 1)
	assert.True(t, field.last().Leaving, "the field knows")
}

// At home, or with a field that nobody here confirmed, nobody is told anything.
func TestLeavingTellsOnlyItsOwnField(t *testing.T) {
	computer, field, _ := newPretend(t)
	computer.step(t.Context())
	asked := len(field.hellos)
	require.NoError(t, computer.leave(t.Context()))
	assert.Len(t, field.hellos, asked)
}

// The page works while the program waits for nothing, and the files of the page are there.
func TestThePageHasWhatItAsksFor(t *testing.T) {
	page := string(UiFile("page.html"))
	script, err := os.ReadFile(filepath.Join("ui", "page.js"))
	require.NoError(t, err)
	for _, part := range strings.Split(string(script), `$("`)[1:] {
		id := part[:strings.Index(part, `"`)]
		assert.Contains(t, page, `id="`+id+`"`)
	}
}

type leavesOff struct{ Addresses }

func (leavesOff) LeftOff() bool { return true }

func TestWhatCouldNotBePutBackIsSaid(t *testing.T) {
	assert.Empty(t, (&Computer{addresses: NewAddresses()}).leftOver())
	left := (&Computer{addresses: leavesOff{NewAddresses()}}).leftOver()
	if assert.Len(t, left, 1) {
		assert.Equal(t, CheckWarn, left[0].State)
		assert.Contains(t, left[0].Fix, "Restart this computer")
	}
}
