// The name lookups (DNS) of the phones and tablets on the field devices' Wi-Fi, when the internet is set up through
// that Wi-Fi's router (see internet.go). The router hands out this computer as their DNS server, and this answers on
// port 53 of the field address: while the internet is on it passes each question to the router, which asks the
// internet; while it is off it refuses every one. A phone that cannot look up a name reaches nothing on the internet,
// and Galaxia, which they open by its address, is not affected either way.
//
// It answers only addresses on the field network itself (10.0.100.x): robots and driver stations are on other
// networks, and are never answered.
//
// With access by login (access.go) it also answers the field's own names, and gives a device that has not signed in
// yet this computer's address for every name, which is what opens the sign-in page on it.

package fieldctl

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"net"
	"strings"
	"sync"
	"time"
)

// DnsPort is the port name lookups use.
const DnsPort = 53

// DNS answer codes.
const (
	dnsNoError = 0
	dnsRefused = 5
)

// DnsRelay answers the field Wi-Fi's name lookups.
type DnsRelay struct {
	mutex sync.Mutex
	// Forward to upstream (the router) while on; refuse while off.
	on       bool
	upstream string
	// Where to listen (the field address) and who may ask (the field network).
	listen  string
	allowed *net.IPNet
	conn    *net.UDPConn
	err     error
	// The port to listen on: DnsPort but in tests.
	port int
	// Whether an address on the field network may have the internet; nil lets every one.
	allow func(net.IP) bool
	// The address of a field name ("" for any other name), and whether an address still has to choose on the sign-in
	// page; nil for neither.
	local  func(name string) string
	portal func(net.IP) bool
	// When each asking address last asked, for the check that the router hands this computer out.
	asked map[string]time.Time
	// Answered and refused since the app started.
	forwarded int
	refused   int
}

// DnsRelayView is what the page and the check show.
type DnsRelayView struct {
	Listening bool   `json:"listening"`
	Address   string `json:"address"`
	Error     string `json:"error,omitempty"`
	// Phones and tablets that asked in the last ten minutes.
	Clients   int  `json:"clients"`
	On        bool `json:"on"`
	Forwarded int  `json:"forwarded"`
	Refused   int  `json:"refused"`
}

// SetAllow sets who may have the internet.
func (relay *DnsRelay) SetAllow(allow func(net.IP) bool) {
	relay.mutex.Lock()
	defer relay.mutex.Unlock()
	relay.allow = allow
}

// SetLocal sets the field's own names and which addresses are sent to the sign-in page.
func (relay *DnsRelay) SetLocal(local func(name string) string, portal func(net.IP) bool) {
	relay.mutex.Lock()
	defer relay.mutex.Unlock()
	relay.local, relay.portal = local, portal
}

func NewDnsRelay() *DnsRelay {
	return &DnsRelay{asked: map[string]time.Time{}, port: DnsPort}
}

// Configure sets where to listen, who may ask, where to forward to and whether to; a new address is taken up by Run.
func (relay *DnsRelay) Configure(listen string, allowed *net.IPNet, upstream string, on bool) {
	relay.mutex.Lock()
	defer relay.mutex.Unlock()
	relay.listen, relay.allowed, relay.upstream, relay.on = listen, allowed, upstream, on
}

func (relay *DnsRelay) View() DnsRelayView {
	relay.mutex.Lock()
	defer relay.mutex.Unlock()
	view := DnsRelayView{Listening: relay.conn != nil, Address: relay.listen, On: relay.on,
		Forwarded: relay.forwarded, Refused: relay.refused}
	if relay.err != nil {
		view.Error = relay.err.Error()
	}
	for _, at := range relay.asked {
		if time.Since(at) < 10*time.Minute {
			view.Clients++
		}
	}
	return view
}

