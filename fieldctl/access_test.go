package fieldctl

import (
	"bufio"
	"context"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/DavidMasin/galaxia-fms/secrets"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.zx2c4.com/wireguard/device"
	"golang.zx2c4.com/wireguard/tun/netstack"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// accessField is a pretend field with an ARP table and a Galaxia the tests set.
type accessField struct {
	*SimulatedHardware
	mutex      sync.Mutex
	macs       map[string]string
	forwarding bool
	// Galaxia: the accounts by username (the password is "right"), tokens given out, and the devices it reports.
	accounts map[string]accessAccount
	tokens   map[string]string
	devices  []galaxiaDevice
	logins   int
	headers  http.Header
	robot    net.Listener
	galaxia  *httptest.Server
}

func (field *accessField) Neighbors(context.Context) ([]Neighbor, error) {
	field.mutex.Lock()
	defer field.mutex.Unlock()
	var neighbors []Neighbor
	for ip, mac := range field.macs {
		neighbors = append(neighbors, Neighbor{Ip: ip, Mac: mac})
	}
	return neighbors, nil
}

func (field *accessField) Forwarding() bool { return field.forwarding }

func (field *accessField) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	field.mutex.Lock()
	defer field.mutex.Unlock()
	token := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
	if cookie, err := r.Cookie("session_token"); err == nil {
		token = cookie.Value
	}
	switch r.Method + " " + r.URL.Path {
	case "POST /api/v1/auth/login":
		field.logins++
		field.headers = r.Header.Clone()
		var body map[string]string
		_ = json.NewDecoder(r.Body).Decode(&body)
		account, ok := field.accounts[body["username"]]
		if !ok || body["password"] != "right" {
			writeTestJson(w, http.StatusUnauthorized, map[string]string{"error": "wrong username or password"})
			return
		}
		token = fmt.Sprintf("gapp_%d", field.logins)
		field.tokens[token] = body["username"]
		writeTestJson(w, http.StatusOK, map[string]any{"token": token, "account": account})
	case "POST /api/v1/auth/logout":
		delete(field.tokens, token)
		w.WriteHeader(http.StatusNoContent)
	case "GET /api/v1/auth":
		account, ok := field.accounts[field.tokens[token]]
		if !ok {
			writeTestJson(w, http.StatusUnauthorized, map[string]string{"error": "sign in again"})
			return
		}
		writeTestJson(w, http.StatusOK, map[string]any{"account": account})
	case "GET /api/v1/auth/devices":
		writeTestJson(w, http.StatusOK, map[string]any{"devices": field.devices})
	default:
		http.NotFound(w, r)
	}
}

