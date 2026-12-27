// Boards on this computer's USB ports: finding them, asking them things and loading their firmware.

package setup

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/DavidMasin/galaxia-fms/device"
	"github.com/DavidMasin/galaxia-fms/field-devices/kits"
	"go.bug.st/serial"
	"maps"
	"strings"
	"sync"
	"time"
	"tinygo.org/x/espflasher/pkg/espflasher"
)

const (
	baud     = 115200
	fastBaud = 460800
	// A port nobody asked about for this long is let go, so that another program can have it.
	idleTime = 15 * time.Second
	// Finding networks takes the board a few seconds; everything else is quick.
	answerTime   = 2 * time.Second
	networksTime = 15 * time.Second
)

// opener opens a serial port. Tests put a simulated board behind it.
type opener func(name string, mode *serial.Mode) (serial.Port, error)

// Port is a serial port with what the computer knows about it.
type Port struct {
	Name string `json:"name"`
	// About is what it is called, such as "USB-SERIAL CH340".
	About string `json:"about"`
	// Likely is whether it looks like a board: one of the chips that ESP32 boards and USB adapters have.
	Likely bool `json:"likely"`
}

// usbChips are the makers of the chips between USB and an ESP32: CP210x, CH340, FTDI, Prolific, and Espressif itself.
var usbChips = map[string]string{
	"10C4": "CP210x", "1A86": "CH340", "0403": "FTDI", "067B": "PL2303", "303A": "Espressif",
}

func listPorts() ([]Port, error) {
	found, err := device.ListSerialPorts()
	if err != nil {
		return nil, err
	}
	ports := make([]Port, 0, len(found))
	for _, one := range found {
		chip := usbChips[strings.ToUpper(one.VID)]
		about := one.Product
		if about == "" {
			about = chip
		}
		ports = append(ports, Port{Name: one.Name, About: about, Likely: chip != ""})
	}
	return ports, nil
}

// line is an open port to a board that runs the kits' firmware.
type line struct {
	port    serial.Port
	answers chan map[string]any
	used    time.Time
	gone    chan struct{}
}

// boards keeps the ports that are open. One request at a time goes to a port.
type boards struct {
	open  opener
	mu    sync.Mutex
	lines map[string]*line
	turns map[string]*sync.Mutex
	load  loading
	// simple loads without the helper program that makes a real board load four times as fast; QEMU cannot run it.
	simple bool
}

// loading is how the loading of a board is going.
type loading struct {
	Port    string `json:"port"`
	Running bool   `json:"running"`
	Percent int    `json:"percent"`
	Step    string `json:"step"`
	Done    bool   `json:"done"`
	Error   string `json:"error,omitempty"`
}

func newBoards(open opener) *boards {
	if open == nil {
		open = serial.Open
	}
	b := &boards{open: open, lines: make(map[string]*line), turns: make(map[string]*sync.Mutex)}
	return b
}

// turn makes requests to one port wait for each other.
func (b *boards) turn(port string) *sync.Mutex {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.turns[port] == nil {
		b.turns[port] = new(sync.Mutex)
	}
	return b.turns[port]
}

func (b *boards) connect(name string) (*line, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if one := b.lines[name]; one != nil {
		select {
		case <-one.gone:
			delete(b.lines, name)
		default:
			one.used = time.Now()
			return one, nil
		}
	}
	// Both control lines low: on an ESP32 board they are the reset and boot buttons, and opening the port must not press
	// them.
	port, err := b.open(name, &serial.Mode{BaudRate: baud, InitialStatusBits: &serial.ModemOutputBits{}})
	if err != nil {
		return nil, portError(name, err)
	}
	one := &line{port: port, answers: make(chan map[string]any, 8), used: time.Now(), gone: make(chan struct{})}
	b.lines[name] = one
	go one.read()
	go b.closeWhenIdle(name, one)
	return one, nil
}

func (one *line) read() {
	defer close(one.gone)
	reader := bufio.NewReaderSize(one.port, 16<<10)
	for {
		text, err := reader.ReadString('\n')
		if at := strings.Index(text, `{"galaxia":`); at >= 0 {
			var answer map[string]any
			if json.Unmarshal([]byte(text[at:]), &answer) == nil {
				select {
				case one.answers <- answer:
				default: // Nobody is waiting for it any more.
				}
			}
		}
		if err != nil {
			return
		}
	}
}

func (b *boards) closeWhenIdle(name string, one *line) {
	for {
		select {
		case <-one.gone:
			return
		case <-time.After(idleTime / 3):
		}
		b.mu.Lock()
		idle := b.lines[name] == one && time.Since(one.used) > idleTime
		if idle {
			delete(b.lines, name)
		}
		b.mu.Unlock()
		if idle {
			_ = one.port.Close()
			return
		}
	}
}

func (b *boards) release(name string) {
	b.mu.Lock()
	one := b.lines[name]
	delete(b.lines, name)
	b.mu.Unlock()
	if one != nil {
		_ = one.port.Close()
		<-one.gone
	}
}

func (b *boards) closeAll() {
	b.mu.Lock()
	var names []string
	for name := range b.lines {
		names = append(names, name)
	}
	b.mu.Unlock()
	for _, name := range names {
		b.release(name)
	}
}

var errNoAnswer = errors.New("the board does not answer")

