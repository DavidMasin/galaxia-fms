// Robot keys: the way to the robot for a program that insists on its own address, 10.TE.AM.2.
//
// A robot key is a WireGuard configuration made on the sign-in page. In the free WireGuard app, on a phone or a
// computer, it sends the robot's address, and nothing else, through a tunnel to this app, while the device stays on the
// field network for everything else. WireGuard runs inside this app here, with a TCP stack of its own (gVisor's): there
// is no driver, no network adapter and no route in Windows. Each connection that comes out of the tunnel goes through
// the same checks as any other (robotrelay.go).
//
// A key alone opens nothing. Its account has to be signed in on the device the tunnel comes from, too.

package fieldctl

import (
	"context"
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/DavidMasin/galaxia-fms/secrets"
	"golang.zx2c4.com/wireguard/conn"
	"golang.zx2c4.com/wireguard/device"
	"golang.zx2c4.com/wireguard/tun"
	"gvisor.dev/gvisor/pkg/buffer"
	"gvisor.dev/gvisor/pkg/tcpip"
	"gvisor.dev/gvisor/pkg/tcpip/adapters/gonet"
	"gvisor.dev/gvisor/pkg/tcpip/header"
	"gvisor.dev/gvisor/pkg/tcpip/link/channel"
	"gvisor.dev/gvisor/pkg/tcpip/network/ipv4"
	"gvisor.dev/gvisor/pkg/tcpip/stack"
	"gvisor.dev/gvisor/pkg/tcpip/transport/tcp"
	"gvisor.dev/gvisor/pkg/waiter"
	"log"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
)

// robotTunnelPort is WireGuard's own port. Only the tests use another: Windows sets ports aside, now and then this one.
var robotTunnelPort = 51820

const (
	robotTunnelMtu = 1380
	// Each account's keys, and all of them: one address each in robotKeyNetwork.
	maxKeysEach = 5
	maxKeys     = 200
)

// robotKeyNetwork is where the tunnel's ends have their addresses: a private network that neither a team (10.x), the
// field nor a school is likely to use, and that is never seen outside the tunnel.
const robotKeyNetwork = "172.29.87."

// robotKey is one device's key. The private half is given to the device once and not kept.
type robotKey struct {
	Public   string    `json:"public"`
	Username string    `json:"username"`
	Label    string    `json:"label"`
	Host     int       `json:"host"`
	Created  time.Time `json:"created"`
}

func (key robotKey) address() string { return fmt.Sprintf("%s%d", robotKeyNetwork, key.Host) }

// robotKeys is every robot key, kept in a file beside the profile.
type robotKeys struct {
	mutex   sync.Mutex
	path    string
	private string
	keys    []robotKey
}

type robotKeysFile struct {
	Private string     `json:"private"`
	Keys    []robotKey `json:"keys"`
}

// sharedAs says as what a file's folder is shared on the network; the tests replace it.
var sharedAs = secrets.SharedAs

// robotKeysPath is where the keys of the field whose state is in the file are kept: with this user's secrets, since
// whoever has the app's own key can pass for the field, and the folder of the state may be shared on the network.
// They were beside the state before, and are taken from there. That file stays for an older version to go back to,
// unless its folder is shared.
func robotKeysPath(statePath string) string {
	before := statePath + ".robot-keys"
	folder, err := secrets.Folder()
	if err != nil {
		log.Printf("Keeping the robot keys beside the profile: %v", err)
		return before
	}
	path := filepath.Join(folder, filepath.Base(before))
	old, err := os.Stat(before)
	if err != nil {
		return path
	}
	// Newer than ours, it was written by an older version that somebody went back to.
	if ours, err := os.Stat(path); err != nil || old.ModTime().After(ours.ModTime()) {
		data, err := os.ReadFile(before)
		if err == nil {
			err = WriteFileAtomic(path, data, 0o600)
		}
		if err != nil {
			log.Printf("Keeping the robot keys beside the profile: %v", err)
			return before
		}
	}
	if share := sharedAs(before); share != "" {
		if err = os.Remove(before); err != nil {
			log.Printf("The robot keys are in the shared folder %s too, and could not be removed there: %v", share, err)
		}
	}
	return path
}

