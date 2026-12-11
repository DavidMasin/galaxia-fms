package fieldctl

import (
	"context"
	"fmt"
	"github.com/gosnmp/gosnmp"
	"github.com/stretchr/testify/assert"
	"net/http"
	"net/http/httptest"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"
)

// fakeHP1700 is a 1700-24's web page as read from David's switch: the same forms, names, session numbers and
// JavaScript arrays, and the rules the page enforces.
type fakeHP1700 struct {
	mutex    sync.Mutex
	password string
	seid     string // Logged in with this cookie.
	session  int    // The page counter.
	vlans    []int
	members  map[int]map[int]bool
	pvid     map[int]int
	aware    map[int]bool
	editing  int // The VLAN the last Modify opened.
	posts    []string
	refuse   bool // Answer every apply without keeping it.
}

func newFakeHP1700() *fakeHP1700 {
	fake := &fakeHP1700{session: 492700, vlans: []int{1}, members: map[int]map[int]bool{1: {}}, pvid: map[int]int{},
		aware: map[int]bool{}}
	for port := 1; port <= 24; port++ {
		fake.members[1][port] = true
		fake.pvid[port] = 1
	}
	return fake
}

func (fake *fakeHP1700) action(path string) string {
	fake.session += 100
	return fmt.Sprintf("%s?session=%d", path, fake.session)
}

func quoted(values []string) string {
	return `"` + strings.Join(values, `","`) + `"`
}

func (fake *fakeHP1700) listPage() string {
	var page strings.Builder
	fmt.Fprintf(&page, `<html><body><script>var isVlanFull = 0;</script>`+
		`<form name="form1" method="post" action="%s" ><table>`, fake.action("/vlans/vlan_mconf.html"))
	for place := 0; place < 64; place++ {
		if place < len(fake.vlans) {
			fmt.Fprintf(&page, `<td class="datacenter"><input name="R10" type="radio" value="%d" %s ><br> %d</td>`+"\n",
				place, map[bool]string{true: "checked", false: ""}[place == 0], fake.vlans[place])
		} else {
			fmt.Fprintf(&page, `<td class="datacenter"><input name="R10" type="radio" value="%d" disabled><br>  </td>`+
				"\n", place)
		}
	}
	page.WriteString(`</table></form></body></html>`)
	return page.String()
}

func (fake *fakeHP1700) groupPage(vlan int) string {
	members := make([]string, 60)
	for entry := 1; entry <= 60; entry++ {
		switch {
		case entry > 24:
			members[entry-1] = "0"
		case fake.members[vlan][entry]:
			members[entry-1] = "1"
		}
	}
	return fmt.Sprintf(`<html><body><form name="form2" method="POST" action="%s">`+
		`<tr><td class="mainhead" colspan="4">VLAN ID: %d</td></tr><script>var nphys = 24;`+"\n"+
		`var VlanMember = new Array(%s);`+"\n"+`var mgmt_vid = 1;</script></form></body></html>`,
		fake.action("/vlans/vlan_setup.html"), vlan, quoted(members))
}

func (fake *fakeHP1700) portPage() string {
	aware, frame, pvid, ingress, masks := make([]string, 60), make([]string, 60), make([]string, 60),
		make([]string, 60), make([]string, 60)
	vids := make([]string, len(fake.vlans))
	for i, vlan := range fake.vlans {
		vids[i] = strconv.Itoa(vlan)
	}
	for i := 0; i < 60; i++ {
		if i >= 24 {
			aware[i], frame[i], pvid[i], ingress[i], masks[i] = "disabled", "disabled", "disabled", "disabled", "0"
			continue
		}
		if fake.aware[i+1] {
			aware[i] = "checked"
		}
		frame[i], pvid[i] = "0", strconv.Itoa(fake.pvid[i+1])
		mask := 0
		for bit, vlan := range fake.vlans {
			if fake.members[vlan][i+1] {
				mask |= 1 << bit
			}
		}
		masks[i] = strconv.Itoa(mask)
	}
	return fmt.Sprintf(`<html><body><form name="tF" method="POST" action="%s">`+
		`<input type="hidden" value="Apply" name="_submit"><script>`+"\n"+
		`var VlanAware = new Array(%s);`+"\n"+`var FrameType = new Array(%s);`+"\n"+`var Pvid = new Array(%s);`+"\n"+
		`var Vids = new Array(%s);`+"\n"+`var ingr = new Array(%s);`+"\n"+`var VidMasks = new Array(%s);`+"\n"+
		`</script></form></body></html>`, fake.action("/vlans/vlan_pconf.html"), quoted(aware), quoted(frame),
		quoted(pvid), quoted(vids), quoted(ingress), quoted(masks))
}

const fakeLoginPage = `<html><body><form action="login.html" method="post" name="tF"><input maxLength="16" ` +
	`name="password" id="password" type="password"></form></body></html>`

