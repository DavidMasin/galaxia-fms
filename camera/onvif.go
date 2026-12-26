package camera

import (
	"bytes"
	"cmp"
	"context"
	"crypto/rand"
	"crypto/sha1"
	"encoding/base64"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"slices"
	"strings"
	"time"
)

// Most network cameras speak ONVIF: they answer a question to everyone (WS-Discovery), and tell the address of their
// video to who knows their password. So nobody has to look for an rtsp:// address in a manual.

// NetworkCamera is one that answered.
type NetworkCamera struct {
	Name    string `json:"name"`    // What its maker calls it.
	Address string `json:"address"` // Its IP address.
	service string // Where it answers questions about itself.
}

var onvifGroup = &net.UDPAddr{IP: net.IPv4(239, 255, 255, 250), Port: 3702}

const onvifQuestion = `<?xml version="1.0" encoding="UTF-8"?>
<e:Envelope xmlns:e="http://www.w3.org/2003/05/soap-envelope" xmlns:w="http://schemas.xmlsoap.org/ws/2004/08/addressing" ` +
	`xmlns:d="http://schemas.xmlsoap.org/ws/2005/04/discovery" xmlns:dn="http://www.onvif.org/ver10/network/wsdl">` +
	`<e:Header><w:MessageID>uuid:%s</w:MessageID><w:To>urn:schemas-xmlsoap-org:ws:2005:04:discovery</w:To>` +
	`<w:Action>http://schemas.xmlsoap.org/ws/2005/04/discovery/Probe</w:Action></e:Header>` +
	`<e:Body><d:Probe><d:Types>dn:NetworkVideoTransmitter</d:Types></d:Probe></e:Body></e:Envelope>`

// FindNetworkCameras asks on the field's network, and on no other: the cameras of a school are not ours to find.
func FindNetworkCameras(ctx context.Context) []NetworkCamera {
	return findNetworkCameras(ctx, fieldAddresses(), onvifGroup, 3*time.Second)
}

func findNetworkCameras(ctx context.Context, from []net.IP, to *net.UDPAddr, wait time.Duration) []NetworkCamera {
	answers := make(chan NetworkCamera)
	deadline := time.Now().Add(wait)
	for _, ip := range from {
		go func() {
			defer func() { answers <- NetworkCamera{} }()
			// From each address by itself: the system would send to a group on one network only.
			connection, err := net.ListenUDP("udp4", &net.UDPAddr{IP: ip})
			if err != nil {
				return
			}
			defer connection.Close()
			_ = connection.SetReadDeadline(deadline)
			id := newID() + newID()
			question := fmt.Appendf(nil, onvifQuestion, id[:8]+"-"+id[8:12]+"-"+id[12:16]+"-"+id[16:20]+"-"+id[20:])
			_, _ = connection.WriteToUDP(question, to)
			buffer := make([]byte, 1<<16)
			for ctx.Err() == nil && time.Now().Before(deadline) {
				size, sender, err := connection.ReadFromUDP(buffer)
				if err != nil {
					continue
				}
				if camera, ok := parseNetworkCamera(buffer[:size], sender.IP); ok {
					answers <- camera
				}
			}
		}()
	}
	found := []NetworkCamera{}
	for left := len(from); left > 0; {
		camera := <-answers
		if camera.Address == "" {
			left--
		} else if len(found) < 100 && !slices.ContainsFunc(found, func(one NetworkCamera) bool {
			return one.Address == camera.Address
		}) {
			found = append(found, camera)
		}
	}
	slices.SortFunc(found, func(a, b NetworkCamera) int { return cmp.Compare(a.Address, b.Address) })
	return found
}

func parseNetworkCamera(answer []byte, from net.IP) (NetworkCamera, bool) {
	var envelope struct {
		Matches []struct {
			Types, Scopes, XAddrs string
		} `xml:"Body>ProbeMatches>ProbeMatch"`
	}
	if xml.Unmarshal(answer, &envelope) != nil {
		return NetworkCamera{}, false
	}
	for _, match := range envelope.Matches {
		if !strings.Contains(match.Types, "NetworkVideoTransmitter") {
			continue // Printers answer such questions too.
		}
		for _, service := range strings.Fields(match.XAddrs) {
			// Only itself: whoever answers cannot send this program, with the password, somewhere else.
			parsed, err := url.Parse(service)
			if err != nil || parsed.Scheme != "http" && parsed.Scheme != "https" || parsed.Hostname() != from.String() {
				continue
			}
			camera := NetworkCamera{Name: "Network camera", Address: from.String(), service: service}
			for _, kind := range []string{"/hardware/", "/name/"} { // The name is best, where it has one.
				for _, scope := range strings.Fields(match.Scopes) {
					if _, value, ok := strings.Cut(scope, "onvif://www.onvif.org"+kind); ok {
						if name, err := url.PathUnescape(value); err == nil && name != "" && len(name) < 100 {
							camera.Name = name
						}
					}
				}
			}
			return camera, true
		}
	}
	return NetworkCamera{}, false
}