func (keys *robotKeys) load(path string) {
	keys.path = path
	data, err := os.ReadFile(path)
	if err != nil {
		return
	}
	var file robotKeysFile
	if json.Unmarshal(data, &file) == nil {
		keys.private, keys.keys = file.Private, file.Keys
	}
}

// save writes the keys; the caller holds the mutex.
func (keys *robotKeys) save() error {
	data, err := json.MarshalIndent(robotKeysFile{keys.private, keys.keys}, "", "  ")
	if err != nil {
		return err
	}
	return WriteFileAtomic(keys.path, data, 0o600)
}

func (keys *robotKeys) all() []robotKey {
	keys.mutex.Lock()
	defer keys.mutex.Unlock()
	return slices.Clone(keys.keys)
}

func (keys *robotKeys) owned(public, username string) bool {
	return slices.ContainsFunc(keys.all(), func(key robotKey) bool {
		return key.Public == public && strings.EqualFold(key.Username, username)
	})
}

func newWireGuardKey() (private, public string, err error) {
	key, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		return "", "", err
	}
	encode := base64.StdEncoding.EncodeToString
	return encode(key.Bytes()), encode(key.PublicKey().Bytes()), nil
}

// ownKey is this app's private key, made the first time; the caller holds the mutex.
func (keys *robotKeys) ownKey() (*ecdh.PrivateKey, error) {
	if data, err := base64.StdEncoding.DecodeString(keys.private); err == nil && keys.private != "" {
		if key, err := ecdh.X25519().NewPrivateKey(data); err == nil {
			return key, nil
		}
	}
	key, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}
	keys.private = base64.StdEncoding.EncodeToString(key.Bytes())
	return key, keys.save()
}

// make makes a key for an account. An account with as many as it may have loses its oldest.
func (keys *robotKeys) make(username, label string) (key robotKey, private, server string, err error) {
	keys.mutex.Lock()
	defer keys.mutex.Unlock()
	own, err := keys.ownKey()
	if err != nil {
		return robotKey{}, "", "", err
	}
	private, public, err := newWireGuardKey()
	if err != nil {
		return robotKey{}, "", "", err
	}
	kept := slices.Clone(keys.keys)
	mine := 0
	for _, other := range kept {
		if strings.EqualFold(other.Username, username) {
			mine++
		}
	}
	for ; mine >= maxKeysEach; mine-- {
		oldest := slices.IndexFunc(kept, func(k robotKey) bool { return strings.EqualFold(k.Username, username) })
		kept = slices.Delete(kept, oldest, oldest+1)
	}
	if len(kept) >= maxKeys {
		return robotKey{}, "", "", errors.New("there are too many robot keys; an admin can remove old ones in the field app")
	}
	host := 2
	for slices.ContainsFunc(kept, func(k robotKey) bool { return k.Host == host }) {
		host++
	}
	key = robotKey{Public: public, Username: username, Label: label, Host: host, Created: time.Now()}
	previous := keys.keys
	keys.keys = append(kept, key)
	if err = keys.save(); err != nil {
		keys.keys = previous
		return robotKey{}, "", "", err
	}
	return key, private, base64.StdEncoding.EncodeToString(own.PublicKey().Bytes()), nil
}

// RobotKeyView is a robot key on the panel.
type RobotKeyView struct {
	Key      string    `json:"key"`
	Username string    `json:"username"`
	Label    string    `json:"label"`
	Created  time.Time `json:"created"`
}

func (relay *robotRelay) keyViews() []RobotKeyView {
	views := []RobotKeyView{}
	for _, key := range relay.keys.all() {
		views = append(views, RobotKeyView{key.Public, key.Username, key.Label, key.Created})
	}
	return views
}

func (relay *robotRelay) removeKey(public string) error {
	relay.keys.mutex.Lock()
	previous := relay.keys.keys
	relay.keys.keys = slices.DeleteFunc(slices.Clone(previous), func(key robotKey) bool { return key.Public == public })
	err := relay.keys.save()
	if err != nil {
		relay.keys.keys = previous
	}
	relay.keys.mutex.Unlock()
	if err != nil {
		return err
	}
	relay.updateTunnel()
	relay.sweep()
	return nil
}