func (fake *fakeHP1700) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	fake.mutex.Lock()
	defer fake.mutex.Unlock()
	cookie, _ := r.Cookie("seid")
	_ = r.ParseForm()
	if r.Method == http.MethodPost {
		fake.posts = append(fake.posts, r.URL.Path+" "+r.PostForm.Encode())
	}
	if r.URL.Path == "/login.html" {
		if r.Method == http.MethodPost && cookie != nil && r.PostForm.Get("password") == fake.password {
			fake.seid = cookie.Value
			_, _ = fmt.Fprint(w, `<frameset><frame name="menuFrame" src="menu.html"></frameset>`)
			return
		}
		_, _ = fmt.Fprint(w, fakeLoginPage)
		return
	}
	if cookie == nil || cookie.Value != fake.seid {
		_, _ = fmt.Fprint(w, fakeLoginPage)
		return
	}
	if r.Method == http.MethodPost && r.URL.Query().Get("session") != strconv.Itoa(fake.session) {
		http.Error(w, "stale session", http.StatusForbidden)
		return
	}
	switch {
	case r.URL.Path == "/vlans/vlan_mconf.html" && r.Method == http.MethodGet:
		_, _ = fmt.Fprint(w, fake.listPage())
	case r.URL.Path == "/vlans/vlan_mconf.html":
		switch r.PostForm.Get("submit") {
		case "Add":
			vid, _ := strconv.Atoi(r.PostForm.Get("VID"))
			fake.vlans = append(fake.vlans, vid)
			sort.Ints(fake.vlans)
			fake.members[vid] = map[int]bool{}
			fake.editing = vid
			_, _ = fmt.Fprint(w, fake.groupPage(vid))
		case "Modify":
			place, _ := strconv.Atoi(r.PostForm.Get("R10"))
			fake.editing = fake.vlans[place]
			_, _ = fmt.Fprint(w, fake.groupPage(fake.editing))
		default:
			http.Error(w, "unexpected", http.StatusBadRequest)
		}
	case r.URL.Path == "/vlans/vlan_setup.html":
		if r.PostForm.Get("submit") != "Apply" {
			http.Error(w, "unexpected", http.StatusBadRequest)
			return
		}
		if !fake.refuse {
			members := map[int]bool{}
			for port := 1; port <= 24; port++ {
				name := fmt.Sprintf("R%02x", 15+port)
				if r.PostForm.Get(name) == name {
					members[port] = true
				} else if fake.pvid[port] == fake.editing {
					// The page will not take a port out of its PVID's VLAN.
					members[port] = true
				}
			}
			fake.members[fake.editing] = members
		}
		_, _ = fmt.Fprint(w, fake.listPage())
	case r.URL.Path == "/vlans/vlan_pconf.html" && r.Method == http.MethodGet:
		_, _ = fmt.Fprint(w, fake.portPage())
	case r.URL.Path == "/vlans/vlan_pconf.html":
		if r.PostForm.Get("_submit") != "Apply" || fake.refuse {
			_, _ = fmt.Fprint(w, fake.portPage())
			return
		}
		for port := 1; port <= 24; port++ {
			pvid, _ := strconv.Atoi(r.PostForm.Get(fmt.Sprintf("pvid%d", port)))
			if fake.members[pvid][port] {
				fake.pvid[port] = pvid
			}
			fake.aware[port] = r.PostForm.Get(fmt.Sprintf("R%x", 0x10+port-1)) == "1"
		}
		_, _ = fmt.Fprint(w, fake.portPage())
	default:
		http.NotFound(w, r)
	}
}

// snmpView is what the fake switch would say over SNMP.
func (fake *fakeHP1700) snmpView() map[string][]gosnmp.SnmpPDU {
	fake.mutex.Lock()
	defer fake.mutex.Unlock()
	egress, untagged := map[int][]byte{}, map[int][]byte{}
	for _, vlan := range fake.vlans {
		var members, plain []int
		for port := 1; port <= 24; port++ {
			if fake.members[vlan][port] {
				members = append(members, port)
				if fake.pvid[port] == vlan {
					plain = append(plain, port)
				}
			}
		}
		egress[vlan], untagged[vlan] = bits(members...), bits(plain...)
	}
	return map[string][]gosnmp.SnmpPDU{
		oidVlanEgress:   lists(oidVlanEgress, egress),
		oidVlanUntagged: lists(oidVlanUntagged, untagged),
		oidPvid:         ints(oidPvid, fake.pvid),
	}
}

func fakeHP1700Driver(t *testing.T, fake *fakeHP1700) *HP1700 {
	server := httptest.NewServer(fake)
	t.Cleanup(server.Close)
	profile := hp1700Profile()
	profile.Switch.Address = server.URL
	driver := newHP1700(profile)
	driver.web = newHP1700Web(server.URL, "", server.Client(), nil)
	driver.snmp = func(ctx context.Context) (snmpReader, error) {
		return &fakeSnmp{objects: fake.snmpView()}, nil
	}
	return driver
}