var errPassword = errors.New("the camera does not accept this name and password")

// onvifClient asks one camera.
type onvifClient struct {
	user, password string
	ahead          time.Duration // How far the camera's clock is ahead of this one's: it checks the time of a question.
}

func (client onvifClient) ask(ctx context.Context, service, question string, answer any) error {
	header := ""
	if client.user != "" {
		nonce := make([]byte, 16)
		_, _ = rand.Read(nonce)
		created := time.Now().Add(client.ahead).UTC().Format("2006-01-02T15:04:05.000Z")
		digest := sha1.Sum(slices.Concat(nonce, []byte(created), []byte(client.password)))
		const security = "http://docs.oasis-open.org/wss/2004/01/oasis-200401-wss-"
		header = `<e:Header><s:Security e:mustUnderstand="1" xmlns:s="` + security + `wssecurity-secext-1.0.xsd" xmlns:u="` +
			security + `wssecurity-utility-1.0.xsd"><s:UsernameToken><s:Username>` + escapeXML(client.user) +
			`</s:Username><s:Password Type="` + security + `username-token-profile-1.0#PasswordDigest">` +
			base64.StdEncoding.EncodeToString(digest[:]) + `</s:Password><s:Nonce EncodingType="` + security +
			`soap-message-security-1.0#Base64Binary">` + base64.StdEncoding.EncodeToString(nonce) +
			`</s:Nonce><u:Created>` + created + `</u:Created></s:UsernameToken></s:Security></e:Header>`
	}
	body := `<?xml version="1.0" encoding="UTF-8"?><e:Envelope xmlns:e="http://www.w3.org/2003/05/soap-envelope">` + header +
		`<e:Body>` + question + `</e:Body></e:Envelope>`
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, service, strings.NewReader(body))
	if err != nil {
		return err
	}
	request.Header.Set("Content-Type", "application/soap+xml; charset=utf-8")
	response, err := onvifHTTP.Do(request)
	if err != nil {
		return errors.New("the camera does not answer. Is it on the same network as this computer?")
	}
	defer response.Body.Close()
	said, err := io.ReadAll(io.LimitReader(response.Body, 1<<20))
	if err != nil {
		return err
	}
	if response.StatusCode == http.StatusUnauthorized || bytes.Contains(said, []byte("NotAuthorized")) ||
		bytes.Contains(said, []byte("FailedAuthentication")) {
		return errPassword
	}
	if response.StatusCode != http.StatusOK || xml.Unmarshal(said, answer) != nil {
		return fmt.Errorf("the camera did not understand (%s)", response.Status)
	}
	return nil
}