func (relay *robotRelay) updateTunnel() {
	relay.mutex.Lock()
	tunnel := relay.tunnel
	relay.mutex.Unlock()
	if tunnel != nil {
		tunnel.setKeys()
	}
}

// RobotKey makes a robot key for the account signed in on a device, and returns the WireGuard configuration to put on
// it, with the name of its file.
func (access *LoginAccess) RobotKey(ip, cookie, label string) (name, config string, err error) {
	pass := access.pass(ip, true)
	if pass == nil || !pass.hasCookie(cookie) {
		return "", "", errors.New("sign in first, in this browser")
	}
	settings := access.settings()
	team := access.controller.Profile.RobotRadio.TeamNumber
	if !settings.Robot || !pass.may(permRobot) || pass.team != 0 && pass.team != team || team <= 0 {
		return "", "", errors.New("your account may not reach the robot; ask an admin of this field")
	}
	key, private, server, err := access.relay.keys.make(pass.username, label)
	if err != nil {
		return "", "", err
	}
	access.relay.updateTunnel()
	access.note(ip, "%s made a robot key for %s", pass.person(), label)
	own, _, _ := access.controller.Profile.fieldAddressing()
	allowed := []string{robotAddress(team, 2) + "/32"}
	for _, host := range settings.MoreHosts {
		allowed = append(allowed, robotAddress(team, host)+"/32")
	}
	config = fmt.Sprintf("[Interface]\nPrivateKey = %s\nAddress = %s/32\nMTU = %d\n\n[Peer]\nPublicKey = %s\n"+
		"AllowedIPs = %s\nEndpoint = %s:%d\n", private, key.address(), robotTunnelMtu, server,
		strings.Join(allowed, ", "), own, robotTunnelPort)
	return fmt.Sprintf("robot-%d.conf", team), config, nil
}

// The tunnel.

type robotTunnel struct {
	relay  *robotRelay
	device *device.Device
	stack  *stack.Stack
	link   *channel.Endpoint
	events chan tun.Event
	// Ends with the tunnel.
	ctx    context.Context
	cancel context.CancelFunc
	once   sync.Once
	mutex  sync.Mutex
	// Which keys the device has, and where each one's packets come from.
	known       map[string]bool
	endpoints   map[string]string
	endpointsAt time.Time
}

// startRobotTunnel answers robot keys on the field address, and on no other of this computer's.
func startRobotTunnel(relay *robotRelay, address string) (*robotTunnel, error) {
	relay.keys.mutex.Lock()
	own, err := relay.keys.ownKey()
	relay.keys.mutex.Unlock()
	if err != nil {
		return nil, err
	}
	tunnel := &robotTunnel{relay: relay, link: channel.New(512, robotTunnelMtu, ""),
		events: make(chan tun.Event, 4), known: map[string]bool{}, endpoints: map[string]string{}}
	tunnel.ctx, tunnel.cancel = context.WithCancel(context.Background())
	tunnel.stack = stack.New(stack.Options{
		NetworkProtocols:   []stack.NetworkProtocolFactory{ipv4.NewProtocol},
		TransportProtocols: []stack.TransportProtocolFactory{tcp.NewProtocol},
	})
	const nic = 1
	if problem := tunnel.stack.CreateNIC(nic, tunnel.link); problem != nil {
		return nil, errors.New(problem.String())
	}
	// It takes packets for the robot's address and answers from it.
	tunnel.stack.SetPromiscuousMode(nic, true)
	tunnel.stack.SetSpoofing(nic, true)
	tunnel.stack.SetRouteTable([]tcpip.Route{{Destination: header.IPv4EmptySubnet, NIC: nic}})
	forwarder := tcp.NewForwarder(tunnel.stack, 0, 256, tunnel.accept)
	tunnel.stack.SetTransportProtocolHandler(tcp.ProtocolNumber, forwarder.HandlePacket)
	tunnel.events <- tun.EventUp
	tunnel.device = device.NewDevice(tunnel, &fieldBind{address: address}, device.NewLogger(device.LogLevelSilent, ""))
	if err = tunnel.device.IpcSet(fmt.Sprintf("private_key=%s\nlisten_port=%d\n", hex.EncodeToString(own.Bytes()),
		robotTunnelPort)); err == nil {
		err = tunnel.device.Up()
	}
	if err != nil {
		tunnel.close()
		return nil, err
	}
	tunnel.setKeys()
	return tunnel, nil
}

