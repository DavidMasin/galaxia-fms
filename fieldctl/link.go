// How the driver station app finds the field app and joins the field: a UDP beacon on the field network, and the
// stop panel registered as a Galaxia device whose stops are bound to the driver station's station.

package fieldctl

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/DavidMasin/galaxia-fms/device"
	"net"
	"strings"
	"time"
)

// Beacon is what the field app broadcasts every two seconds.
type Beacon struct {
	App       string `json:"app"` // always "galaxia-field"
	FieldName string `json:"fieldName"`
	Port      int    `json:"port"`
	Mode      string `json:"mode"`
	// Simulated marks a field app started with -simulate. Driver station apps only take one from their own computer,
	// so that trying the app on a laptop on the field network never draws the real driver stations to it.
	Simulated bool `json:"simulated,omitempty"`
	// Filled in by the receiver from the packet's source.
	Address string `json:"address"`
}

// Broadcast sends the beacon on every IPv4 network of this computer until ctx ends.
func Broadcast(ctx context.Context, beacon func() Beacon) {
	conn, err := net.ListenUDP("udp4", &net.UDPAddr{})
	if err != nil {
		return
	}
	defer conn.Close()
	for {
		data, _ := json.Marshal(beacon())
		for _, target := range broadcastAddresses() {
			_, _ = conn.WriteToUDP(data, &net.UDPAddr{IP: target, Port: DiscoveryPort})
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(2 * time.Second):
		}
	}
}

func broadcastAddresses() []net.IP {
	targets := []net.IP{net.IPv4bcast}
	interfaces, _ := net.Interfaces()
	for _, iface := range interfaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		addresses, _ := iface.Addrs()
		for _, address := range addresses {
			network, ok := address.(*net.IPNet)
			if !ok || network.IP.To4() == nil {
				continue
			}
			ip := network.IP.To4()
			broadcast := make(net.IP, 4)
			for i := range ip {
				broadcast[i] = ip[i] | ^network.Mask[i]
			}
			targets = append(targets, broadcast)
		}
	}
	return targets
}

// Listen reports every field app heard, until ctx ends.
func Listen(ctx context.Context, found func(Beacon)) error {
	conn, err := net.ListenUDP("udp4", &net.UDPAddr{Port: DiscoveryPort})
	if err != nil {
		return err
	}
	go func() {
		<-ctx.Done()
		conn.Close()
	}()
	buffer := make([]byte, 2048)
	for {
		n, source, err := conn.ReadFromUDP(buffer)
		if err != nil {
			return nil
		}
		var beacon Beacon
		if json.Unmarshal(buffer[:n], &beacon) != nil || beacon.App != "galaxia-field" {
			continue
		}
		beacon.Address = fmt.Sprintf("%s:%d", source.IP, beacon.Port)
		found(beacon)
	}
}

// StopPanel is the driver station app's E-stop and A-stop, as the field app is asked to bind them.
type StopPanel struct {
	DeviceId string `json:"deviceId"`
	Station  string `json:"station"` // R1..B3
}

// StopBindingIds are the ids the field app gives a stop panel's bindings, so that it can replace them.
func StopBindingIds(deviceId string) []string {
	return []string{deviceId + "-estop", deviceId + "-astop"}
}

// JoinStopPanel approves the stop panel's device if it is waiting, and binds its two stops to its station, in
// place of any station it was bound to before.
func JoinStopPanel(ctx context.Context, fms *Fms, panel StopPanel) error {
	if !device.ValidDeviceID(panel.DeviceId) {
		return fmt.Errorf("%q is not a device id", panel.DeviceId)
	}
	station := strings.ToUpper(panel.Station)
	devices, err := fms.Devices(ctx)
	if err != nil {
		return err
	}
	found := false
	for _, info := range devices.Devices {
		if info.ID != panel.DeviceId {
			continue
		}
		found = true
		switch info.State {
		case "pending":
			if err = fms.Approve(ctx, panel.DeviceId); err != nil {
				return err
			}
		case "blocked":
			return fmt.Errorf("the stop panel %s is blocked on Galaxia's Devices page", panel.DeviceId)
		}
	}
	if !found {
		return fmt.Errorf("Galaxia has not heard from the stop panel %s yet", panel.DeviceId)
	}
	ids := StopBindingIds(panel.DeviceId)
	return fms.AddBindings(ctx, []*device.InputBinding{
		{ID: ids[0], Device: panel.DeviceId, Channel: "estop", Action: device.Action{Field: "estop", Station: station}},
		{ID: ids[1], Device: panel.DeviceId, Channel: "astop", Action: device.Action{Field: "astop", Station: station}},
	})
}

// OtherStopPanels lists the other driver station stop panels whose E-stop is bound to the same station as panel's:
// two driver station apps left on the same station (each starts on R1) would both stop that station's robot, and
// neither its own.
func OtherStopPanels(ctx context.Context, fms *Fms, panel StopPanel) ([]string, error) {
	state, err := fms.Bindings(ctx)
	if err != nil || state.Set == nil {
		return nil, err
	}
	station := strings.ToUpper(panel.Station)
	var others []string
	for _, input := range state.Set.Inputs {
		if input == nil || input.Device == panel.DeviceId || input.ID != input.Device+"-estop" {
			continue
		}
		if input.Action.Field == "estop" && strings.EqualFold(input.Action.Station, station) {
			others = append(others, input.Device)
		}
	}
	return others, nil
}