func TestHP1700SetsTheVlansOnItsPage(t *testing.T) {
	fake := newFakeHP1700()
	driver := fakeHP1700Driver(t, fake)
	var log []string
	err := driver.Apply(t.Context(), "fms", func(line string) { log = append(log, line) })
	assert.Nil(t, err, strings.Join(log, "\n"))
	assert.Contains(t, strings.Join(log, "\n"), "checked over SNMP")
	differences, err := driver.Verify(t.Context(), "fms")
	assert.Nil(t, err)
	assert.Equal(t, "", differences)
	assert.Equal(t, []int{1, 10, 20, 30, 40, 50, 60}, fake.vlans)
	fms := driver.profile.Switch.Ports["fms"]
	assert.True(t, fake.members[1][fms])
	assert.Equal(t, 1, fake.pvid[fms])
	for port := 1; port <= 24; port++ {
		assert.True(t, fake.aware[port], "port %d VLAN aware", port)
	}

	// Again: nothing to send but the login.
	fake.posts = nil
	log = nil
	assert.Nil(t, driver.Apply(t.Context(), "fms", func(line string) { log = append(log, line) }))
	for _, post := range fake.posts {
		assert.False(t, strings.Contains(post, "submit=Apply") || strings.Contains(post, "_submit=Apply"), post)
	}
	assert.Contains(t, strings.Join(log, "\n"), "already had these VLANs")

	// And back to normal mode, which takes the stations out of their VLANs.
	assert.Nil(t, driver.Apply(t.Context(), "normal", func(string) {}))
	differences, _ = driver.Verify(t.Context(), "normal")
	assert.Equal(t, "", differences)
}

func TestHP1700FallsBackToHandSteps(t *testing.T) {
	fake := newFakeHP1700()
	fake.password = "secret"
	driver := fakeHP1700Driver(t, fake)
	var log []string
	assert.Equal(t, ErrManualStep, driver.Apply(t.Context(), "fms", func(line string) { log = append(log, line) }))
	assert.Contains(t, strings.Join(log, "\n"), "did not take the password")

	// A switch that answers but keeps nothing.
	fake = newFakeHP1700()
	fake.refuse = true
	driver = fakeHP1700Driver(t, fake)
	log = nil
	assert.Equal(t, ErrManualStep, driver.Apply(t.Context(), "fms", func(line string) { log = append(log, line) }))
	assert.Contains(t, strings.Join(log, "\n"), "did not keep")
	assert.NotEmpty(t, driver.ManualSteps(t.Context(), "fms"))
}

func TestHP1700PagesParse(t *testing.T) {
	// Lines as the real switch serves them.
	list := `<form name="form1" method="post" action="/vlans/vlan_mconf.html?session=494900" >` +
		`<td class="datacenter"><input name="R10" type="radio" value="0" checked  ><br> 1</td>` +
		`<td class="datacenter"><input name="R10" type="radio" value="1"  ><br> 10</td>` +
		`<td class="datacenter"><input name="R10" type="radio" value="7" disabled><br>  </td>`
	action, err := formAction(list, "form1")
	assert.Nil(t, err)
	assert.Equal(t, "/vlans/vlan_mconf.html?session=494900", action)
	places := map[int]int{}
	for _, match := range hp1700ListEntry.FindAllStringSubmatch(list, -1) {
		place, _ := strconv.Atoi(match[1])
		vid, _ := strconv.Atoi(match[2])
		places[vid] = place
	}
	assert.Equal(t, map[int]int{1: 0, 10: 1}, places)
	group, err := parseGroup(`<form name="form2" method="POST" action="/vlans/vlan_setup.html?session=495000">` +
		`<tr><td class="mainhead" colspan="4">VLAN ID: 10</td></tr>` +
		`var VlanMember = new Array("1","","","","","","","","","","1","","","","","","","","","","","","1","1",` +
		`"0","0");`)
	assert.Nil(t, err)
	assert.Equal(t, 10, group.vlan)
	assert.Equal(t, "/vlans/vlan_setup.html?session=495000", group.action)
	assert.Equal(t, "1", group.members[10])
	assert.Equal(t, "R10", memberField(1))
	assert.Equal(t, "R27", memberField(24))
}

func TestHP1700KeepsThisComputerOnVlan1(t *testing.T) {
	want := map[int]hp1700Port{8: {pvid: 10, members: []int{10}}}
	err := applyHP1700(t.Context(), newHP1700Web("127.0.0.1:1", "", nil, nil), want, []int{8})
	assert.ErrorContains(t, err, "must stay on VLAN 1")
}
