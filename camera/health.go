package camera

import (
	"context"
	"log"
	"net"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

// Health is how a camera's computer is doing, as far as it can tell. Only a Raspberry Pi can say much.
type Health struct {
	Problem     string  `json:"problem,omitempty"` // One sentence that a person can act on.
	Temperature float64 `json:"temperature,omitempty"`
	// FirewallClosed is for the setup page, which can open it.
	FirewallClosed bool `json:"firewall_closed,omitempty"`
}

func (agent *Agent) watchHealth(ctx context.Context) {
	for {
		health := readHealth(ctx)
		agent.mutex.Lock()
		receive := agent.settings.Receive
		agent.mutex.Unlock()
		if receive && agent.FirewallIsOpen != nil && !agent.FirewallIsOpen() {
			health.Problem = "Windows' firewall keeps out the cameras of other computers. Let them in on this computer's " +
				"camera setup page."
			health.FirewallClosed = true
		}
		agent.mutex.Lock()
		changed := health.Problem != agent.health.Problem
		agent.health = health
		agent.mutex.Unlock()
		if changed && health.Problem != "" {
			log.Print(health.Problem)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(10 * time.Second):
		}
	}
}

func readHealth(ctx context.Context) Health {
	health := Health{}
	if data, err := os.ReadFile("/sys/class/thermal/thermal_zone0/temp"); err == nil {
		if value, err := strconv.ParseFloat(strings.TrimSpace(string(data)), 64); err == nil {
			health.Temperature = value / 1000
		}
	}
	if path, err := exec.LookPath("vcgencmd"); err == nil {
		output, _ := exec.CommandContext(ctx, path, "get_throttled").Output()
		health.Problem = piProblem(string(output))
	}
	return health
}

// piProblem reads what the Raspberry Pi says about its power and heat: throttled=0x50005. The low bits are for now and
// the high ones for some time since it started. A weak power supply makes a Pi drop off the network and can damage its
// card, so that one is told for as long as the Pi runs.
func piProblem(output string) string {
	_, value, _ := strings.Cut(strings.TrimSpace(output), "=")
	bits, err := strconv.ParseUint(strings.TrimPrefix(value, "0x"), 16, 32)
	switch {
	case err != nil:
		return ""
	case bits&1 != 0:
		return "The Pi gets too little power now. Use its own power supply, or a shorter and thicker cable."
	case bits&(1<<16) != 0:
		return "The Pi had too little power since it was turned on. Use its own power supply, or a shorter and thicker cable."
	case bits&(1<<2|1<<3) != 0:
		return "The Pi is too hot and has slowed down. Give it air."
	}
	return ""
}

// tellWatchdog tells systemd that the program is well. When it stops telling, systemd starts it again
// (see field-devices/camera/pi/install.sh). Elsewhere it does nothing.
func tellWatchdog() {
	socket := os.Getenv("NOTIFY_SOCKET")
	if socket == "" {
		return
	}
	connection, err := net.Dial("unixgram", socket)
	if err != nil {
		return
	}
	defer connection.Close()
	_, _ = connection.Write([]byte("WATCHDOG=1"))
}
