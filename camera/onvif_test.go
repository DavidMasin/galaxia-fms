package camera

import (
	"bytes"
	"context"
	"crypto/sha1"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

const testPassword = "p@ss:w/ord&<1>"

// networkCamera is a stand-in for one: its clock is an hour ahead, and it wants a password for all but the time.
func networkCamera(t *testing.T) *httptest.Server {
	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, _ := io.ReadAll(r.Body)
		body := string(data)
		answer := func(inner string) {
			fmt.Fprint(w, `<?xml version="1.0"?><SOAP-ENV:Envelope xmlns:SOAP-ENV="http://www.w3.org/2003/05/soap-envelope" `+
				`xmlns:tds="http://www.onvif.org/ver10/device/wsdl" xmlns:trt="http://www.onvif.org/ver10/media/wsdl" `+
				`xmlns:tt="http://www.onvif.org/ver10/schema"><SOAP-ENV:Body>`+inner+`</SOAP-ENV:Body></SOAP-ENV:Envelope>`)
		}
		now := time.Now().Add(time.Hour).UTC()
		if strings.Contains(body, "GetSystemDateAndTime") {
			answer(fmt.Sprintf(`<tds:GetSystemDateAndTimeResponse><tds:SystemDateAndTime><tt:UTCDateTime><tt:Time><tt:Hour>%d</tt:Hour>`+
				`<tt:Minute>%d</tt:Minute><tt:Second>%d</tt:Second></tt:Time><tt:Date><tt:Year>%d</tt:Year><tt:Month>%d</tt:Month>`+
				`<tt:Day>%d</tt:Day></tt:Date></tt:UTCDateTime></tds:SystemDateAndTime></tds:GetSystemDateAndTimeResponse>`,
				now.Hour(), now.Minute(), now.Second(), now.Year(), now.Month(), now.Day()))
			return
		}
		part := func(name string) string {
			found := regexp.MustCompile(`:` + name + `( [^>]*)?>([^<]*)<`).FindStringSubmatch(body)
			if found == nil {
				return ""
			}
			return found[2]
		}
		nonce, _ := base64.StdEncoding.DecodeString(part("Nonce"))
		digest := sha1.Sum([]byte(string(nonce) + part("Created") + testPassword))
		created, _ := time.Parse(time.RFC3339, part("Created"))
		if part("Username") != "admin" || part("Password") != base64.StdEncoding.EncodeToString(digest[:]) ||
			created.Sub(now).Abs() > 5*time.Second {
			w.WriteHeader(http.StatusBadRequest)
			answer(`<SOAP-ENV:Fault><SOAP-ENV:Code><SOAP-ENV:Subcode><SOAP-ENV:Value>ter:NotAuthorized</SOAP-ENV:Value>` +
				`</SOAP-ENV:Subcode></SOAP-ENV:Code></SOAP-ENV:Fault>`)
			return
		}
		switch {
		case strings.Contains(body, "GetCapabilities"):
			// The address from before it was moved to this network.
			answer(`<tds:GetCapabilitiesResponse><tds:Capabilities><tt:Media><tt:XAddr>http://192.168.1.64:` +
				strings.TrimPrefix(server.URL, "http://127.0.0.1:") + `/media</tt:XAddr></tt:Media></tds:Capabilities>` +
				`</tds:GetCapabilitiesResponse>`)
		case strings.Contains(body, "GetProfiles") && r.URL.Path == "/media":
			answer(`<trt:GetProfilesResponse>` + testProfile("big", 3840) + testProfile("good", 1920) + testProfile("small", 640) +
				`</trt:GetProfilesResponse>`)
		case strings.Contains(body, "<ProfileToken>good</ProfileToken>"):
			answer(`<trt:GetStreamUriResponse><trt:MediaUri><tt:Uri>rtsp://192.168.1.64:554/live?a=1&amp;b=2</tt:Uri></trt:MediaUri>` +
				`</trt:GetStreamUriResponse>`)
		default:
			w.WriteHeader(http.StatusBadRequest)
		}
	}))
	t.Cleanup(server.Close)
	return server
}

func testProfile(token string, width int) string {
	return fmt.Sprintf(`<trt:Profiles token="%s" fixed="true"><tt:Name>x</tt:Name><tt:VideoEncoderConfiguration token="v">`+
		`<tt:Encoding>H264</tt:Encoding><tt:Resolution><tt:Width>%d</tt:Width><tt:Height>720</tt:Height></tt:Resolution>`+
		`</tt:VideoEncoderConfiguration></trt:Profiles>`, token, width)
}

func testMatch(kind, service string) []byte {
	return fmt.Appendf(nil, `<?xml version="1.0"?><s:Envelope xmlns:s="http://www.w3.org/2003/05/soap-envelope" `+
		`xmlns:d="http://schemas.xmlsoap.org/ws/2005/04/discovery"><s:Body><d:ProbeMatches><d:ProbeMatch><d:Types>dn:%s</d:Types>`+
		`<d:Scopes>onvif://www.onvif.org/type/video_encoder onvif://www.onvif.org/hardware/DS-2CD onvif://www.onvif.org/name/Tent%%20camera`+
		`</d:Scopes><d:XAddrs>%s http://[fe80::1]/onvif</d:XAddrs></d:ProbeMatch></d:ProbeMatches></s:Body></s:Envelope>`, kind, service)
}