func writeTestJson(w http.ResponseWriter, status int, value any) {
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

const (
	accessPhone  = "10.0.100.60"
	accessLaptop = "10.0.100.120"
)

func newAccessField(t *testing.T) (*accessField, *Controller, *LoginAccess) {
	base := secrets.Base
	secrets.Base = t.TempDir()
	t.Cleanup(func() { secrets.Base = base })
	profile := DefaultProfile()
	profile.SetPath(filepath.Join(t.TempDir(), "galaxia-field.yaml"))
	profile.Internet = InternetSettings{Router: "10.0.100.9", Wifi: true}
	profile.Fms.Token = "the field app's"
	profile.Access = AccessSettings{On: true, Welcome: true, Robot: true}
	field := &accessField{SimulatedHardware: NewSimulatedHardware(profile, "normal"),
		macs:     map[string]string{accessPhone: "7a:11:22:33:44:55", accessLaptop: "8c:16:45:00:00:99"},
		accounts: map[string]accessAccount{}, tokens: map[string]string{}}
	for name, permissions := range map[string][]string{"dana": {permRobot, permRobotCode}, "noa": {permRobot}, "gil": {"view"}} {
		field.accounts[name] = accessAccount{Username: name, Name: strings.ToUpper(name[:1]) + name[1:], Permissions: permissions}
	}
	field.accounts["visitors"] = accessAccount{Username: "visitors", Role: "team", Team: 1690, Permissions: []string{permRobot}}
	field.accounts["ours"] = accessAccount{Username: "ours", Role: "team", Team: 5987, Permissions: []string{permRobot}}
	field.accounts["nobody"] = accessAccount{Username: "nobody", Role: "team", Permissions: []string{permRobot}}
	field.galaxia = httptest.NewServer(field)
	t.Cleanup(field.galaxia.Close)
	profile.Fms.Url = field.galaxia.URL
	var err error
	field.robot, err = net.Listen("tcp4", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { _ = field.robot.Close() })
	go func() {
		for {
			conn, err := field.robot.Accept()
			if err != nil {
				return
			}
			go func() { _, _ = io.Copy(conn, conn); _ = conn.Close() }()
		}
	}()
	controller := NewController(profile, field, true)
	controller.Access.relay.dial = func(ctx context.Context, address string) (net.Conn, error) {
		if !strings.HasPrefix(address, "10.59.87.2:") {
			return nil, errors.New("not the robot: " + address)
		}
		return new(net.Dialer).DialContext(ctx, "tcp4", field.robot.Addr().String())
	}
	setMode(controller, "normal")
	controller.Access.setPage(true, "")
	return field, controller, controller.Access
}

func setMode(controller *Controller, mode string) {
	controller.mutex.Lock()
	defer controller.mutex.Unlock()
	controller.state.Mode, controller.state.Checked = mode, time.Now()
}

// set changes what Galaxia knows. The app may still be asking in the background, such as when it signs a device out.
func (field *accessField) set(change func()) {
	field.mutex.Lock()
	defer field.mutex.Unlock()
	change()
}

func (field *accessField) moveAddress(access *LoginAccess, ip, mac string) {
	field.mutex.Lock()
	field.macs[ip] = mac
	field.mutex.Unlock()
	access.macMutex.Lock()
	access.macsRead = time.Time{}
	access.macMutex.Unlock()
}

// connect opens a connection to the robot as the device at client would, and says whether it got through.
func connect(relay *robotRelay, client string, port int) (net.Conn, bool) {
	near, far := net.Pipe()
	go relay.pass(far, client, port, 2, "")
	_ = near.SetDeadline(time.Now().Add(2 * time.Second))
	if _, err := near.Write([]byte("hello\n")); err != nil {
		return near, false
	}
	line, err := bufio.NewReader(near).ReadString('\n')
	return near, err == nil && line == "hello\n"
}

func closed(t *testing.T, conn net.Conn) {
	t.Helper()
	_ = conn.SetReadDeadline(time.Now().Add(2 * time.Second))
	_, err := conn.Read(make([]byte, 1))
	assert.ErrorIs(t, err, io.EOF)
}

func signIn(t *testing.T, access *LoginAccess, ip, username string) string {
	t.Helper()
	cookie, err := access.SignIn(context.Background(), ip, "iPhone", username, "right")
	require.NoError(t, err)
	return cookie
}

func TestWhoReachesTheRobot(t *testing.T) {
	for _, test := range []struct {
		username string
		port     int
		reaches  bool
	}{
		{"dana", 5810, true}, {"dana", 22, true}, {"noa", 5800, true}, {"ours", 80, true},
		{"noa", 22, false},                                                  // Its SSH is a permission of its own.
		{"gil", 80, false},                                                  // No permission.
		{"visitors", 80, false},                                             // Another team's.
		{"nobody", 80, false},                                               // A team account without its team.
		{"dana", 1740, false}, {"dana", 6810, false}, {"dana", 8080, false}, // Driving, and anything not on the list.
		{"", 80, false},
	} {
		_, _, access := newAccessField(t)
		if test.username == "" {
			require.NoError(t, access.JustWifi(accessPhone, "iPhone"))
		} else {
			signIn(t, access, accessPhone, test.username)
		}
		conn, through := connect(access.relay, accessPhone, test.port)
		assert.Equal(t, test.reaches, through, "%s, port %d", test.username, test.port)
		_ = conn.Close()
		_, other := connect(access.relay, accessLaptop, test.port)
		assert.False(t, other, "a device nobody signed in on")
	}
}

func TestTheWayToTheRobotClosesWithTheField(t *testing.T) {
	for name, change := range map[string]func(*accessField, *Controller){
		"FMS mode":      func(_ *accessField, controller *Controller) { setMode(controller, "fms") },
		"its own DS":    func(_ *accessField, controller *Controller) { setMode(controller, "fms-ds") },
		"unknown mode":  func(_ *accessField, controller *Controller) { setMode(controller, "") },
		"an old look":   func(_ *accessField, c *Controller) { c.state.Checked = time.Now().Add(-time.Minute) },
		"a match":       func(_ *accessField, c *Controller) { c.matchRunning = true },
		"a mode change": func(_ *accessField, c *Controller) { c.state.Change = &Change{State: "running"} },
		"forwarding":    func(field *accessField, _ *Controller) { field.forwarding = true },
		"switched off":  func(_ *accessField, c *Controller) { c.Profile.Access.Robot = false },
	} {
		t.Run(name, func(t *testing.T) {
			field, controller, access := newAccessField(t)
			signIn(t, access, accessPhone, "dana")
			conn, through := connect(access.relay, accessPhone, 5810)
			require.True(t, through)
			access.relay.added = []string{"10.0.100.6", "10.59.87.9"}
			field.addresses = append(field.addresses, "10.0.100.6/24", "10.59.87.9/24")

			change(field, controller)
			access.relay.keep(context.Background())
			closed(t, conn)
			_, through = connect(access.relay, accessPhone, 5810)
			assert.False(t, through)
			assert.Equal(t, []string{"10.0.100.5/24", "192.168.69.5/24"}, field.addresses,
				"this computer has no address on the robot's network any more")
			assert.Empty(t, access.relay.counts())
		})
	}
}

func TestAModeChangeClosesTheWayBeforeItsFirstStep(t *testing.T) {
	field, controller, access := newAccessField(t)
	signIn(t, access, accessPhone, "dana")
	conn, through := connect(access.relay, accessPhone, 5810)
	require.True(t, through)
	field.addresses = append(field.addresses, "10.59.87.9/24") // Left by an app that ended without tidying up.
	var seen []string
	open := -1
	controller.run(context.Background(), &Change{State: "running", Steps: []*Step{{run: func(context.Context, *Step) error {
		seen, _ = field.AdapterAddresses("")
		open = len(access.relay.counts())
		return nil
	}}}})
	closed(t, conn)
	assert.NotContains(t, seen, "10.59.87.9/24")
	assert.Zero(t, open)
}

func TestASignInEnds(t *testing.T) {
	for name, end := range map[string]func(*accessField, *LoginAccess, string){
		"signing out": func(_ *accessField, access *LoginAccess, cookie string) {
			require.NoError(t, access.SignOut(accessPhone, cookie))
		},
		"its end time": func(_ *accessField, access *LoginAccess, _ string) {
			access.passes[accessPhone].until = time.Now().Add(-time.Second)
		},
		"another device at the address": func(field *accessField, access *LoginAccess, _ string) {
			field.moveAddress(access, accessPhone, "7a:99:99:99:99:99")
		},
		"signed out in Galaxia": func(field *accessField, _ *LoginAccess, _ string) {
			field.set(func() { field.tokens = map[string]string{} })
		},
		"the account is gone": func(field *accessField, _ *LoginAccess, _ string) {
			field.set(func() { delete(field.accounts, "dana") })
		},
		"the permission is gone": func(field *accessField, _ *LoginAccess, _ string) {
			field.set(func() {
				field.accounts["dana"] = accessAccount{Username: "dana", Permissions: []string{"view"}}
			})
		},
		"the field signs it out": func(_ *accessField, access *LoginAccess, _ string) {
			_, err := access.Change(context.Background(), AccessRequest{Action: "signout", Address: accessPhone})
			require.NoError(t, err)
		},
		"the field signs everyone out": func(_ *accessField, access *LoginAccess, _ string) {
			_, err := access.Change(context.Background(), AccessRequest{Action: "signoutall"})
			require.NoError(t, err)
		},
	} {
		t.Run(name, func(t *testing.T) {
			field, _, access := newAccessField(t)
			cookie := signIn(t, access, accessPhone, "dana")
			conn, through := connect(access.relay, accessPhone, 5810)
			require.True(t, through)
			end(field, access, cookie)
			access.checkGalaxia(context.Background())
			closed(t, conn)
			_, through = connect(access.relay, accessPhone, 5810)
			assert.False(t, through)
		})
	}
}

func TestSignInsStayWhileGalaxiaIsDown(t *testing.T) {
	_, controller, access := newAccessField(t)
	signIn(t, access, accessPhone, "dana")
	controller.Profile.Fms.Url = "http://127.0.0.1:1"
	access.checkGalaxia(context.Background())
	_, through := connect(access.relay, accessPhone, 5810)
	assert.True(t, through)
	_, err := access.SignIn(context.Background(), accessLaptop, "", "dana", "right")
	assert.ErrorContains(t, err, "not running")
	assert.NoError(t, access.JustWifi(accessLaptop, ""), "Wi-Fi only needs no Galaxia")
}

func TestSignInOnThePage(t *testing.T) {
	field, _, access := newAccessField(t)
	ctx := context.Background()
	for i := 0; i < signInFailures; i++ {
		_, err := access.SignIn(ctx, accessPhone, "", "dana", "wrong")
		assert.EqualError(t, err, "wrong username or password")
	}
	_, err := access.SignIn(ctx, accessPhone, "", "dana", "right")
	assert.ErrorIs(t, err, ErrTooManySignIns)
	assert.Equal(t, signInFailures, field.logins)
	signIn(t, access, accessLaptop, "dana")
	assert.Equal(t, accessLaptop, field.headers.Get("X-Galaxia-Device"))
	assert.Equal(t, "the field app's", field.headers.Get("X-Galaxia-Field-Token"))

	// The field's own equipment, addresses elsewhere, and a device that cannot be told apart.
	for _, ip := range []string{"10.0.100.5", "10.0.100.9", "10.0.100.2", "10.0.100.3", "10.0.100.6", "127.0.0.1",
		"192.168.4.7", "10.59.87.20", "10.0.100.77"} {
		_, err = access.SignIn(ctx, ip, "", "dana", "right")
		assert.Error(t, err, ip)
		assert.Error(t, access.JustWifi(ip, ""), ip)
	}
	// Another browser on the device, or a device with its address, cannot act as the one that signed in.
	assert.Error(t, access.SignOut(accessLaptop, "guess"))
	link, err := access.GalaxiaLink(ctx, accessLaptop, "")
	assert.NoError(t, err)
	assert.Equal(t, "/", link)
	_, _, err = access.RobotKey(accessLaptop, "", "Mac")
	assert.Error(t, err)
}

func TestDevicesSignedInToGalaxia(t *testing.T) {
	field, _, access := newAccessField(t)
	report := func(username string, seen time.Time) {
		field.mutex.Lock()
		field.devices = []galaxiaDevice{{accessAccount: field.accounts[username], Address: accessPhone, LastSeenAt: seen},
			{accessAccount: field.accounts["dana"], Address: "127.0.0.1", LastSeenAt: time.Now()},
			{accessAccount: field.accounts["dana"], Address: "10.0.100.9", LastSeenAt: time.Now()}}
		field.mutex.Unlock()
		access.checkGalaxia(context.Background())
	}
	report("dana", time.Now().Add(-time.Hour))
	assert.Empty(t, access.all(), "not heard from for long")
	report("dana", time.Now())
	require.Len(t, access.all(), 1)
	_, through := connect(access.relay, accessPhone, 5810)
	assert.True(t, through)

	// The address goes to another phone: what Galaxia saw before that does not let the new one in.
	seen := time.Now()
	field.moveAddress(access, accessPhone, "7a:99:99:99:99:99")
	time.Sleep(time.Millisecond)
	report("dana", seen)
	assert.Empty(t, access.all())
	report("noa", time.Now())
	assert.Len(t, access.all(), 1)
	report("gil", time.Now())
	_, through = connect(access.relay, accessPhone, 5810)
	assert.False(t, through, "somebody else uses it now")

	// Signed out at the field stays signed out.
	report("dana", time.Now())
	report("dana", time.Now())
	require.Len(t, access.all(), 1)
	_, err := access.Change(context.Background(), AccessRequest{Action: "signout", Address: accessPhone})
	require.NoError(t, err)
	report("dana", time.Now())
	assert.Empty(t, access.all())
}

func TestWhoIsSentToTheSignInPage(t *testing.T) {
	_, controller, access := newAccessField(t)
	phone := net.ParseIP(accessPhone)
	assert.True(t, access.mustChoose(phone))
	assert.False(t, access.mustChoose(net.ParseIP("10.0.100.5")))
	require.NoError(t, access.JustWifi(accessPhone, ""))
	assert.False(t, access.mustChoose(phone))
	access.endAll("over")
	signIn(t, access, accessPhone, "gil")
	assert.False(t, access.mustChoose(phone))
	access.endAll("over")

	_, err := access.Change(context.Background(), AccessRequest{Action: "exempt", Mac: "7a:11:22:33:44:55"})
	require.NoError(t, err)
	assert.False(t, access.mustChoose(phone))
	_, err = access.Change(context.Background(), AccessRequest{Action: "unexempt", Mac: "7a:11:22:33:44:55"})
	require.NoError(t, err)
	assert.True(t, access.mustChoose(phone))
	access.setPage(false, "port 80 is taken")
	assert.False(t, access.mustChoose(phone), "nobody is sent to a page that is not there")
	access.setPage(true, "")
	controller.Profile.Access.On = false
	assert.False(t, access.mustChoose(phone))
	assert.Empty(t, access.localName(FieldName))
}

func TestFieldDevicesAreNotSentToTheSignInPage(t *testing.T) {
	field, _, access := newAccessField(t)
	access.readPorts(context.Background())
	for ip, mac := range map[string]string{
		"10.0.100.42": "dc:a6:32:00:00:01", // A Raspberry Pi and an ESP32 on the Wi-Fi, switched on later.
		"10.0.100.41": "24:0a:c4:00:00:01",
		"10.0.100.20": "b8:af:67:00:00:12", // A driver station computer, on a cable.
	} {
		field.moveAddress(access, ip, mac)
		assert.False(t, access.mustChoose(net.ParseIP(ip)), mac)
	}
	assert.True(t, access.mustChoose(net.ParseIP(accessPhone)))
	assert.False(t, access.mustChoose(net.ParseIP("10.59.87.20")), "not on the field network")
}

func TestSwitchingTheSignInPageOnSparesWhatIsConnected(t *testing.T) {
	profile := DefaultProfile()
	profile.SetPath(filepath.Join(t.TempDir(), "galaxia-field.yaml"))
	controller := NewController(profile, NewSimulatedHardware(profile, "normal"), true)
	view, err := controller.Access.Change(context.Background(), AccessRequest{Action: "settings", On: true, Welcome: true})
	require.NoError(t, err)
	assert.Contains(t, view.Settings.NoSignIn, "dc:a6:32:00:00:42", "a Raspberry Pi")
	assert.Contains(t, view.Settings.NoSignIn, "b8:af:67:00:00:12", "the driver station computer")
	assert.NotContains(t, view.Settings.NoSignIn, "7a:11:22:33:44:55", "a phone")
	loaded, err := LoadProfile(profile.Path())
	require.NoError(t, err)
	assert.Equal(t, view.Settings.NoSignIn, loaded.Access.NoSignIn)
	_, err = controller.Access.Change(context.Background(), AccessRequest{Action: "settings", On: true, Hours: 1000})
	assert.Error(t, err)
}

func TestFieldNamesAndSignInByNameLookup(t *testing.T) {
	relay := NewDnsRelay()
	_, network, _ := net.ParseCIDR("127.0.0.0/8")
	relay.port = 0
	relay.Configure("127.0.0.1", network, "", false)
	var waiting atomic.Bool
	waiting.Store(true)
	relay.SetLocal(func(name string) string {
		if name == FieldName {
			return "10.0.100.5"
		}
		return ""
	}, func(net.IP) bool { return waiting.Load() })
	conn, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	require.NoError(t, err)
	defer conn.Close()
	go relay.serve(conn)
	ask := func(question []byte) []byte {
		client, err := net.Dial("udp4", conn.LocalAddr().String())
		require.NoError(t, err)
		defer client.Close()
		_ = client.SetDeadline(time.Now().Add(2 * time.Second))
		_, err = client.Write(question)
		require.NoError(t, err)
		answer := make([]byte, 512)
		size, err := client.Read(answer)
		require.NoError(t, err)
		return answer[:size]
	}
	answer := ask(dnsQuestion(7, "GalaxiaFMS.internal"))
	assert.Equal(t, []byte{10, 0, 100, 5}, answer[len(answer)-4:])
	answer = ask(dnsQuestion(7, "captive.apple.com"))
	assert.Equal(t, []byte{127, 0, 0, 1}, answer[len(answer)-4:])
	aaaa := dnsQuestion(7, "captive.apple.com")
	aaaa[len(aaaa)-3] = 28
	answer = ask(aaaa)
	assert.Equal(t, byte(0), answer[3]&0x0f)
	assert.Equal(t, byte(0), answer[7], "no answers")
	waiting.Store(false)
	answer = ask(dnsQuestion(7, "captive.apple.com"))
	assert.Equal(t, byte(dnsRefused), answer[3]&0x0f)
	// Questions that do not read are not answered with nonsense.
	for _, name := range [][]byte{{0xc0, 12}, {63, 'a'}, {}} {
		message := append(dnsQuestion(7, "a")[:12], name...)
		assert.Equal(t, "", dnsName(message))
		assert.NotPanics(t, func() { dnsLocalAnswer(message, "10.0.100.5") })
	}
}

// startKeyDevice is a device with a robot key: WireGuard with a TCP stack of its own.
func startKeyDevice(t *testing.T, config string) *netstack.Net {
	t.Helper()
	values := map[string]string{}
	for _, line := range strings.Split(config, "\n") {
		if name, value, found := strings.Cut(line, " = "); found {
			values[name] = value
		}
	}
	assert.Equal(t, "10.59.87.2/32", values["AllowedIPs"], "only the robot goes into the tunnel")
	hexOf := func(name string) string {
		data, err := base64.StdEncoding.DecodeString(values[name])
		require.NoError(t, err)
		return hex.EncodeToString(data)
	}
	adapter, network, err := netstack.CreateNetTUN([]netip.Addr{netip.MustParsePrefix(values["Address"]).Addr()}, nil,
		robotTunnelMtu)
	require.NoError(t, err)
	client := device.NewDevice(adapter, &fieldBind{address: "127.0.0.1"}, device.NewLogger(device.LogLevelSilent, ""))
	t.Cleanup(client.Close)
	// Any address may be asked for here: what may not pass is the other end's to refuse.
	require.NoError(t, client.IpcSet(fmt.Sprintf("private_key=%s\npublic_key=%s\nendpoint=127.0.0.1:%d\n"+
		"allowed_ip=0.0.0.0/0\n", hexOf("PrivateKey"), hexOf("PublicKey"), robotTunnelPort)))
	require.NoError(t, client.Up())
	return network
}

func TestRobotKey(t *testing.T) {
	assert.Equal(t, 51820, robotTunnelPort)
	free, err := net.ListenPacket("udp4", "127.0.0.1:0")
	require.NoError(t, err)
	robotTunnelPort = free.LocalAddr().(*net.UDPAddr).Port
	require.NoError(t, free.Close())
	t.Cleanup(func() { robotTunnelPort = 51820 })
	_, _, access := newAccessField(t)
	cookie := signIn(t, access, accessPhone, "noa")
	_, config, err := access.RobotKey(accessPhone, cookie, "Mac")
	require.NoError(t, err)
	assert.Contains(t, config, fmt.Sprintf("Endpoint = 10.0.100.5:%d\n", robotTunnelPort))
	assert.NotContains(t, access.relay.keys.private+fmt.Sprint(access.relay.keys.all()), "PrivateKey")
	tunnel, err := startRobotTunnel(access.relay, "127.0.0.1")
	require.NoError(t, err)
	access.relay.tunnel = tunnel
	defer func() { tunnel.close() }()
	// The test has one computer: the tunnel is told which device its packets come from.
	comesFrom := func(ip string) {
		tunnel.mutex.Lock()
		defer tunnel.mutex.Unlock()
		tunnel.endpoints = map[string]string{hexKey(access.relay.keys.all()[0].Public): ip}
		tunnel.endpointsAt = time.Now().Add(time.Hour)
	}
	comesFrom(accessPhone)
	network := startKeyDevice(t, config)
	reach := func(address string) (net.Conn, bool) {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		conn, err := network.DialContext(ctx, "tcp4", address)
		if err != nil {
			return nil, false
		}
		_ = conn.SetDeadline(time.Now().Add(3 * time.Second))
		_, _ = conn.Write([]byte("hello\n"))
		line, _ := bufio.NewReader(conn).ReadString('\n')
		return conn, line == "hello\n"
	}
	conn, through := reach("10.59.87.2:5810")
	require.True(t, through)
	for _, address := range []string{"10.59.87.2:22", "10.59.87.2:1740", "10.59.87.3:80", "10.0.100.5:80", "10.16.90.2:80"} {
		_, through = reach(address)
		assert.False(t, through, address)
	}

	// The key on a device its account is not signed in on, then with somebody else signed in there.
	comesFrom(accessLaptop)
	_, through = reach("10.59.87.2:5810")
	assert.False(t, through)
	signIn(t, access, accessLaptop, "dana")
	_, through = reach("10.59.87.2:5810")
	assert.False(t, through)
	comesFrom(accessPhone)

	// A removed key is of no use, and what it had open ends.
	_, err = access.Change(context.Background(), AccessRequest{Action: "removekey", Key: access.relay.keys.all()[0].Public})
	require.NoError(t, err)
	_ = conn.SetReadDeadline(time.Now().Add(3 * time.Second))
	_, err = conn.Read(make([]byte, 1))
	assert.Error(t, err)
	assert.Empty(t, access.relay.counts())
	_, through = reach("10.59.87.2:5810")
	assert.False(t, through)
}

func TestRobotKeysMoveOutOfTheProfilesFolder(t *testing.T) {
	base, share := secrets.Base, ""
	secrets.Base = t.TempDir()
	sharedAs = func(string) string { return share }
	defer func() { secrets.Base, sharedAs = base, secrets.SharedAs }()
	statePath := filepath.Join(t.TempDir(), "galaxia-field.state")
	before := statePath + ".robot-keys"
	var old robotKeys
	old.load(before)
	key, _, server, err := old.make("dana", "laptop")
	require.NoError(t, err)

	// The keys, and the field's own, go on working from the folder which is never shared. The older file stays for an
	// older version to go back to.
	path := robotKeysPath(statePath)
	assert.Equal(t, filepath.Join(secrets.Base, "private", "galaxia-field.state.robot-keys"), path)
	assert.FileExists(t, before)
	var moved robotKeys
	moved.load(path)
	assert.True(t, moved.owned(key.Public, "dana"))
	phone, _, again, err := moved.make("dana", "phone")
	require.NoError(t, err)
	assert.Equal(t, server, again)
	require.NoError(t, os.Chtimes(before, time.Time{}, time.Now().Add(-time.Hour)))
	moved.load(robotKeysPath(statePath))
	assert.True(t, moved.owned(phone.Public, "dana"))

	// What the older version made meanwhile counts after the next update.
	made, _, _, err := old.make("noa", "tablet")
	require.NoError(t, err)
	require.NoError(t, os.Chtimes(before, time.Time{}, time.Now().Add(time.Hour)))
	moved.load(robotKeysPath(statePath))
	assert.True(t, moved.owned(made.Public, "noa"))

	// In a folder that is shared, the older file goes.
	share = "Galaxia"
	assert.Equal(t, path, robotKeysPath(statePath))
	assert.NoFileExists(t, before)

	// Without a folder for secrets they stay where they are.
	secrets.Base = filepath.Join(secrets.Base, "file")
	require.NoError(t, os.WriteFile(secrets.Base, nil, 0o600))
	assert.Equal(t, before, robotKeysPath(statePath))
}

func TestRobotKeysAreKeptAndCounted(t *testing.T) {
	path := filepath.Join(t.TempDir(), "keys")
	var keys robotKeys
	keys.load(path)
	first, _, server, err := keys.make("dana", "first")
	require.NoError(t, err)
	for i := 0; i < maxKeysEach; i++ {
		_, _, again, err := keys.make("Dana", "more")
		require.NoError(t, err)
		assert.Equal(t, server, again)
	}
	var loaded robotKeys
	loaded.load(path)
	assert.Len(t, loaded.all(), maxKeysEach)
	assert.False(t, loaded.owned(first.Public, "dana"), "the oldest made room")
	hosts := map[int]bool{}
	for _, key := range loaded.all() {
		assert.True(t, loaded.owned(key.Public, "dana"))
		assert.False(t, loaded.owned(key.Public, "noa"))
		assert.False(t, hosts[key.Host])
		hosts[key.Host] = true
	}
}

func TestWhoMayChangeTheField(t *testing.T) {
	field, controller, access := newAccessField(t)
	ctx := context.Background()
	field.accounts["tech"] = accessAccount{Username: "tech", Permissions: []string{permFieldMode}}
	assert.False(t, access.MayChangeField(ctx, accessLaptop, "", ""))
	require.Len(t, access.view().Wanting, 1)
	signIn(t, access, accessLaptop, "dana")
	assert.False(t, access.MayChangeField(ctx, accessLaptop, "", ""), "the account may not")
	signIn(t, access, accessLaptop, "tech")
	assert.True(t, access.MayChangeField(ctx, accessLaptop, "", ""))
	assert.False(t, access.MayChangeField(ctx, accessPhone, "", ""))
	assert.False(t, access.MayChangeField(ctx, "8.8.8.8", "", ""))

	// Signed in to Galaxia itself, with access by login off.
	controller.Profile.Access.On = false
	assert.False(t, access.MayChangeField(ctx, accessLaptop, "", ""))
	field.set(func() {
		field.devices = []galaxiaDevice{
			{accessAccount: field.accounts["tech"], Address: accessLaptop, LastSeenAt: time.Now()},
		}
	})
	assert.True(t, access.MayChangeField(ctx, accessLaptop, "", ""))
	// The request's own proof: the cookie or token of an account that may, from any address.
	field.set(func() { field.tokens["browser"], field.tokens["other"] = "tech", "dana" })
	assert.True(t, access.MayChangeField(ctx, accessPhone, "session_token=browser", ""))
	assert.True(t, access.MayChangeField(ctx, accessPhone, "", "Bearer browser"))
	assert.False(t, access.MayChangeField(ctx, accessPhone, "session_token=other", ""))
	assert.False(t, access.MayChangeField(ctx, accessPhone, "session_token=made-up", "Bearer made-up"))

	// Another device takes the address: what Galaxia saw before does not count for it.
	own := field.macs[accessLaptop]
	field.moveAddress(access, accessLaptop, "8c:16:45:99:99:99")
	assert.False(t, access.MayChangeField(ctx, accessLaptop, "", ""))
	field.moveAddress(access, accessLaptop, own)
	assert.True(t, access.MayChangeField(ctx, accessLaptop, "", ""))
	// Nor does an old sighting that this app did not see the device for itself.
	access.paired = map[string]pairedDevice{}
	field.set(func() { field.devices[0].LastSeenAt = time.Now().Add(-time.Minute) })
	assert.False(t, access.MayChangeField(ctx, accessLaptop, "", ""))
	field.set(func() { field.devices[0].LastSeenAt = time.Now().Add(-time.Hour) })
	assert.False(t, access.MayChangeField(ctx, accessLaptop, "", ""))
	field.galaxia.Close()
	assert.False(t, access.MayChangeField(ctx, accessLaptop, "", ""))

	// Allowed on the panel, which keeps what the map says of the computer otherwise.
	mac := field.macs[accessLaptop]
	require.NoError(t, controller.Profile.SetDeviceAccess(mac, &Access{Name: "Pit laptop", Galaxia: "read-only"}))
	view, err := access.Change(ctx, AccessRequest{Action: "control", Mac: mac})
	require.NoError(t, err)
	assert.Equal(t, Access{Name: "Pit laptop", Galaxia: "read-only", FieldApp: "control"},
		*controller.Profile.NetworkRules().Devices[mac])
	for _, device := range view.Wanting {
		assert.NotEqual(t, accessLaptop, device.Address)
	}
}
