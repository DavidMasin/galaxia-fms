package fieldctl

import (
	"context"
	"github.com/stretchr/testify/assert"
	"strings"
	"testing"
	"time"
)

func TestPortList(t *testing.T) {
	assert.Equal(t, "1-6,8", PortList([]int{8, 1, 2, 3, 4, 5, 6}))
	assert.Equal(t, "7", PortList([]int{7}))
	assert.Equal(t, "1,3,5-6", PortList([]int{1, 3, 5, 6}))
	assert.Equal(t, "", PortList(nil))
}

func TestProCurveCommandsFmsMode(t *testing.T) {
	commands := strings.Join(ProCurveCommands(DefaultProfile(), "fms"), "\n")
	// The field VLAN keeps the FMS computer and carries the access point untagged; each station gets its VLAN,
	// tagged to the access point.
	assert.Contains(t, commands, "vlan 100\nname \"FIELD\"\nuntagged 7-9\nexit")
	assert.Contains(t, commands, "vlan 10\nname \"RED1\"\nuntagged 1\ntagged 7\nexit")
	assert.Contains(t, commands, "vlan 60\nname \"BLUE3\"\nuntagged 6\ntagged 7\nexit")
	assert.True(t, strings.HasPrefix(commands, "configure\n"))
	assert.True(t, strings.HasSuffix(commands, "write memory\nend"))
}

func TestProCurveCommandsNormalMode(t *testing.T) {
	commands := strings.Join(ProCurveCommands(DefaultProfile(), "normal"), "\n")
	// Every port goes to the field VLAN, and the access point stops carrying the station VLANs.
	assert.Contains(t, commands, "vlan 100\nname \"FIELD\"\nuntagged 1-9\nexit")
	assert.Contains(t, commands, "vlan 10\nname \"RED1\"\nno tagged 7\nexit")
	assert.NotContains(t, commands, "\ntagged ")
	// The VLAN that gains ports comes first, so no port is ever left without an untagged VLAN.
	assert.Less(t, strings.Index(commands, "vlan 100"), strings.Index(commands, "vlan 10\n"))
}

func TestParseSwitchIdentity(t *testing.T) {
	identity := ParseSwitchIdentity("ProCurve J9021A Switch 2810-24G\nPress any key to continue\n" +
		" Status and Counters - General System Information\n  System Name        : Field\n" +
		"  Software revision  : N.11.25\n")
	assert.Equal(t, "J9021A", identity.ProductCode)
	assert.Equal(t, "N.11.25", identity.Firmware)
	assert.Equal(t, "Field", identity.Name)
	assert.Contains(t, identity.Model, "2810-24G")
}

// fakeTerminal plays a ProCurve's side of a session from a script of prompts.
type fakeTerminal struct {
	pending []string
	sent    []string
	answer  func(sent string) string
}

func (fake *fakeTerminal) Send(text string) {
	fake.sent = append(fake.sent, text)
	fake.pending = append(fake.pending, fake.answer(text))
}

func (fake *fakeTerminal) ReadUntil(done func(string) bool, timeout time.Duration) (string, error) {
	if len(fake.pending) == 0 {
		return "", nil
	}
	text := fake.pending[0]
	fake.pending = fake.pending[1:]
	return text, nil
}

func (fake *fakeTerminal) Command(command string, timeout time.Duration) (string, error) {
	fake.sent = append(fake.sent, command)
	if strings.HasPrefix(command, "bogus") {
		return "Invalid input: bogus\nField(config)# ", nil
	}
	return "Field(config)# ", nil
}

func (fake *fakeTerminal) Close() error { return nil }

func TestProCurveApplyLogsInAndSends(t *testing.T) {
	profile := DefaultProfile()
	profile.Switch.Driver, profile.Switch.Password = "procurve", "secret"
	terminal := &fakeTerminal{
		pending: []string{"ProCurve J9021A Switch 2810-24G\nPress any key to continue"},
		answer: func(sent string) string {
			switch sent {
			case "\r":
				return "Password: "
			case "secret\r":
				return "Field# "
			}
			return ""
		},
	}
	procurve := &ProCurve{profile: profile, dial: func(context.Context, SwitchSettings) (Terminal, error) {
		return terminal, nil
	}}
	var log []string
	err := procurve.Apply(context.Background(), "fms", func(line string) { log = append(log, line) })
	assert.Nil(t, err)
	assert.Contains(t, terminal.sent, "secret\r")
	assert.Contains(t, terminal.sent, "no page")
	assert.Contains(t, terminal.sent, "vlan 10")
	assert.Equal(t, "end", terminal.sent[len(terminal.sent)-1])

	profile.Modes["fms"].Switch.ExtraCommands = []string{"bogus command"}
	terminal.pending = []string{"Field# "}
	err = procurve.Apply(context.Background(), "fms", func(string) {})
	if assert.NotNil(t, err) {
		assert.Contains(t, err.Error(), "refused")
	}
}
