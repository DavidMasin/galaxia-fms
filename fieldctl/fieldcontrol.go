// Who may change the field from another computer when the field has no key of its own: somebody signed in on that
// computer, with an account that may change the field's mode. The network map's rules come first (FieldAppAccess).

package fieldctl

import (
	"context"
	"errors"
	"log"
	"net"
	"slices"
	"time"
)

const permFieldMode = "field_mode"

// MayChangeField says whether somebody who may change the field's mode is signed in on the computer at ip. It works
// with access by login off, too: Galaxia is asked who is signed in there.
func (access *LoginAccess) MayChangeField(ctx context.Context, ip string) bool {
	if parsed := net.ParseIP(ip); parsed == nil || !parsed.IsPrivate() {
		return false
	}
	if pass := access.pass(ip, true); access.settings().On && pass != nil && pass.may(permFieldMode) {
		return true
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	devices, _ := access.galaxiaDevices(ctx)
	// The newest sign-in of a computer counts.
	var newest galaxiaDevice
	for _, device := range devices {
		if device.Address == ip && device.LastSeenAt.After(newest.LastSeenAt) {
			newest = device
		}
	}
	if time.Since(newest.LastSeenAt) < robotIdleLimit && slices.Contains(newest.Permissions, permFieldMode) {
		return true
	}
	access.mutex.Lock()
	access.wanting[ip] = time.Now()
	access.mutex.Unlock()
	log.Printf("Access: %s asked to change the field, and may not", ip)
	return false
}

// letControl lets a computer change the field from now on, as a rule on the network map does.
func (access *LoginAccess) letControl(ctx context.Context, mac string) error {
	mac = NormalizeMac(mac)
	if mac == "" {
		return errors.New("that is not a MAC address")
	}
	profile := access.controller.Profile
	rule := Access{}
	if have := profile.NetworkRules().Devices[mac]; have != nil {
		rule = *have
	}
	rule.FieldApp = "control"
	if err := profile.SetDeviceAccess(mac, &rule); err != nil {
		return err
	}
	if err := profile.Save(); err != nil {
		return err
	}
	access.controller.RefreshNetwork(ctx)
	access.mutex.Lock()
	addresses := make([]string, 0, len(access.wanting))
	for address := range access.wanting {
		addresses = append(addresses, address)
	}
	access.mutex.Unlock()
	for _, address := range addresses {
		if access.macOf(address) == mac {
			access.mutex.Lock()
			delete(access.wanting, address)
			access.mutex.Unlock()
		}
	}
	return nil
}
