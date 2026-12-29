package join

import (
	"golang.org/x/sys/unix"
	"net"
	"net/netip"
	"time"
)

func changeAddress(adapter net.Interface, address netip.Prefix, on bool) error {
	verb := "del"
	if on {
		verb = "add"
	}
	return command("ip", "address", verb, address.String(), "dev", adapter.Name)
}

type packetSocket int

const arpProtocol = unix.ETH_P_ARP>>8 | unix.ETH_P_ARP&0xff<<8 // In the network's order.

func openWire(adapter net.Interface) (wire, error) {
	socket, err := unix.Socket(unix.AF_PACKET, unix.SOCK_RAW|unix.SOCK_CLOEXEC, arpProtocol)
	if err != nil {
		return nil, err
	}
	if err = unix.Bind(socket, &unix.SockaddrLinklayer{Protocol: arpProtocol, Ifindex: adapter.Index}); err != nil {
		unix.Close(socket)
		return nil, err
	}
	return packetSocket(socket), nil
}

func (socket packetSocket) close() { unix.Close(int(socket)) }

func (socket packetSocket) send(packet []byte) error {
	_, err := unix.Write(int(socket), packet)
	return err
}

func (socket packetSocket) read(until time.Time) ([][]byte, error) {
	wait := unix.NsecToTimeval(max(int64(time.Millisecond), int64(time.Until(until))))
	if err := unix.SetsockoptTimeval(int(socket), unix.SOL_SOCKET, unix.SO_RCVTIMEO, &wait); err != nil {
		return nil, err
	}
	packet := make([]byte, 1600)
	size, err := unix.Read(int(socket), packet)
	if err == unix.EAGAIN || err == unix.EINTR {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return [][]byte{packet[:size]}, nil
}
