package guard

import (
	"context"
	"crypto/ed25519"
	"encoding/json"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
)

func TestRanges(t *testing.T) {
	policy := Policy{Networks: []string{"10.0.100.0/24", "10.0.100.0/28", "10.59.87.0/24"}, Allow: []Address{
		{Ip: "10.0.100.0"}, {Ip: "10.0.100.5"}, {Ip: "10.0.100.6"}, {Ip: "10.0.100.255"}, {Ip: "192.168.1.1"}, {Ip: "x"}}}
	assert.Equal(t, "10.0.100.16-10.0.100.19,10.0.100.21-10.0.100.254,10.0.100.1-10.0.100.4,10.0.100.7-10.0.100.15,"+
		"10.59.87.0-10.59.87.255", text(policy.blocked4([]netip.Prefix{netip.MustParsePrefix("10.0.100.20/24")})))
	assert.Equal(t, "2000::-3fff:ffff:ffff:ffff:ffff:ffff:ffff:ffff,"+
		"fc00::-fd7a:115c:a1df:ffff:ffff:ffff:ffff:ffff,fd7a:115c:a1e1::-fdff:ffff:ffff:ffff:ffff:ffff:ffff:ffff,"+
		"fe80::-febf:ffff:ffff:ffff:ffff:ffff:ffff:ffff", text(blocked6()))
	assert.Equal(t, "0-67,69-545,547-8790,8792-65535", otherPorts(openUdp))
	assert.Equal(t, "1-65534", otherPorts([]int{65535, 0}))
}

func text(ranges []Range) string {
	var parts []string
	for _, r := range ranges {
		parts = append(parts, r.String())
	}
	return strings.Join(parts, ",")
}

func TestSignatures(t *testing.T) {
	_, computer, _ := ed25519.GenerateKey(nil)
	_, field, _ := ed25519.GenerateKey(nil)
	signed := SignReport(computer, Report{Name: "a", Nonce: "1"})
	report, err := OpenReport(signed)
	require.NoError(t, err)

	other := signed
	other.Key = field.Public().(ed25519.PublicKey)
	_, err = OpenReport(other)
	assert.Error(t, err)

	answer := SignVerdict(field, report, Verdict{State: In})
	verdict, err := OpenVerdict(answer, report)
	require.NoError(t, err)
	assert.Equal(t, In, verdict.State)
	// The answer to one report is none to another, and a report is no answer.
	next := report
	next.Nonce = "2"
	_, err = OpenVerdict(answer, next)
	assert.Error(t, err)
	_, err = OpenVerdict(signed, report)
	assert.Error(t, err)
}

// pretendFirewall keeps the last policy.
type pretendFirewall struct {
	policy *Policy
	off    bool
}

func (firewall *pretendFirewall) list() Policy { return *firewall.policy }

func (firewall *pretendFirewall) Apply(_ context.Context, policy Policy, _ []netip.Prefix) error {
	firewall.policy = &policy
	return nil
}

func (firewall *pretendFirewall) Check(_ context.Context, policy Policy, _ []netip.Prefix) error {
	if firewall.off {
		return ErrOff
	}
	if firewall.policy == nil || firewall.policy.Revision() != policy.Revision() {
		return errMissing
	}
	return nil
}

func (firewall *pretendFirewall) Clear(context.Context) error {
	firewall.policy = nil
	return nil
}

