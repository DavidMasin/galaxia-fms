// Setting a ProCurve 1700's VLANs through its own web page, the way a browser does, since the switch has no command
// line and its SNMP is read-only. What the page sends was read from David's 1700-24 (J9080A) on 2026-12-11:
//
//   - The browser makes up its session itself: index.html sets a cookie "seid" to a random number, and the switch
//     ties the login (POST /login.html, password=...) to that number. The switch sets no cookie.
//   - Every form posts to its page with "?session=N", N a counter the switch bumps with each page it serves, so a
//     form is always sent to the address the page just read gave it.
//   - VLANs → VLAN Setup (/vlans/vlan_mconf.html): Add sends VID=<vid>&submit=Add; Modify sends R10=<index>&submit=
//     Modify, the index being the VLAN's place in the list (not its number), and answers with the "802.1Q VLAN Group"
//     page for that VLAN. That page posts to /vlans/vlan_setup.html with one checkbox a member port, named "R" and
//     15+port in two hex digits (port 1 R10 … port 24 R27; trunks and LACP groups after), and submit=Apply. Its
//     JavaScript has the members now in VlanMember ("1" member, "" not, "0" not available).
//   - VLANs → VLAN Port Config (/vlans/vlan_pconf.html) posts the whole table at once: _submit=Apply, then for each
//     of the 60 entries i (ports, trunks, LACP; disabled ones left out, as a browser does) R<0x10+i>=1 when VLAN
//     aware, R<0x50+i>=1 when ingress filtering, R<0x90+i> 0 (All) or 1 (Tagged only), and pvid<i+1> the PVID's
//     VLAN number. A port's PVID can only be a VLAN it is a member of. Its JavaScript has the values now.
//   - The switch's own address is in VLAN 1 only, so the computer's port must stay in VLAN 1 with PVID 1.

package fieldctl