func (tunnel *robotTunnel) close() {
	// Closes the tunnel's own end (Close) too.
	tunnel.device.Close()
	tunnel.stack.Close()
}

func hexKey(public string) string {
	data, _ := base64.StdEncoding.DecodeString(public)
	return hex.EncodeToString(data)
}

// setKeys gives the tunnel the robot keys as they are now.
func (tunnel *robotTunnel) setKeys() {
	tunnel.mutex.Lock()
	defer tunnel.mutex.Unlock()
	var config strings.Builder
	now := map[string]bool{}
	for _, key := range tunnel.relay.keys.all() {
		now[key.Public] = true
		if !tunnel.known[key.Public] {
			fmt.Fprintf(&config, "public_key=%s\nreplace_allowed_ips=true\nallowed_ip=%s/32\n", hexKey(key.Public),
				key.address())
		}
	}
	var removed strings.Builder
	for public := range tunnel.known {
		if !now[public] {
			fmt.Fprintf(&removed, "public_key=%s\nremove=true\n", hexKey(public))
		}
	}
	// The removed ones first: a new key may have an old one's address.
	for _, change := range []string{removed.String(), config.String()} {
		if change == "" {
			continue
		}
		if err := tunnel.device.IpcSet(change); err != nil {
			tunnel.relay.setProblem("Robot keys do not work: " + err.Error() + ".")
			return
		}
	}
	tunnel.known = now
}

// endpoint is the address on the field network a key's packets come from, or "".
func (tunnel *robotTunnel) endpoint(public string) string {
	tunnel.mutex.Lock()
	defer tunnel.mutex.Unlock()
	if time.Since(tunnel.endpointsAt) > 500*time.Millisecond {
		tunnel.endpoints, tunnel.endpointsAt = map[string]string{}, time.Now()
		state, _ := tunnel.device.IpcGet()
		current := ""
		for _, line := range strings.Split(state, "\n") {
			name, value, _ := strings.Cut(line, "=")
			switch name {
			case "public_key":
				current = value
			case "endpoint":
				tunnel.endpoints[current], _, _ = net.SplitHostPort(value)
			}
		}
	}
	return tunnel.endpoints[hexKey(public)]
}

// accept takes a connection out of the tunnel, if its device may reach the robot.
func (tunnel *robotTunnel) accept(request *tcp.ForwarderRequest) {
	id := request.ID()
	// WireGuard lets a key send from its own address only, so the address says whose key it is.
	source, target := id.RemoteAddress.String(), net.ParseIP(id.LocalAddress.String()).To4()
	keys := tunnel.relay.keys.all()
	at := slices.IndexFunc(keys, func(key robotKey) bool { return key.address() == source })
	if at < 0 || target == nil {
		request.Complete(true)
		return
	}
	key := keys[at]
	client := tunnel.endpoint(key.Public)
	host, port := int(target[3]), int(id.LocalPort)
	pass, err := tunnel.relay.check(client, port, host)
	team := tunnel.relay.access.controller.Profile.RobotRadio.TeamNumber
	if err != nil || !strings.EqualFold(pass.username, key.Username) || target.String() != robotAddress(team, host) {
		request.Complete(true)
		return
	}
	var queue waiter.Queue
	endpoint, problem := request.CreateEndpoint(&queue)
	request.Complete(problem != nil)
	if problem != nil {
		return
	}
	go tunnel.relay.pass(gonet.NewTCPConn(&queue, endpoint), client, port, host, key.Public)
}

// The tunnel's end as the WireGuard device sees it: a network adapter that is only this program's TCP stack.

func (tunnel *robotTunnel) File() *os.File           { return nil }
func (tunnel *robotTunnel) MTU() (int, error)        { return robotTunnelMtu, nil }
func (tunnel *robotTunnel) Name() (string, error)    { return "robot", nil }
func (tunnel *robotTunnel) Events() <-chan tun.Event { return tunnel.events }
func (tunnel *robotTunnel) BatchSize() int           { return 1 }

