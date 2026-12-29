package camera

import (
	"context"
	"encoding/json"
	"log"
	"net"
	"net/netip"
	"os"
	"strconv"
	"strings"
	"time"
)

// Cameras find their receiver by calling out on the field's network, so nobody has to type its address, and a receiver
// that gets another address is found again. The question and the answer are one UDP packet each, on DefaultPort.

const findQuestion = "galaxia-camera: who receives?"

// Found is a receiver that answered.
type Found struct {
	ID       string `json:"galaxia_camera_receiver"` // Stays with the receiver when its address changes.
	Computer string `json:"computer"`
	Port     int    `json:"port"`
	Address  string `json:"-"` // host:port
}

// answerFinders answers the cameras that look for a receiver until the context ends.
func answerFinders(ctx context.Context, connection net.PacketConn, id string, port int) {
	go func() {
		<-ctx.Done()
		_ = connection.Close()
	}()
	computer, _ := os.Hostname()
	answer, _ := json.Marshal(Found{ID: id, Computer: computer, Port: port})
	buffer := make([]byte, 100)
	for {
		size, from, err := connection.ReadFrom(buffer)
		if ctx.Err() != nil {
			return
		}
		if err != nil {
			// Windows reports here that an earlier answer could not be delivered.
			time.Sleep(50 * time.Millisecond)
			continue
		}
		if string(buffer[:size]) == findQuestion && isLocal(from) {
			_, _ = connection.WriteTo(answer, from)
		}
	}
}

func isLocal(address net.Addr) bool {
	from, ok := address.(*net.UDPAddr)
	return ok && (from.IP.IsPrivate() || from.IP.IsLoopback() || from.IP.IsLinkLocalUnicast())
}

// AnswerFinders lets cameras on the field's network find the receiver with this ID and port. The address is as in
// net.Listen, empty for every one of this computer.
func AnswerFinders(ctx context.Context, id, address string, port int) {
	connection, err := net.ListenPacket("udp4", net.JoinHostPort(address, strconv.Itoa(port)))
	if err != nil {
		log.Printf("Cameras cannot find this computer by themselves: %v", err)
		return
	}
	answerFinders(ctx, connection, id, port)
}

// Find asks every network this computer is on, and this computer itself, for receivers.
func Find(ctx context.Context) []Found {
	return find(ctx, broadcastAddresses(), DefaultPort, 1500*time.Millisecond)
}

func find(ctx context.Context, addresses []net.IP, port int, wait time.Duration) []Found {
	connection, err := net.ListenUDP("udp4", nil)
	if err != nil {
		return nil
	}
	defer connection.Close()
	for _, address := range addresses {
		_, _ = connection.WriteToUDP([]byte(findQuestion), &net.UDPAddr{IP: address, Port: port})
	}
	deadline := time.Now().Add(wait)
	found := []Found{}
	buffer := make([]byte, 1000)
	for ctx.Err() == nil && time.Now().Before(deadline) {
		_ = connection.SetReadDeadline(deadline)
		size, from, err := connection.ReadFromUDP(buffer)
		if err != nil {
			continue
		}
		var answer Found
		if json.Unmarshal(buffer[:size], &answer) != nil || answer.ID == "" || answer.Port < 1 || answer.Port > 65535 {
			continue
		}
		answer.Address = net.JoinHostPort(from.IP.String(), strconv.Itoa(answer.Port))
		found = addFound(found, answer, from.IP.IsLoopback())
	}
	return found
}

// addFound keeps one address for each receiver, as one on several networks answers several times. This computer's own
// address for itself never changes, so that one is best; else the first to answer.
func addFound(found []Found, answer Found, loopback bool) []Found {
	for i := range found {
		if found[i].ID == answer.ID {
			if loopback {
				found[i] = answer
			}
			return found
		}
	}
	return append(found, answer)
}

func broadcastAddresses() []net.IP {
	addresses := []net.IP{net.IPv4(127, 0, 0, 1)}
	for _, network := range privateNetworks() {
		broadcast := make(net.IP, 4)
		for i := range broadcast {
			broadcast[i] = network.IP[i] | ^network.Mask[i]
		}
		addresses = append(addresses, broadcast)
	}
	return addresses
}

// fieldAddresses are this computer's own on the field's network.
func fieldAddresses() []net.IP {
	addresses := []net.IP{}
	for _, network := range privateNetworks() {
		if ip, ok := netip.AddrFromSlice(network.IP); ok && fieldNetwork.Contains(ip) {
			addresses = append(addresses, network.IP)
		}
	}
	return addresses
}

// privateNetworks are those this computer is on, each with its own address there, in 4 bytes.
func privateNetworks() []net.IPNet {
	result := []net.IPNet{}
	interfaces, _ := net.Interfaces()
	for _, one := range interfaces {
		if one.Flags&net.FlagUp == 0 || one.Flags&net.FlagBroadcast == 0 {
			continue
		}
		networks, _ := one.Addrs()
		for _, address := range networks {
			network, ok := address.(*net.IPNet)
			if !ok || network.IP.To4() == nil || len(network.Mask) == 0 {
				continue
			}
			ip, mask := network.IP.To4(), network.Mask
			if len(mask) == net.IPv6len {
				mask = mask[12:]
			}
			if ip.IsPrivate() || ip.IsLinkLocalUnicast() {
				result = append(result, net.IPNet{IP: ip, Mask: mask})
			}
		}
	}
	return result
}

// OffField says why this computer cannot reach the field's others, or nothing when it is on their network.
func OffField() string {
	addresses := []net.IP{}
	for _, network := range privateNetworks() {
		addresses = append(addresses, network.IP)
	}
	return offField(addresses)
}

func offField(addresses []net.IP) string {
	others, noneGiven := []string{}, false
	for _, address := range addresses {
		if ip, ok := netip.AddrFromSlice(address); ok && fieldNetwork.Contains(ip) {
			return ""
		}
		if address.IsLinkLocalUnicast() {
			noneGiven = true // What a computer gives itself when nobody on the network does.
		} else {
			others = append(others, address.String())
		}
	}
	const connect = " Connect it to the field's switch with a cable, or to the field's Wi-Fi."
	switch {
	case len(others) > 0:
		return "This computer is on another network, as " + strings.Join(others, " and ") + ". The field's addresses " +
			"begin with 10.0.100." + connect
	case noneGiven:
		return "This computer's network gave it no address. Are the field's router and switch on? Or give this computer " +
			"a fixed address that begins with 10.0.100."
	}
	return "This computer is not on the field's network." + connect
}