func TestFindNetworkCameras(t *testing.T) {
	connection, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	assert.Nil(t, err)
	defer connection.Close()
	go func() {
		buffer := make([]byte, 5000)
		size, from, err := connection.ReadFromUDP(buffer)
		if err != nil || !bytes.Contains(buffer[:size], []byte("NetworkVideoTransmitter")) {
			return
		}
		for _, answer := range [][]byte{[]byte("hello"), testMatch("PrintDeviceType", "http://127.0.0.1/printer"),
			testMatch("NetworkVideoTransmitter", "http://10.0.100.66/steal"),
			testMatch("NetworkVideoTransmitter", "http://127.0.0.1:80/onvif"),
			testMatch("NetworkVideoTransmitter", "http://127.0.0.1:80/onvif")} {
			_, _ = connection.WriteToUDP(answer, from)
		}
	}()
	found := findNetworkCameras(t.Context(), []net.IP{net.IPv4(127, 0, 0, 1)}, connection.LocalAddr().(*net.UDPAddr),
		300*time.Millisecond)
	assert.Equal(t, []NetworkCamera{{Name: "Tent camera", Address: "127.0.0.1", service: "http://127.0.0.1:80/onvif"}}, found)
	assert.Empty(t, findNetworkCameras(t.Context(), nil, onvifGroup, time.Minute), "not on the field's network: nobody is asked")
}

func TestVideoAddress(t *testing.T) {
	camera := NetworkCamera{Address: "127.0.0.1", service: networkCamera(t).URL + "/onvif"}
	address, err := camera.videoAddress(t.Context(), "admin", testPassword)
	assert.Nil(t, err)
	parsed, err := url.Parse(address)
	assert.Nil(t, err)
	password, _ := parsed.User.Password()
	assert.Equal(t, testPassword, password)
	assert.Equal(t, "rtsp://admin:xxxxx@127.0.0.1:554/live?a=1&b=2", parsed.Redacted(), "the camera's own address, not the one it tells")
	_, err = camera.videoAddress(t.Context(), "admin", "wrong")
	assert.ErrorIs(t, err, errPassword)
	_, err = camera.videoAddress(t.Context(), "", "")
	assert.ErrorIs(t, err, errPassword)
}

func TestBestProfile(t *testing.T) {
	for want, widths := range map[int][]int{1920: {3840, 1920, 640}, 1280: {1920, 1280}, 2560: {2560, 640}, 640: {352, 640}} {
		profiles := []onvifProfile{{Token: "sound only"}}
		for _, width := range widths {
			profile := onvifProfile{Token: "x"}
			profile.Video.Width = width
			profiles = append(profiles, profile)
		}
		best, ok := bestProfile(profiles)
		assert.True(t, ok)
		assert.Equal(t, want, best.Video.Width)
	}
	_, ok := bestProfile(nil)
	assert.False(t, ok)
}

type lockedBuffer struct {
	mutex sync.Mutex
	bytes.Buffer
}

func (buffer *lockedBuffer) Write(data []byte) (int, error) {
	buffer.mutex.Lock()
	defer buffer.mutex.Unlock()
	return buffer.Buffer.Write(data)
}

func (buffer *lockedBuffer) String() string {
	buffer.mutex.Lock()
	defer buffer.mutex.Unlock()
	return buffer.Buffer.String()
}

// A network camera's password is in the settings file and nowhere else, whatever ffmpeg says about it.
func TestThePasswordStaysHere(t *testing.T) {
	t.Setenv("GALAXIA_FAKE_FFMPEG", "1")
	var logged lockedBuffer
	log.SetOutput(&logged)
	defer log.SetOutput(os.Stderr)
	receiver, err := NewReceiver(t.TempDir())
	assert.Nil(t, err)
	server := httptest.NewServer(receiver)
	defer server.Close()
	agent, err := NewAgent(os.Args[0], t.TempDir())
	assert.Nil(t, err)
	agent.listing = func() []Device { return nil }
	service := networkCamera(t).URL
	agent.findCameras = func(context.Context) []NetworkCamera {
		return []NetworkCamera{{Name: "Tent camera", Address: "127.0.0.1", service: service}}
	}
	assert.Nil(t, agent.Change(func(settings *Settings) error {
		settings.SetUp, settings.To = true, []string{strings.TrimPrefix(server.URL, "http://")}
		return nil
	}))
	assert.ErrorContains(t, agent.AddFoundCamera(t.Context(), "127.0.0.1", "admin", testPassword), "Look again")
	assert.Len(t, agent.LookForNetworkCameras(t.Context()), 1)
	assert.Empty(t, agent.settings.Cameras, "looking uses none")
	assert.ErrorIs(t, agent.AddFoundCamera(t.Context(), "127.0.0.1", "admin", "wrong"), errPassword)
	assert.Nil(t, agent.AddFoundCamera(t.Context(), "127.0.0.1", "admin", testPassword))
	assert.Empty(t, agent.LookForNetworkCameras(t.Context()), "it is used already")

	ctx, cancel := context.WithCancel(t.Context())
	ended := make(chan struct{})
	go func() {
		agent.Run(ctx)
		close(ended)
	}()
	assert.Eventually(t, func() bool {
		cameras := receiver.status().Cameras
		return len(cameras) == 1 && cameras[0].State == StateError
	}, 20*time.Second, 50*time.Millisecond)
	shown := logged.String()
	for _, one := range []any{receiver.status(), receiver.cameraList(), agent.report(), agent.pageState()} {
		data, err := json.Marshal(one)
		assert.Nil(t, err)
		shown += string(data)
	}
	cancel()
	<-ended
	assert.Contains(t, shown, "Tent camera at 127.0.0.1")
	assert.Contains(t, shown, "401 Unauthorized", "what ffmpeg said is in the log")
	_, escaped, _ := strings.Cut(url.UserPassword("admin", testPassword).String(), ":")
	inJSON, _ := json.Marshal(testPassword)
	for _, form := range []string{testPassword, escaped, strings.Trim(string(inJSON), `"`)} {
		assert.NotContains(t, shown, form)
	}
}