// Run listens until ctx ends, moving to a new address when Configure gives one, and trying again every few seconds
// while the address is not this computer's yet (the field cable out, or a mode change setting it).
func (relay *DnsRelay) Run(ctx context.Context) {
	defer relay.close()
	for {
		relay.mutex.Lock()
		listen := relay.listen
		bound := relay.conn != nil && relay.conn.LocalAddr().String() == net.JoinHostPort(listen, fmt.Sprint(relay.port))
		relay.mutex.Unlock()
		if listen == "" {
			relay.close()
		} else if !bound {
			relay.close()
			address := &net.UDPAddr{IP: net.ParseIP(listen), Port: relay.port}
			conn, err := net.ListenUDP("udp4", address)
			relay.mutex.Lock()
			relay.conn, relay.err = conn, err
			if err != nil {
				relay.conn = nil
				relay.err = fmt.Errorf("cannot answer name lookups on %s port %d: %w", listen, relay.port, err)
			}
			relay.mutex.Unlock()
			if conn != nil {
				go relay.serve(conn)
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(5 * time.Second):
		}
	}
}

func (relay *DnsRelay) close() {
	relay.mutex.Lock()
	defer relay.mutex.Unlock()
	if relay.conn != nil {
		_ = relay.conn.Close()
		relay.conn = nil
	}
}

func (relay *DnsRelay) serve(conn *net.UDPConn) {
	buffer := make([]byte, 1500)
	for {
		size, from, err := conn.ReadFromUDP(buffer)
		if err != nil {
			if errors.Is(err, net.ErrClosed) {
				return
			}
			continue
		}
		question := append([]byte(nil), buffer[:size]...)
		relay.mutex.Lock()
		allowed, on, upstream, allow := relay.allowed, relay.on, relay.upstream, relay.allow
		local, portal, own := relay.local, relay.portal, relay.listen
		if allowed == nil || !allowed.Contains(from.IP) || len(question) < 12 || question[2]&0x80 != 0 {
			// Not from the field network, or not a question: no answer at all.
			relay.mutex.Unlock()
			continue
		}
		if len(relay.asked) > 1000 {
			relay.asked = map[string]time.Time{}
		}
		relay.asked[from.IP.String()] = time.Now()
		relay.mutex.Unlock()
		go func() {
			if local != nil && portal != nil {
				address := local(dnsName(question))
				if address == "" && portal(from.IP) {
					address = own
				}
				if address != "" {
					_, _ = conn.WriteToUDP(dnsLocalAnswer(question, address), from)
					return
				}
			}
			if !on || upstream == "" || allow != nil && !allow(from.IP) {
				relay.count(false)
				_, _ = conn.WriteToUDP(dnsRefusal(question), from)
				return
			}
			answer, err := forwardDns(question, dnsAddress(upstream))
			if err != nil {
				return
			}
			relay.count(true)
			_, _ = conn.WriteToUDP(answer, from)
		}()
	}
}

func (relay *DnsRelay) count(forwarded bool) {
	relay.mutex.Lock()
	defer relay.mutex.Unlock()
	if forwarded {
		relay.forwarded++
	} else {
		relay.refused++
	}
}

func forwardDns(question []byte, upstream string) ([]byte, error) {
	conn, err := net.DialTimeout("udp4", upstream, 3*time.Second)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(4 * time.Second))
	if _, err = conn.Write(question); err != nil {
		return nil, err
	}
	buffer := make([]byte, 4096)
	size, err := conn.Read(buffer)
	if err != nil {
		return nil, err
	}
	return buffer[:size], nil
}

// dnsAddress is a DNS server's address with its port: port 53 unless it says another.
func dnsAddress(server string) string {
	if _, _, err := net.SplitHostPort(server); err == nil {
		return server
	}
	return net.JoinHostPort(server, fmt.Sprint(DnsPort))
}

// dnsRefusal is the answer that refuses a question: the question sent back, marked as an answer with code REFUSED.
func dnsRefusal(question []byte) []byte {
	answer := append([]byte(nil), question...)
	// QR=1, keep the opcode and RD; RA=1, RCODE=REFUSED.
	answer[2] = 0x80 | question[2]&0x79
	answer[3] = 0x80 | dnsRefused
	// Only the question section stays: no answers, authorities or additional records (the EDNS record goes too).
	binary.BigEndian.PutUint16(answer[6:], 0)
	binary.BigEndian.PutUint16(answer[8:], 0)
	binary.BigEndian.PutUint16(answer[10:], 0)
	if end := dnsQuestionEnd(answer); end > 0 {
		answer = answer[:end]
	} else {
		binary.BigEndian.PutUint16(answer[4:], 0)
		answer = answer[:12]
	}
	return answer
}