import (
	"context"
	"fmt"
	"io"
	"math/rand"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

// hp1700Entries is the 1700-24's rows on its VLAN pages: 24 ports, 12 trunks and 24 LACP groups.
const hp1700Entries = 60

// hp1700Web is a logged-in visit to a 1700's web page.
type hp1700Web struct {
	base     string
	password string
	seid     string
	client   *http.Client
	log      func(string)
}

func newHP1700Web(address, password string, client *http.Client, log func(string)) *hp1700Web {
	if client == nil {
		// The page is on the field network: never through a proxy.
		client = &http.Client{Timeout: 10 * time.Second, Transport: &http.Transport{Proxy: nil}}
	}
	if log == nil {
		log = func(string) {}
	}
	base := address
	if !strings.Contains(base, "://") {
		base = "http://" + base
	}
	return &hp1700Web{base: strings.TrimRight(base, "/"), password: password, client: client, log: log,
		seid: strconv.Itoa(rand.Intn(999_999_999) + 1)}
}

func (web *hp1700Web) request(ctx context.Context, method, path string, form url.Values) (string, error) {
	var body io.Reader
	if form != nil {
		body = strings.NewReader(form.Encode())
	}
	target := path
	if !strings.Contains(target, "://") {
		target = web.base + path
	}
	req, err := http.NewRequestWithContext(ctx, method, target, body)
	if err != nil {
		return "", err
	}
	req.Header.Set("Cookie", "seid="+web.seid)
	if form != nil {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	response, err := web.client.Do(req)
	if err != nil {
		return "", fmt.Errorf("the switch's page at %s did not answer: %w", web.base, err)
	}
	defer response.Body.Close()
	data, err := io.ReadAll(io.LimitReader(response.Body, 2<<20))
	if err != nil {
		return "", fmt.Errorf("reading %s from the switch: %w", path, err)
	}
	if response.StatusCode != http.StatusOK {
		return "", fmt.Errorf("the switch answered %s for %s", response.Status, path)
	}
	page := string(data)
	if path != "/login.html" && isHP1700Login(page) {
		return "", fmt.Errorf("the switch's page logged the app out (at %s)", path)
	}
	return page, nil
}

func isHP1700Login(page string) bool {
	return strings.Contains(page, `name="password"`) || strings.Contains(page, `implementLoginFrames(`)
}

// login logs in with the password set on Setup (none from the factory).
func (web *hp1700Web) login(ctx context.Context) error {
	page, err := web.request(ctx, http.MethodPost, "/login.html", url.Values{"password": {web.password}})
	if err != nil {
		return err
	}
	if !strings.Contains(page, "menu.html") {
		return fmt.Errorf("the switch did not take the password (set the switch password on Setup; it has none " +
			"from the factory)")
	}
	return nil
}

var hp1700Action = regexp.MustCompile(`(?i)<form[^>]*\bname="([^"]+)"[^>]*\baction="([^"]+)"`)

// formAction is where the page's form posts, with the session number the page was served with.
func formAction(page, name string) (string, error) {
	for _, match := range hp1700Action.FindAllStringSubmatch(page, -1) {
		if match[1] == name {
			action := match[2]
			if !strings.HasPrefix(action, "/") {
				action = "/vlans/" + action
			}
			return action, nil
		}
	}
	return "", fmt.Errorf("the switch's page has no form %q (is it a 1700?)", name)
}

var hp1700Array = regexp.MustCompile(`var (\w+) = new Array\(([^)]*)\)`)

// jsArrays reads the page's `var Name = new Array("a","b",...)` lists.
func jsArrays(page string) map[string][]string {
	arrays := map[string][]string{}
	for _, match := range hp1700Array.FindAllStringSubmatch(page, -1) {
		var values []string
		for _, value := range strings.Split(match[2], ",") {
			values = append(values, strings.Trim(strings.TrimSpace(value), `"`))
		}
		arrays[match[1]] = values
	}
	return arrays
}

var hp1700ListEntry = regexp.MustCompile(`name="R10" type="radio" value="(\d+)"[^>]*>\s*<br>\s*(\d+)\s*<`)

// vlanList reads VLAN Setup: each VLAN's place in the list, and where the form posts.
func (web *hp1700Web) vlanList(ctx context.Context) (map[int]int, string, error) {
	page, err := web.request(ctx, http.MethodGet, "/vlans/vlan_mconf.html", nil)
	if err != nil {
		return nil, "", err
	}
	action, err := formAction(page, "form1")
	if err != nil {
		return nil, "", err
	}
	index := map[int]int{}
	for _, match := range hp1700ListEntry.FindAllStringSubmatch(page, -1) {
		place, _ := strconv.Atoi(match[1])
		vid, _ := strconv.Atoi(match[2])
		index[vid] = place
	}
	if len(index) == 0 {
		return nil, "", fmt.Errorf("the switch's VLAN Setup page lists no VLANs")
	}
	return index, action, nil
}

// hp1700Group is a VLAN's "802.1Q VLAN Group" page: its members now and where Apply posts.
type hp1700Group struct {
	vlan    int
	members []string // VlanMember: "1", "" or "0" for each of the 60 entries.
	action  string
}

var hp1700GroupVid = regexp.MustCompile(`VLAN ID:\s*(\d+)`)

func parseGroup(page string) (*hp1700Group, error) {
	action, err := formAction(page, "form2")
	if err != nil {
		return nil, err
	}
	members := jsArrays(page)["VlanMember"]
	if len(members) < HP1700PortCount {
		return nil, fmt.Errorf("the switch's VLAN Group page does not list its ports")
	}
	group := &hp1700Group{members: members, action: action}
	if match := hp1700GroupVid.FindStringSubmatch(page); match != nil {
		group.vlan, _ = strconv.Atoi(match[1])
	}
	return group, nil
}

// openGroup opens a VLAN's group page from VLAN Setup, adding the VLAN first when the switch does not have it.
func (web *hp1700Web) openGroup(ctx context.Context, vlan int) (*hp1700Group, error) {
	index, action, err := web.vlanList(ctx)
	if err != nil {
		return nil, err
	}
	if _, ok := index[vlan]; !ok {
		web.log(fmt.Sprintf("Adding VLAN %d on the switch.", vlan))
		if _, err = web.request(ctx, http.MethodPost, action, url.Values{"VID": {strconv.Itoa(vlan)},
			"submit": {"Add"}}); err != nil {
			return nil, err
		}
		if index, action, err = web.vlanList(ctx); err != nil {
			return nil, err
		}
		if _, ok = index[vlan]; !ok {
			return nil, fmt.Errorf("the switch did not add VLAN %d", vlan)
		}
	}
	page, err := web.request(ctx, http.MethodPost, action, url.Values{"R10": {strconv.Itoa(index[vlan])},
		"submit": {"Modify"}})
	if err != nil {
		return nil, err
	}
	group, err := parseGroup(page)
	if err != nil {
		return nil, err
	}
	if group.vlan != 0 && group.vlan != vlan {
		return nil, fmt.Errorf("the switch opened VLAN %d, not %d", group.vlan, vlan)
	}
	return group, nil
}

func memberField(entry int) string { return fmt.Sprintf("R%02x", 15+entry) }

// setMembers makes the physical ports of a VLAN exactly ports, leaving its trunks and LACP groups as they are.
// It reports whether anything changed.
func (web *hp1700Web) setMembers(ctx context.Context, vlan int, change func(port int, member bool) bool) (bool,
	error) {
	group, err := web.openGroup(ctx, vlan)
	if err != nil {
		return false, err
	}
	form := url.Values{}
	changed := false
	var added, removed []int
	for entry := 1; entry <= len(group.members) && entry <= hp1700Entries; entry++ {
		member := group.members[entry-1] == "1"
		if entry <= HP1700PortCount {
			wanted := change(entry, member)
			if wanted != member {
				changed = true
				if wanted {
					added = append(added, entry)
				} else {
					removed = append(removed, entry)
				}
			}
			member = wanted
		}
		if member && group.members[entry-1] != "0" {
			form.Set(memberField(entry), memberField(entry))
		}
	}
	if !changed {
		return false, nil
	}
	form.Set("submit", "Apply")
	if _, err = web.request(ctx, http.MethodPost, group.action, form); err != nil {
		return false, err
	}
	switch {
	case len(added) > 0 && len(removed) > 0:
		web.log(fmt.Sprintf("VLAN %d: added port%s %s, took out port%s %s.", vlan, plural(added), PortList(added),
			plural(removed), PortList(removed)))
	case len(added) > 0:
		web.log(fmt.Sprintf("VLAN %d: added port%s %s.", vlan, plural(added), PortList(added)))
	default:
		web.log(fmt.Sprintf("VLAN %d: took out port%s %s.", vlan, plural(removed), PortList(removed)))
	}
	// Read it back: the switch's answer to Apply says nothing useful.
	check, err := web.openGroup(ctx, vlan)
	if err != nil {
		return true, err
	}
	for port := 1; port <= HP1700PortCount && port <= len(check.members); port++ {
		if (check.members[port-1] == "1") != (form.Get(memberField(port)) != "") {
			return true, fmt.Errorf("the switch did not keep VLAN %d's ports (port %d)", vlan, port)
		}
	}
	return true, nil
}

// hp1700PortConfig is the VLAN Port Config page as read.
type hp1700PortConfig struct {
	action    string
	aware     []string
	ingress   []string
	frameType []string
	pvid      []string
	vids      []string
	masks     []string
}

func (web *hp1700Web) portConfig(ctx context.Context) (*hp1700PortConfig, error) {
	page, err := web.request(ctx, http.MethodGet, "/vlans/vlan_pconf.html", nil)
	if err != nil {
		return nil, err
	}
	action, err := formAction(page, "tF")
	if err != nil {
		return nil, err
	}
	arrays := jsArrays(page)
	config := &hp1700PortConfig{action: action, aware: arrays["VlanAware"], ingress: arrays["ingr"],
		frameType: arrays["FrameType"], pvid: arrays["Pvid"], vids: arrays["Vids"], masks: arrays["VidMasks"]}
	for _, list := range [][]string{config.aware, config.ingress, config.frameType, config.pvid, config.masks} {
		if len(list) < HP1700PortCount {
			return nil, fmt.Errorf("the switch's VLAN Port Config page does not list its ports")
		}
	}
	return config, nil
}

// memberOf says whether an entry is in a VLAN, from the page's VidMasks (bit x: member of Vids[x]).
func (config *hp1700PortConfig) memberOf(entry, vlan int) bool {
	mask, _ := strconv.Atoi(config.masks[entry])
	for bit, vid := range config.vids {
		if vid == strconv.Itoa(vlan) {
			return mask&(1<<bit) != 0
		}
	}
	return false
}

// vlans is what the page says of every port: the VLANs it is in, and its PVID.
func (config *hp1700PortConfig) vlans() (*SwitchVlans, error) {
	vlans := &SwitchVlans{Members: map[int][]int{}, Untagged: map[int][]int{}, Pvid: map[int]int{}}
	ids := make([]int, len(config.vids))
	for bit, vid := range config.vids {
		id, err := strconv.Atoi(vid)
		if err != nil && vid != "" {
			return nil, fmt.Errorf("the switch's VLAN Port Config page lists a VLAN %q", vid)
		}
		ids[bit] = id
	}
	for port := 1; port <= HP1700PortCount; port++ {
		mask, err := strconv.ParseUint(config.masks[port-1], 10, 64)
		if err != nil {
			return nil, fmt.Errorf("the switch's VLAN Port Config page does not say port %d's VLANs", port)
		}
		pvid, err := strconv.Atoi(config.pvid[port-1])
		if err != nil {
			return nil, fmt.Errorf("the switch's VLAN Port Config page does not say port %d's PVID", port)
		}
		vlans.Pvid[port] = pvid
		for bit, id := range ids {
			if id > 0 && bit < 64 && mask&(1<<bit) != 0 {
				vlans.Members[id] = append(vlans.Members[id], port)
			}
		}
	}
	return vlans, nil
}

// setPorts sends the whole table back with every port VLAN aware, taking all frames, on its wanted PVID; trunks,
// LACP groups and ingress filtering as they are. It reports whether anything changed.
func (web *hp1700Web) setPorts(ctx context.Context, pvids map[int]int) (bool, error) {
	config, err := web.portConfig(ctx)
	if err != nil {
		return false, err
	}
	form := url.Values{"_submit": {"Apply"}}
	var changed []int
	for i := 0; i < len(config.pvid) && i < hp1700Entries; i++ {
		port := i + 1
		aware, frame, pvid := config.aware[i], config.frameType[i], config.pvid[i]
		if want, ok := pvids[port]; ok && port <= HP1700PortCount {
			if !config.memberOf(i, want) {
				return false, fmt.Errorf("port %d is not in VLAN %d yet, so it cannot be its PVID", port, want)
			}
			if aware != "checked" || frame != "0" || pvid != strconv.Itoa(want) {
				changed = append(changed, port)
			}
			aware, frame, pvid = "checked", "0", strconv.Itoa(want)
		}
		if aware != "disabled" && aware != "" {
			form.Set(fmt.Sprintf("R%x", 0x10+i), "1")
		}
		if i < len(config.ingress) && config.ingress[i] == "checked" {
			form.Set(fmt.Sprintf("R%x", 0x50+i), "1")
		}
		if frame != "disabled" {
			form.Set(fmt.Sprintf("R%x", 0x90+i), frame)
			form.Set(fmt.Sprintf("pvid%d", port), pvid)
		}
	}
	if len(changed) == 0 {
		return false, nil
	}
	if _, err = web.request(ctx, http.MethodPost, config.action, form); err != nil {
		return false, err
	}
	web.log(fmt.Sprintf("Port%s %s: PVID, VLAN aware and Packet Type All set.", plural(changed), PortList(changed)))
	check, err := web.portConfig(ctx)
	if err != nil {
		return true, err
	}
	for port, want := range pvids {
		if port <= len(check.pvid) && check.pvid[port-1] != strconv.Itoa(want) {
			return true, fmt.Errorf("the switch did not keep port %d's PVID %d (it has %s)", port, want,
				check.pvid[port-1])
		}
	}
	return true, nil
}

// applyHP1700 puts the switch's ports in a layout through its page, in an order the page allows and that never
// takes the management VLAN away from the ports that need it: ports join every VLAN they gain, take their PVIDs,
// then leave the VLANs they are no longer in. planFor decides which ports, from what the switch has now, and may
// refuse; the ports it leaves out are not touched.
func applyHP1700(ctx context.Context, web *hp1700Web, planFor func(*SwitchVlans) (hp1700Plan, error),
	keepInVlan1 []int) error {
	if err := web.login(ctx); err != nil {
		return err
	}
	config, err := web.portConfig(ctx)
	if err != nil {
		return err
	}
	current, err := config.vlans()
	if err != nil {
		return err
	}
	plan, err := planFor(current)
	if err != nil {
		return err
	}
	for _, note := range plan.notes() {
		web.log(note)
	}
	want := plan.want
	for _, port := range keepInVlan1 {
		if layout, ok := want[port]; ok && layout.pvid != 1 {
			return fmt.Errorf("port %d (this computer's) must stay on VLAN 1, the only VLAN the switch's own "+
				"address is in", port)
		}
	}
	wantedIn := map[int]map[int]bool{}
	pvids := map[int]int{}
	for port, layout := range want {
		pvids[port] = layout.pvid
		for _, vlan := range layout.members {
			if wantedIn[vlan] == nil {
				wantedIn[vlan] = map[int]bool{}
			}
			wantedIn[vlan][port] = true
		}
	}
	vlans := make([]int, 0, len(wantedIn))
	for vlan := range wantedIn {
		vlans = append(vlans, vlan)
	}
	sort.Ints(vlans)

	changed := false
	// 1. Ports join the VLANs they gain.
	for _, vlan := range vlans {
		did, err := web.setMembers(ctx, vlan, func(port int, member bool) bool {
			return member || wantedIn[vlan][port]
		})
		if err != nil {
			return err
		}
		changed = changed || did
	}
	// 2. PVIDs.
	did, err := web.setPorts(ctx, pvids)
	if err != nil {
		return err
	}
	changed = changed || did
	// 3. Ports leave every VLAN they are no longer in, the switch's other VLANs too.
	index, _, err := web.vlanList(ctx)
	if err != nil {
		return err
	}
	present := make([]int, 0, len(index))
	for vlan := range index {
		present = append(present, vlan)
	}
	sort.Ints(present)
	for _, vlan := range present {
		did, err := web.setMembers(ctx, vlan, func(port int, member bool) bool {
			if _, placed := want[port]; !placed {
				return member
			}
			return wantedIn[vlan][port]
		})
		if err != nil {
			return err
		}
		changed = changed || did
	}
	if !changed {
		web.log("The switch already had these VLANs.")
	}
	return nil
}
