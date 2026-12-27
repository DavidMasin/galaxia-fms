// Updating the firmware of a device over the network. The FMS only says where the firmware is; the device fetches it,
// checks it and changes over by itself.

package device

import "fmt"

// UpdateFirmware asks a device to load the given firmware. It is refused while a match runs, and for a device that
// has not said that it can.
func (m *Manager) UpdateFirmware(id string, firmware DeviceCommand) error {
	m.mu.Lock()
	defer m.unlock()
	dev, err := m.editable(id)
	switch {
	case err != nil:
		return err
	case m.match.Running:
		return errMatchRunning
	case !dev.approved() || !dev.online():
		return fmt.Errorf("device %q is not connected", id)
	case dev.manifest == nil || !dev.manifest.OTA:
		return fmt.Errorf("device %q cannot be updated over the network; load it over USB", id)
	}
	firmware.Do = CommandUpdate
	m.note(id, "update", "Asked to load firmware "+firmware.Version)
	m.broadcast(func(transport Transport) { transport.SendCommand(id, firmware) })
	return nil
}
