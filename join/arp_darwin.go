package join

import (
	"errors"
	"net"
	"net/netip"
	"strconv"
	"syscall"
	"time"
	"unsafe"
)

func changeAddress(adapter net.Interface, address netip.Prefix, on bool) error {
	if !on {
		return command("/sbin/ifconfig", adapter.Name, "inet", address.Addr().String(), "-alias")
	}
	return command("/sbin/ifconfig", adapter.Name, "inet", address.String(), "alias")
}

// packetFilter is a Berkeley packet filter, which is how macOS gives whole packets to a program.
type packetFilter struct {
	file   int
	buffer []byte
}

func openWire(adapter net.Interface) (wire, error) {
	file, err := -1, error(syscall.ENOENT)
	for i := 0; i < 256; i++ {
		// Each is for one program at a time.
		if file, err = syscall.Open("/dev/bpf"+strconv.Itoa(i), syscall.O_RDWR|syscall.O_CLOEXEC, 0); err != syscall.EBUSY {
			break
		}
	}
	if err != nil {
		return nil, err
	}
	size, err := syscall.BpfBuflen(file)
	if err == nil {
		// Only ARP: anything else is not for this program.
		err = errors.Join(
			syscall.SetBpfInterface(file, adapter.Name),
			syscall.SetBpfImmediate(file, 1),
			syscall.SetBpfHeadercmpl(file, 1),
			syscall.SetBpf(file, []syscall.BpfInsn{
				*syscall.BpfStmt(syscall.BPF_LD+syscall.BPF_H+syscall.BPF_ABS, 12),
				*syscall.BpfJump(syscall.BPF_JMP+syscall.BPF_JEQ+syscall.BPF_K, 0x0806, 0, 1),
				*syscall.BpfStmt(syscall.BPF_RET+syscall.BPF_K, 1600),
				*syscall.BpfStmt(syscall.BPF_RET+syscall.BPF_K, 0),
			}))
	}
	if err != nil {
		syscall.Close(file)
		return nil, err
	}
	return &packetFilter{file: file, buffer: make([]byte, size)}, nil
}

func (filter *packetFilter) close() { syscall.Close(filter.file) }

func (filter *packetFilter) send(packet []byte) error {
	_, err := syscall.Write(filter.file, packet)
	return err
}

func (filter *packetFilter) read(until time.Time) ([][]byte, error) {
	wait := syscall.NsecToTimeval(max(int64(10*time.Millisecond), int64(time.Until(until))))
	if err := syscall.SetBpfTimeout(filter.file, &wait); err != nil {
		return nil, err
	}
	size, err := syscall.Read(filter.file, filter.buffer)
	if err != nil && err != syscall.EINTR && err != syscall.EAGAIN {
		return nil, err
	}
	var packets [][]byte
	// One read may bring several, each with a header and starting at a multiple of four.
	for at := 0; err == nil && at+int(unsafe.Sizeof(syscall.BpfHdr{})) <= size; {
		header := (*syscall.BpfHdr)(unsafe.Pointer(&filter.buffer[at]))
		start := at + int(header.Hdrlen)
		end := start + int(header.Caplen)
		if header.Hdrlen == 0 || end > size {
			break
		}
		packets = append(packets, append([]byte(nil), filter.buffer[start:end]...))
		at += (int(header.Hdrlen) + int(header.Caplen) + 3) &^ 3
	}
	return packets, nil
}