// ask sends a request to the board on a port and returns its answer.
func (b *boards) ask(port string, request map[string]any) (map[string]any, error) {
	what, _ := request["galaxia"].(string)
	turn := b.turn(port)
	if !turn.TryLock() {
		// While the firmware is being loaded nothing else can use the port. Other requests take their turn.
		b.mu.Lock()
		busy := b.load.Running && b.load.Port == port
		b.mu.Unlock()
		if busy {
			return nil, errors.New("the firmware is being loaded")
		}
		turn.Lock()
	}
	defer turn.Unlock()
	one, err := b.connect(port)
	if err != nil {
		return nil, err
	}
	for len(one.answers) > 0 {
		<-one.answers // Left over from a request that was given up.
	}
	text, err := requestLine(what, request)
	if err != nil {
		return nil, err
	}
	if _, err = one.port.Write([]byte(text)); err != nil {
		b.release(port)
		return nil, portError(port, err)
	}
	limit := answerTime
	if what == "networks" {
		limit = networksTime
	}
	timeout := time.After(limit)
	for {
		select {
		case answer := <-one.answers:
			if answer["galaxia"] == what {
				return answer, nil
			}
		case <-one.gone:
			b.release(port)
			return nil, errors.New("the board was unplugged")
		case <-timeout:
			return nil, errNoAnswer
		}
	}
}

// requestLine is a request as the board reads it. The board tells its own requests from the FMS's messages by their first
// word, so that has to be "galaxia". The line break in front ends whatever was left half sent.
func requestLine(what string, request map[string]any) (string, error) {
	rest := maps.Clone(request)
	delete(rest, "galaxia")
	data, err := json.Marshal(rest)
	if err != nil {
		return "", err
	}
	text := fmt.Sprintf("\n{\"galaxia\":%q", what)
	if len(rest) > 0 {
		text += "," + string(data[1:len(data)-1])
	}
	return text + "}\n", nil
}

// portError says what a person can do about a port that cannot be opened.
func portError(name string, err error) error {
	var known *serial.PortError
	if errors.As(err, &known) {
		switch known.Code() {
		case serial.PortBusy:
			return fmt.Errorf("another program uses %s: close the Arduino serial monitor, or take the port out of the "+
				"FMS's USB devices", name)
		case serial.PortNotFound:
			return fmt.Errorf("%s is gone: is the board still plugged in?", name)
		case serial.PermissionDenied:
			return fmt.Errorf("this account may not use %s; on Linux, add it to the dialout group", name)
		}
	}
	return fmt.Errorf("%s: %w", name, err)
}

func (b *boards) loading() loading {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.load
}

// startLoading loads the firmware onto the board on a port, in the background.
func (b *boards) startLoading(port, board string) error {
	b.mu.Lock()
	if b.load.Running {
		b.mu.Unlock()
		return errors.New("a board is being loaded already")
	}
	b.load = loading{Port: port, Running: true, Step: "Looking for the board"}
	b.mu.Unlock()
	go func() {
		turn := b.turn(port)
		turn.Lock()
		b.release(port)
		err := b.flash(port, board)
		turn.Unlock()
		b.mu.Lock()
		defer b.mu.Unlock()
		b.load.Running = false
		if err != nil {
			b.load.Error = err.Error()
			return
		}
		b.load.Done, b.load.Percent, b.load.Step = true, 100, "Loaded"
	}()
	return nil
}

func (b *boards) progress(step string, percent int) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.load.Step, b.load.Percent = step, percent
}

func (b *boards) flash(port, board string) error {
	_, images, err := kits.Firmware()
	if err != nil {
		return err
	}
	parts := make([]espflasher.ImagePart, 0, len(images))
	for _, image := range images {
		parts = append(parts, espflasher.ImagePart{Data: image.Data, Offset: image.Offset})
	}
	started, err := b.flashAt(port, board, fastBaud, parts)
	if started && err != nil && board != kits.BoardEth {
		// Some cables and USB chips lose data at the high speed.
		b.progress("Trying again, slower", 0)
		_, err = b.flashAt(port, board, 0, parts)
	}
	return err
}

// flashAt loads a board with the data at a speed; 0 stays at the first one. It reports whether the board had answered.
func (b *boards) flashAt(port, board string, speed int, parts []espflasher.ImagePart) (started bool, err error) {
	options := espflasher.DefaultOptions()
	options.SerialOpener = b.open
	options.FlashBaudRate = speed
	if b.simple {
		options.SkipStub, options.FlashBaudRate = true, 0
	}
	if board == kits.BoardEth {
		// Its adapter is joined by hand and has no reset wires, so the person puts the board into this state.
		options.ResetMode = espflasher.ResetNoReset
	}
	flasher, err := espflasher.New(port, options)
	if err != nil {
		var known *serial.PortError
		if errors.As(err, &known) {
			return false, portError(port, err)
		}
		if board == kits.BoardEth {
			return false, errors.New("the board does not answer: join IO0 to GND, switch its power off and on, and try " +
				"again")
		}
		return false, errors.New("the board does not answer: hold its BOOT button, press EN once, let go of BOOT and " +
			"try again; if that does not help, try another USB cable, since many carry no data")
	}
	defer flasher.Close()
	if flasher.ChipType() != espflasher.ChipESP32 {
		return false, fmt.Errorf("this board has an %s; the kits need the original ESP32 (ESP32-WROOM-32)",
			flasher.ChipName())
	}
	b.progress("Loading", 0)
	err = flasher.FlashImages(parts, func(current, total int) {
		if total > 0 {
			b.progress("Loading", min(99, current*100/total))
		}
	})
	if err != nil {
		return true, fmt.Errorf("the loading stopped: %w; try again, it starts over", err)
	}
	if board != kits.BoardEth {
		flasher.Reset()
	}
	return true, nil
}