func (tunnel *robotTunnel) Close() error {
	tunnel.once.Do(func() {
		tunnel.cancel()
		close(tunnel.events)
		tunnel.link.Close()
	})
	return nil
}

// Read hands the stack's next packet to WireGuard.
func (tunnel *robotTunnel) Read(buffers [][]byte, sizes []int, offset int) (int, error) {
	packet := tunnel.link.ReadContext(tunnel.ctx)
	if packet == nil {
		return 0, os.ErrClosed
	}
	defer packet.DecRef()
	view := packet.ToView()
	defer view.Release()
	sizes[0] = copy(buffers[0][offset:], view.AsSlice())
	return 1, nil
}

// Write hands WireGuard's packets to the stack: only TCP over IPv4.
func (tunnel *robotTunnel) Write(buffers [][]byte, offset int) (int, error) {
	for _, data := range buffers {
		packet := data[offset:]
		if len(packet) < header.IPv4MinimumSize || packet[0]>>4 != 4 || packet[9] != uint8(header.TCPProtocolNumber) {
			continue
		}
		incoming := stack.NewPacketBuffer(stack.PacketBufferOptions{Payload: buffer.MakeWithData(slices.Clone(packet))})
		tunnel.link.InjectInbound(header.IPv4ProtocolNumber, incoming)
		incoming.DecRef()
	}
	return len(buffers), nil
}

// fieldBind is WireGuard's UDP socket, on the field address alone; WireGuard's own listens on every address.
type fieldBind struct {
	address string
	mutex   sync.Mutex
	conn    *net.UDPConn
}

func (bind *fieldBind) Open(port uint16) ([]conn.ReceiveFunc, uint16, error) {
	bind.mutex.Lock()
	defer bind.mutex.Unlock()
	if bind.conn != nil {
		return nil, 0, conn.ErrBindAlreadyOpen
	}
	socket, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.ParseIP(bind.address), Port: int(port)})
	if err != nil {
		return nil, 0, err
	}
	bind.conn = socket
	receive := func(packets [][]byte, sizes []int, endpoints []conn.Endpoint) (int, error) {
		size, from, err := socket.ReadFromUDPAddrPort(packets[0])
		if err != nil {
			if errors.Is(err, net.ErrClosed) {
				return 0, net.ErrClosed
			}
			// Windows reports here that an earlier answer did not arrive (the device left); that ends nothing.
			sizes[0] = 0
			return 1, nil
		}
		sizes[0], endpoints[0] = size, &conn.StdNetEndpoint{AddrPort: netip.AddrPortFrom(from.Addr().Unmap(), from.Port())}
		return 1, nil
	}
	return []conn.ReceiveFunc{receive}, uint16(socket.LocalAddr().(*net.UDPAddr).Port), nil
}

func (bind *fieldBind) Close() error {
	bind.mutex.Lock()
	defer bind.mutex.Unlock()
	if bind.conn == nil {
		return nil
	}
	err := bind.conn.Close()
	bind.conn = nil
	return err
}

func (bind *fieldBind) SetMark(uint32) error { return nil }

func (bind *fieldBind) Send(packets [][]byte, endpoint conn.Endpoint) error {
	to, ok := endpoint.(*conn.StdNetEndpoint)
	if !ok {
		return conn.ErrWrongEndpointType
	}
	bind.mutex.Lock()
	socket := bind.conn
	bind.mutex.Unlock()
	if socket == nil {
		return net.ErrClosed
	}
	for _, packet := range packets {
		if _, err := socket.WriteToUDPAddrPort(packet, to.AddrPort); err != nil {
			return err
		}
	}
	return nil
}

func (bind *fieldBind) ParseEndpoint(text string) (conn.Endpoint, error) {
	address, err := netip.ParseAddrPort(text)
	if err != nil {
		return nil, err
	}
	return &conn.StdNetEndpoint{AddrPort: address}, nil
}

func (bind *fieldBind) BatchSize() int { return 1 }