// No proxy, and no other address than the camera's own.
var onvifHTTP = &http.Client{Timeout: 8 * time.Second, Transport: &http.Transport{DisableKeepAlives: true},
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

func escapeXML(text string) string {
	var escaped strings.Builder
	_ = xml.EscapeText(&escaped, []byte(text))
	return escaped.String()
}

type onvifProfile struct {
	Token string `xml:"token,attr"`
	Video struct {
		Encoding string
		Width    int `xml:"Resolution>Width"`
	} `xml:"VideoEncoderConfiguration"`
}

// bestProfile is the video that costs least to use: the live video is at most 1280 wide, and a larger one would only have
// to be made smaller. Cameras also have a small one, for looking at many at a time.
func bestProfile(profiles []onvifProfile) (onvifProfile, bool) {
	distance := func(profile onvifProfile) int {
		width := profile.Video.Width
		if width < 1280 {
			return 10 * (1280 - width) // Too small is worse than too large.
		}
		return width - 1280
	}
	usable := slices.DeleteFunc(slices.Clone(profiles), func(profile onvifProfile) bool {
		return profile.Token == "" || profile.Video.Width == 0
	})
	if len(usable) == 0 {
		return onvifProfile{}, false
	}
	return slices.MinFunc(usable, func(a, b onvifProfile) int { return cmp.Compare(distance(a), distance(b)) }), true
}

// videoAddress asks the camera for the address of its live video, and puts the name and password into it.
func (camera NetworkCamera) videoAddress(ctx context.Context, user, password string) (string, error) {
	client := onvifClient{}
	var clock struct {
		Time struct {
			Year   int `xml:"Date>Year"`
			Month  int `xml:"Date>Month"`
			Day    int `xml:"Date>Day"`
			Hour   int `xml:"Time>Hour"`
			Minute int `xml:"Time>Minute"`
			Second int `xml:"Time>Second"`
		} `xml:"Body>GetSystemDateAndTimeResponse>SystemDateAndTime>UTCDateTime"`
	}
	const device, media = "http://www.onvif.org/ver10/device/wsdl", "http://www.onvif.org/ver10/media/wsdl"
	// It answers this without a password. One that does not is asked with this computer's time.
	if client.ask(ctx, camera.service, `<GetSystemDateAndTime xmlns="`+device+`"/>`, &clock) == nil && clock.Time.Year > 0 {
		now := clock.Time
		client.ahead = time.Until(time.Date(now.Year, time.Month(now.Month), now.Day, now.Hour, now.Minute, now.Second, 0, time.UTC))
	}
	client.user, client.password = user, password

	var capabilities struct {
		Media string `xml:"Body>GetCapabilitiesResponse>Capabilities>Media>XAddr"`
	}
	if err := client.ask(ctx, camera.service, `<GetCapabilities xmlns="`+device+`"><Category>Media</Category></GetCapabilities>`,
		&capabilities); err != nil {
		return "", err
	}
	service, err := camera.own(capabilities.Media)
	if err != nil {
		return "", errors.New("the camera does not say where its video is")
	}
	var profiles struct {
		Profiles []onvifProfile `xml:"Body>GetProfilesResponse>Profiles"`
	}
	if err := client.ask(ctx, service.String(), `<GetProfiles xmlns="`+media+`"/>`, &profiles); err != nil {
		return "", err
	}
	profile, ok := bestProfile(profiles.Profiles)
	if !ok {
		return "", errors.New("the camera has no video")
	}
	var stream struct {
		Address string `xml:"Body>GetStreamUriResponse>MediaUri>Uri"`
	}
	if err := client.ask(ctx, service.String(), `<GetStreamUri xmlns="`+media+`"><StreamSetup>`+
		`<Stream xmlns="http://www.onvif.org/ver10/schema">RTP-Unicast</Stream>`+
		`<Transport xmlns="http://www.onvif.org/ver10/schema"><Protocol>RTSP</Protocol></Transport></StreamSetup>`+
		`<ProfileToken>`+escapeXML(profile.Token)+`</ProfileToken></GetStreamUri>`, &stream); err != nil {
		return "", err
	}
	address, err := camera.own(stream.Address)
	if err != nil {
		return "", errors.New("the camera does not say where its video is")
	}
	if user != "" {
		address.User = url.UserPassword(user, password)
	}
	return address.String(), CheckNetworkAddress(address.String())
}

// own is an address that the camera gave, on the camera itself. Some give an address from before they were moved to this
// network, and no answer may send the password elsewhere.
func (camera NetworkCamera) own(address string) (*url.URL, error) {
	parsed, err := url.Parse(strings.TrimSpace(address))
	if err != nil || parsed.Host == "" {
		return nil, errors.New("not an address")
	}
	port := parsed.Port()
	parsed.Host = camera.Address
	if port != "" {
		parsed.Host = net.JoinHostPort(camera.Address, port)
	}
	return parsed, nil
}

// LookForNetworkCameras gives the network cameras that are not used here yet.
func (agent *Agent) LookForNetworkCameras(ctx context.Context) []NetworkCamera {
	found := agent.findCameras(ctx)
	agent.mutex.Lock()
	defer agent.mutex.Unlock()
	agent.networkCameras = found
	return slices.DeleteFunc(slices.Clone(found), func(camera NetworkCamera) bool {
		return slices.ContainsFunc(agent.settings.Cameras, func(used CameraSettings) bool {
			address, err := url.Parse(used.ID)
			return used.Kind == KindNetwork && err == nil && address.Hostname() == camera.Address
		})
	})
}

// AddFoundCamera adds one of the cameras that LookForNetworkCameras found last.
func (agent *Agent) AddFoundCamera(ctx context.Context, address, user, password string) error {
	agent.mutex.Lock()
	at := slices.IndexFunc(agent.networkCameras, func(camera NetworkCamera) bool { return camera.Address == address })
	var camera NetworkCamera
	if at >= 0 {
		camera = agent.networkCameras[at]
	}
	agent.mutex.Unlock()
	if at < 0 {
		return errors.New("this camera is not there any more. Look again")
	}
	if ip, err := netip.ParseAddr(camera.Address); err == nil && !fieldNetwork.Contains(ip) && !ip.IsLoopback() {
		return errors.New("this camera has the address " + camera.Address +
			". Give it one on 10.0.100.x in its own app or page first")
	}
	video, err := camera.videoAddress(ctx, user, password)
	if err != nil {
		return err
	}
	return agent.addNetworkCamera(video, "", camera.Name+" at "+camera.Address)
}