func TestGuardFollowsOneField(t *testing.T) {
	_, first, _ := ed25519.GenerateKey(nil)
	_, second, _ := ed25519.GenerateKey(nil)
	key, verdict, down := first, Verdict{State: Asking}, false
	var last Report
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var signed Signed
		_ = json.NewDecoder(r.Body).Decode(&signed)
		report, err := OpenReport(signed)
		if err != nil || down {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		last = report
		_ = json.NewEncoder(w).Encode(SignVerdict(key, report, verdict))
	}))
	defer server.Close()
	folder, firewall, ctx := t.TempDir(), &pretendFirewall{}, context.Background()
	start := func() *Guard {
		guard, err := New(folder, strings.TrimPrefix(server.URL, "http://"), firewall)
		require.NoError(t, err)
		return guard
	}
	guard := start()
	guard.step(ctx)
	status, err := ReadStatus(folder)
	require.NoError(t, err)
	assert.Equal(t, Asking, status.State)
	assert.Equal(t, Code(last.Key, first.Public().(ed25519.PublicKey)), status.Code)
	assert.Empty(t, last.Field)
	assert.Nil(t, firewall.policy)

	list := Policy{Rule: Chosen, Networks: []string{"10.0.100.0/24"}, Allow: []Address{{Ip: "10.0.100.5"}}}
	verdict = Verdict{State: In, Policy: &list}
	// A field that nobody confirmed here, which may be anybody at its address, changes nothing.
	guard.step(ctx)
	assert.Nil(t, firewall.policy)
	assert.Equal(t, notConfirmed, last.Problem)
	assert.Error(t, Confirm(folder, "ABCD-EFGH"))
	require.NoError(t, Confirm(folder, " "+strings.ToLower(status.Code)))
	guard.step(ctx)
	assert.Equal(t, list.withFloor(guard.state.Address), firewall.list())
	guard.step(ctx)
	assert.Equal(t, list.Revision(), last.Applied)

	// Another computer at the field's address opens nothing.
	key, verdict = second, Verdict{State: In, Policy: &Policy{}}
	guard.step(ctx)
	assert.Equal(t, list.withFloor(guard.state.Address), firewall.list())
	verdict = Verdict{State: Out}
	guard.step(ctx)
	assert.Equal(t, list.withFloor(guard.state.Address), firewall.list())

	// Nor does a field that is away, also when the computer starts again and somebody took the rules out.
	down, firewall.policy = true, nil
	guard = start()
	guard.step(ctx)
	assert.Equal(t, list.withFloor(guard.state.Address), firewall.list())
	assert.True(t, guard.status.Enforced)

	// In without a list is a field that has just started.
	down, key, verdict = false, first, Verdict{State: In}
	guard.step(ctx)
	assert.Equal(t, list.withFloor(guard.state.Address), firewall.list())

	firewall.off = true
	guard.step(ctx)
	assert.Equal(t, "", last.Applied)
	assert.Equal(t, ErrOff.Error(), last.Problem)
	assert.False(t, guard.status.Enforced)
	firewall.off = false

	// A rule from a newer field leaves the computer open, and says so.
	verdict = Verdict{State: In, Policy: &Policy{Rule: "later"}}
	guard.step(ctx)
	assert.Nil(t, firewall.policy)
	assert.Contains(t, guard.status.Problem, "too old")
	assert.False(t, guard.status.Enforced)
	verdict.Policy = &list
	guard.step(ctx)
	assert.NotNil(t, firewall.policy)

	// The camera program's list: kept when the field does not say, and gone when the field takes the computer off.
	guard.ViewersFile = folder + "/viewers.json"
	verdict.Viewers = []string{"10.0.100.5"}
	guard.step(ctx)
	verdict.Viewers = nil
	guard.step(ctx)
	assert.Equal(t, []string{"10.0.100.5"}, ReadViewers(guard.ViewersFile))
	assert.Equal(t, []string{"10.0.100.5"}, last.Viewers)

	verdict = Verdict{State: Out}
	guard.step(ctx)
	assert.Nil(t, firewall.policy)
	assert.NoFileExists(t, guard.ViewersFile)

	require.NoError(t, FollowAnew(folder, ""))
	key, verdict = second, Verdict{State: In, Policy: &list}
	guard = start()
	guard.step(ctx)
	require.NoError(t, Confirm(folder, guard.status.Code))
	guard.step(ctx)
	assert.Equal(t, list.withFloor(guard.state.Address), firewall.list())
}

func TestNoListClosesTheFloor(t *testing.T) {
	// The worst list a field could send: nobody at all, or the field computer under a wrong adapter.
	for _, allow := range [][]Address{nil, {{Ip: "10.0.100.5", Mac: "02:00:00:00:00:66"}}} {
		policy := Policy{Rule: Nobody, Networks: []string{"10.0.100.0/24", "10.59.87.0/24"}, Allow: allow}.
			withFloor("10.0.100.7:8770")
		blocked := func(ip string) bool {
			address := netip.MustParseAddr(ip)
			for _, r := range policy.blocked4(nil) {
				if !address.Less(r.From) && !r.To.Less(address) {
					return true
				}
			}
			return false
		}
		for what, ip := range map[string]string{"the FMS": "10.0.100.5", "the field app": "10.0.100.7",
			"the field radio": "10.0.100.2", "the robot's radio": "10.59.87.1", "the robot": "10.59.87.2",
			"the robot's gateway": "10.59.87.4"} {
			assert.False(t, blocked(ip), what)
		}
		assert.True(t, blocked("10.0.100.4"))
		assert.True(t, blocked("10.59.87.20"))
		for _, peer := range policy.Allow {
			assert.Empty(t, peer.Mac)
		}
	}
}

func TestWhatAListMayBlock(t *testing.T) {
	own := []netip.Prefix{netip.MustParsePrefix("172.20.3.4/20")}
	for network, may := range map[string]bool{"10.0.100.0/24": true, "10.0.0.0/8": false, "0.0.0.0/0": false,
		"8.8.8.0/24": false, "172.20.0.0/20": true, "172.20.0.0/16": false, "fe80::/64": false} {
		assert.Equal(t, may, mayBlock(netip.MustParsePrefix(network), own), network)
	}
	policy := Policy{Networks: []string{"10.0.100.0/24"}}
	assert.Empty(t, policy.blockedRanges6(own), "at home")
	assert.NotEmpty(t, policy.blockedRanges6(append(own, netip.MustParsePrefix("10.0.100.20/24"))))
}
