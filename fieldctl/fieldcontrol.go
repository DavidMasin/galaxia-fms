// Who may change the field from another computer when the field has no key of its own: somebody signed in on that
// computer, with an account that may change the field's mode. The network map's rules come first (FieldAppAccess).

package fieldctl

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net"
	"net/http"
	"slices"
	"time"
)

const permFieldMode = "field_mode"

// controlIdleLimit is how long after somebody's last request to Galaxia their computer still counts as theirs.
const controlIdleLimit = 5 * time.Minute

// pairedDevice is the device that had an address when Galaxia last saw somebody signed in there.
type pairedDevice struct {
	mac  string
	seen time.Time
}

// MayChangeField says whether somebody who may change the field's mode is signed in on the computer at ip. It works
// with access by login off, too.
//
// The best proof is the request's own: a browser signed in to Galaxia sends its cookie to this app as well, since they
// are at the same address, and a program can send its token. Galaxia is asked whose it is. The driver station app has
// neither. For it, somebody has to be signed in on that computer, which is told by its address and MAC address.
func (access *LoginAccess) MayChangeField(ctx context.Context, ip, cookie, authorization string) bool {
	if parsed := net.ParseIP(ip); parsed == nil || !parsed.IsPrivate() {
		return false
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if access.mayWithSignIn(ctx, ip, cookie, authorization) || access.mayByDevice(ctx, ip) {
		return true
	}
	access.mutex.Lock()
	last := access.wanting[ip]
	access.wanting[ip] = time.Now()
	access.mutex.Unlock()
	if time.Since(last) > time.Minute {
		log.Printf("Access: %s asked to change the field, and may not", ip)
	}
	return false
}

// mayWithSignIn asks Galaxia whose cookie or token came with a request.
func (access *LoginAccess) mayWithSignIn(ctx context.Context, ip, cookie, authorization string) bool {
	if cookie == "" && authorization == "" {
		return false
	}
	settings := access.controller.Profile.FmsAccess()
	fms := NewFms(settings)
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, fms.Url+"/api/v1/auth", nil)
	if err != nil {
		return false
	}
	for name, value := range map[string]string{"Cookie": cookie, "Authorization": authorization} {
		if value != "" {
			request.Header.Set(name, value)
		}
	}
	if settings.Token != "" {
		// So that Galaxia notes the use where it was, and not at this computer.
		request.Header.Set("X-Galaxia-Device", ip)
		request.Header.Set("X-Galaxia-Field-Token", settings.Token)
	}
	response, err := fms.Client.Do(request)
	if err != nil {
		return false
	}
	defer response.Body.Close()
	// The account, and not the identity: Galaxia also gives one to this computer's address, where this request comes
	// from, whoever sent it here.
	var answer struct {
		Account *accessAccount `json:"account"`
	}
	return response.StatusCode == http.StatusOK &&
		json.NewDecoder(io.LimitReader(response.Body, 1<<20)).Decode(&answer) == nil && answer.Account != nil &&
		slices.Contains(answer.Account.Permissions, permFieldMode)
}

func (access *LoginAccess) mayByDevice(ctx context.Context, ip string) bool {
	if pass := access.pass(ip, true); access.settings().On && pass != nil && pass.may(permFieldMode) {
		return true
	}
	devices, _ := access.galaxiaDevices(ctx)
	// The newest sign-in of a computer counts.
	var newest galaxiaDevice
	for _, device := range devices {
		if device.Address == ip && device.LastSeenAt.After(newest.LastSeenAt) {
			newest = device
		}
	}
	if time.Since(newest.LastSeenAt) > controlIdleLimit || !slices.Contains(newest.Permissions, permFieldMode) {
		return false
	}
	access.mutex.Lock()
	paired := access.paired[ip]
	access.mutex.Unlock()
	return paired.mac != "" && paired.mac == access.macOf(ip)
}

// pair notes which device has each address that Galaxia has just seen somebody at. An older sighting says nothing: the
// address may have gone to another device since.
func (access *LoginAccess) pair(devices []galaxiaDevice) {
	for _, device := range devices {
		access.mutex.Lock()
		known := access.paired[device.Address]
		access.mutex.Unlock()
		if !device.LastSeenAt.After(known.seen) || time.Since(device.LastSeenAt) > 4*accessCheckInterval {
			continue
		}
		if mac := access.macOf(device.Address); mac != "" {
			access.mutex.Lock()
			access.paired[device.Address] = pairedDevice{mac, device.LastSeenAt}
			access.mutex.Unlock()
		}
	}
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
