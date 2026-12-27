// Loads the firmware onto a simulated ESP32 the way it is loaded onto a real one: through the chip's own boot loader, over
// its serial port. It needs Espressif's QEMU and a build of the firmware's `simulated` environment:
//
//	QEMU=.../qemu-system-xtensa KITS_BUILD=.../build/simulated go test ./field-devices/kits/setup -run Simulated -v

package setup

import (
	"bytes"
	"errors"
	"github.com/DavidMasin/galaxia-fms/field-devices/kits"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.bug.st/serial"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

// socketPort is QEMU's serial port, as if it were one of the computer's.
type socketPort struct {
	net.Conn
	timeout time.Duration // Of a read; 0 waits for ever.
	pause   time.Duration // Between 48 bytes that are written.
}

func (p *socketPort) SetMode(*serial.Mode) error { return nil }
func (p *socketPort) Drain() error               { return nil }
func (p *socketPort) ResetInputBuffer() error    { return nil }
func (p *socketPort) ResetOutputBuffer() error   { return nil }
func (p *socketPort) SetDTR(bool) error          { return nil }
func (p *socketPort) SetRTS(bool) error          { return nil }
func (p *socketPort) Break(time.Duration) error  { return nil }
func (p *socketPort) GetModemStatusBits() (*serial.ModemStatusBits, error) {
	return &serial.ModemStatusBits{}, nil
}
func (p *socketPort) SetReadTimeout(timeout time.Duration) error {
	p.timeout = max(timeout, 0)
	return nil
}

// Read ends without an error when nothing came in time, as a serial port does.
func (p *socketPort) Read(data []byte) (int, error) {
	limit := time.Time{}
	if p.timeout > 0 {
		limit = time.Now().Add(p.timeout)
	}
	_ = p.SetReadDeadline(limit)
	n, err := p.Conn.Read(data)
	if errors.Is(err, os.ErrDeadlineExceeded) {
		return n, nil
	}
	return n, err
}

// Write goes in small pieces: QEMU drops what does not fit into the chip's 128 bytes.
func (p *socketPort) Write(data []byte) (int, error) {
	for at := 0; at < len(data); at += 48 {
		if _, err := p.Conn.Write(data[at:min(at+48, len(data))]); err != nil {
			return at, err
		}
		time.Sleep(p.pause)
	}
	return len(data), nil
}

func openSocket(pause time.Duration) opener {
	return func(name string, _ *serial.Mode) (serial.Port, error) {
		conn, err := net.Dial("unix", name)
		return &socketPort{Conn: conn, pause: pause}, err
	}
}

// emptyFlash is a new board's flash.
func emptyFlash() []byte { return bytes.Repeat([]byte{0xff}, 4<<20) }

// power switches a simulated board on and returns the path of its serial port and a function that switches it off. The
// strap says how its pins stand at the start: 0x12 as a board has them, 0x0f with IO0 joined to GND.
func power(t *testing.T, flash []byte, strap string) (port, file string, off func()) {
	qemu := os.Getenv("QEMU")
	if qemu == "" || os.Getenv("KITS_BUILD") == "" {
		t.Skip("needs QEMU and KITS_BUILD")
	}
	folder := t.TempDir()
	port, file = filepath.Join(folder, "port"), filepath.Join(folder, "flash.bin")
	require.Nil(t, os.WriteFile(file, flash, 0o600))
	board := exec.Command(qemu, "-nographic", "-monitor", "none", "-M", "esp32", "-m", "4M",
		"-drive", "file="+file+",if=mtd,format=raw",
		"-serial", "unix:"+port+",server=on,wait=on", "-serial", "null", "-serial", "null",
		"-global", "driver=timer.esp32.timg,property=wdt_disable,value=true",
		"-global", "driver=esp32.gpio,property=strap_mode,value="+strap)
	require.Nil(t, board.Start())
	for range 100 {
		if _, err := os.Stat(port); err == nil {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	return port, file, func() { _ = board.Process.Kill(); _ = board.Wait() }
}

func TestLoadsASimulatedBoard(t *testing.T) {
	flash := emptyFlash()
	copy(flash[0x9000:], "settings and token")
	port, file, off := power(t, flash, "0x0f")
	defer off()
	b := newBoards(openSocket(time.Millisecond))
	b.simple = true
	require.Nil(t, b.startLoading(port, kits.BoardEth))
	assert.NotNil(t, b.startLoading(port, kits.BoardEth))
	for b.loading().Running {
		time.Sleep(50 * time.Millisecond)
	}
	assert.Equal(t, "", b.loading().Error)
	assert.True(t, b.loading().Done)
	off()
	written, err := os.ReadFile(file)
	require.Nil(t, err)
	_, images, err := kits.Firmware()
	require.Nil(t, err)
	for _, image := range images {
		// The loader writes the flash's size into the head of a program, and the sum at its end that goes with it.
		from, to := 4, len(image.Data)
		if image.Data[0] == 0xe9 {
			to -= 32
		}
		same := bytes.Equal(image.Data[from:to], written[int(image.Offset)+from:int(image.Offset)+to])
		assert.True(t, same, image.Name)
	}
	assert.Equal(t, "settings and token", string(written[0x9000:0x9012]))
}

// The firmware as it is loaded wants Wi-Fi, which QEMU has not, so talking to a board goes with the simulated build.
func TestAsksASimulatedBoard(t *testing.T) {
	flash := emptyFlash()
	_, images, err := kits.Firmware()
	require.Nil(t, err)
	for _, image := range images {
		copy(flash[image.Offset:], image.Data)
	}
	if data, err := os.ReadFile(filepath.Join(os.Getenv("KITS_BUILD"), "firmware.bin")); err == nil {
		copy(flash[0x10000:], data)
	}
	b := newBoards(openSocket(10 * time.Millisecond))
	defer b.closeAll()
	var port string
	var hello map[string]any
	for range 5 { // Now and then QEMU does not get through the start (see firmware/test/board.py).
		var off func()
		port, _, off = power(t, flash, "0x12")
		defer off()
		_, err = b.connect(port)
		require.Nil(t, err)
		time.Sleep(4 * time.Second)
		if hello, err = b.ask(port, map[string]any{"galaxia": "hello"}); err == nil {
			break
		}
		b.release(port)
		off()
	}
	require.Nil(t, err)
	assert.Equal(t, "new", hello["state"])
	config := kits.Find("team-stop").Config(kits.BoardDevKit, true)
	config.Parts[0].Pin = 6
	reply, err := b.ask(port, map[string]any{"galaxia": "set", "config": config})
	require.Nil(t, err)
	assert.Equal(t, false, reply["ok"])
	config = kits.Find("team-stop").Config(kits.BoardDevKit, true)
	reply, err = b.ask(port, map[string]any{"galaxia": "set", "config": config})
	require.Nil(t, err)
	assert.Equal(t, true, reply["ok"], reply["error"])
}