// dnsName is the name a message with one question asks for, in small letters and without the last dot, or "".
func dnsName(message []byte) string {
	if binary.BigEndian.Uint16(message[4:]) != 1 || dnsQuestionEnd(message) == 0 {
		return ""
	}
	var labels []string
	for at := 12; message[at] != 0; at += 1 + int(message[at]) {
		if message[at]&0xc0 != 0 {
			return ""
		}
		labels = append(labels, string(message[at+1:at+1+int(message[at])]))
	}
	return strings.ToLower(strings.Join(labels, "."))
}

// dnsLocalAnswer answers a question with address, for one second, so that a device asks again as soon as it has
// signed in. A question for anything but an IPv4 address gets an empty answer: there is none.
func dnsLocalAnswer(question []byte, address string) []byte {
	answer := dnsRefusal(question)
	answer[3] = 0x80 | dnsNoError
	ip := net.ParseIP(address).To4()
	end := dnsQuestionEnd(answer)
	if ip == nil || end == 0 || end != len(answer) || binary.BigEndian.Uint16(answer[4:]) != 1 ||
		binary.BigEndian.Uint16(answer[end-4:]) != 1 {
		return answer
	}
	binary.BigEndian.PutUint16(answer[6:], 1)
	// The name (as in the question), type A, class IN, one second, four bytes.
	answer = append(answer, 0xc0, 12, 0, 1, 0, 1, 0, 0, 0, 1, 0, 4)
	return append(answer, ip...)
}

// dnsQuestionEnd is where the question section ends, or 0 when it does not read.
func dnsQuestionEnd(message []byte) int {
	count := int(binary.BigEndian.Uint16(message[4:]))
	at := 12
	for i := 0; i < count; i++ {
		for {
			if at >= len(message) {
				return 0
			}
			length := int(message[at])
			if length == 0 {
				at++
				break
			}
			if length&0xc0 != 0 {
				// A pointer has no place in a question, but ends the name if there is one.
				at += 2
				break
			}
			at += 1 + length
		}
		at += 4
		if at > len(message) {
			return 0
		}
	}
	return at
}

// dnsQuestion is a question for the IPv4 address of name, with the given id.
func dnsQuestion(id uint16, name string) []byte {
	message := make([]byte, 12, 64)
	binary.BigEndian.PutUint16(message[0:], id)
	message[2] = 0x01 // RD
	binary.BigEndian.PutUint16(message[4:], 1)
	for _, label := range strings.Split(strings.TrimSuffix(name, "."), ".") {
		message = append(message, byte(len(label)))
		message = append(message, label...)
	}
	return append(message, 0, 0, 1, 0, 1) // end of name, type A, class IN
}

// ErrDnsRefused is a DNS server that answered, but refused the question.
var ErrDnsRefused = errors.New("refused the question")

// AskDns asks server (an address, port 53) for name's IPv4 address, and says how many answers came back. A server
// that answers with an error code returns it as an error; ErrDnsRefused for a refusal.
func AskDns(ctx context.Context, server, name string) (int, error) {
	dialer := net.Dialer{Timeout: 3 * time.Second}
	conn, err := dialer.DialContext(ctx, "udp4", dnsAddress(server))
	if err != nil {
		return 0, err
	}
	defer conn.Close()
	deadline := time.Now().Add(3 * time.Second)
	if ctxDeadline, ok := ctx.Deadline(); ok && ctxDeadline.Before(deadline) {
		deadline = ctxDeadline
	}
	_ = conn.SetDeadline(deadline)
	id := uint16(time.Now().UnixNano())
	if _, err = conn.Write(dnsQuestion(id, name)); err != nil {
		return 0, err
	}
	buffer := make([]byte, 4096)
	for {
		size, err := conn.Read(buffer)
		if err != nil {
			return 0, fmt.Errorf("no answer from %s: %w", server, err)
		}
		if size < 12 || binary.BigEndian.Uint16(buffer[0:]) != id || buffer[2]&0x80 == 0 {
			continue
		}
		switch code := buffer[3] & 0x0f; code {
		case dnsNoError:
			return int(binary.BigEndian.Uint16(buffer[6:])), nil
		case dnsRefused:
			return 0, ErrDnsRefused
		default:
			return 0, fmt.Errorf("answered with DNS error %d", code)
		}
	}
}
