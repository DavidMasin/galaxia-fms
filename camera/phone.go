package camera

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/subtle"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	_ "embed"
	"encoding/binary"
	"encoding/pem"
	"errors"
	"github.com/DavidMasin/galaxia-fms/look"
	"io"
	"log"
	"math/big"
	"net"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// PhonePort is where phones open the page that makes them a camera.
const PhonePort = 8796

const maxFramesBytes = 8 << 20

var (
	//go:embed phone.html
	phonePage []byte
	//go:embed phone_code.html
	phoneCodePage []byte
	//go:embed qrcode.js
	qrCode []byte
)

// Phones lets a phone be a camera by opening a page: a browser gives a page the camera only over HTTPS, so this has a
// port of its own, with a certificate that this computer made. The page's address has a key in it, from the QR code
// that only this computer shows, so that not everybody on the network can put pictures here.
type Phones struct {
	receiver *Receiver
	key      string
	port     int // 0 when only this computer itself gets through.

	mutex  sync.Mutex
	videos map[string]*phoneVideo // By the camera's name.
}

// phoneVideo is a video on its way from a phone, in many requests.
type phoneVideo struct {
	id        string // The phone makes a new one when it begins again.
	writer    *io.PipeWriter
	fragments fragments
	mutex     sync.Mutex
	silent    *time.Timer
}

// ServePhones serves the page for phones until the context ends.
func (receiver *Receiver) ServePhones(ctx context.Context, listener net.Listener) error {
	key, err := keptFile(filepath.Join(receiver.folder, "phone-key.txt"), func() ([]byte, error) {
		return []byte(newID()), nil
	})
	if err != nil {
		return err
	}
	certificate, err := keptCertificate(filepath.Join(receiver.folder, "phone-certificate.pem"))
	if err != nil {
		return err
	}
	phones := &Phones{receiver: receiver, key: strings.TrimSpace(string(key)), videos: map[string]*phoneVideo{}}
	if address, ok := listener.Addr().(*net.TCPAddr); ok && !address.IP.IsLoopback() {
		phones.port = address.Port
	}
	receiver.mutex.Lock()
	receiver.phones = phones
	receiver.mutex.Unlock()
	server := &http.Server{Handler: phones, ReadTimeout: 20 * time.Second, WriteTimeout: 20 * time.Second,
		TLSConfig: &tls.Config{Certificates: []tls.Certificate{certificate}, MinVersion: tls.VersionTLS12},
		// A phone that has not accepted the certificate yet would fill the log.
		ErrorLog: log.New(io.Discard, "", 0)}
	defer context.AfterFunc(ctx, func() { _ = server.Close() })()
	if err := server.ServeTLS(listener, "", ""); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

// keptFile reads a file of this computer's own, and makes it the first time.
func keptFile(path string, make func() ([]byte, error)) ([]byte, error) {
	if data, err := os.ReadFile(path); err == nil && len(data) > 0 {
		return data, nil
	}
	data, err := make()
	if err != nil {
		return nil, err
	}
	return data, os.WriteFile(path, data, 0o600)
}

// keptCertificate makes a new certificate only when the one there was no longer holds, as phones have to accept it.
func keptCertificate(path string) (tls.Certificate, error) {
	for {
		pair, err := keptFile(path, makeCertificate)
		if err != nil {
			return tls.Certificate{}, err
		}
		certificate, err := tls.X509KeyPair(pair, pair)
		if err == nil && time.Until(certificate.Leaf.NotAfter) > 7*24*time.Hour {
			return certificate, nil
		}
		if err := os.Remove(path); err != nil {
			return tls.Certificate{}, err
		}
	}
}

// makeCertificate gives a certificate and its key. No phone trusts it by itself; a person accepts it once.
func makeCertificate() ([]byte, error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, err
	}
	number, err := rand.Int(rand.Reader, big.NewInt(1<<62))
	if err != nil {
		return nil, err
	}
	// iPhones refuse one that holds for more than 825 days.
	template := &x509.Certificate{SerialNumber: number, Subject: pkix.Name{CommonName: "Galaxia cameras"},
		NotBefore: time.Now().Add(-24 * time.Hour), NotAfter: time.Now().AddDate(0, 0, 800),
		KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		DNSNames: []string{"localhost"}, BasicConstraintsValid: true}
	for _, address := range ownAddresses() {
		template.IPAddresses = append(template.IPAddresses, address.AsSlice())
	}
	certificate, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		return nil, err
	}
	private, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		return nil, err
	}
	return append(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: certificate}),
		pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: private})...), nil
}

// ownAddresses are this computer's addresses on private networks, the field's own first.
func ownAddresses() []netip.Addr {
	result := []netip.Addr{}
	addresses, _ := net.InterfaceAddrs()
	for _, address := range addresses {
		prefix, err := netip.ParsePrefix(address.String())
		if err == nil && prefix.Addr().Is4() && prefix.Addr().IsPrivate() {
			result = append(result, prefix.Addr())
		}
	}
	slices.SortStableFunc(result, func(a, b netip.Addr) int {
		rank := func(address netip.Addr) int {
			if fieldNetwork.Contains(address) {
				return 0
			}
			return 1
		}
		return rank(a) - rank(b)
	})
	return result
}

// phoneAddresses are the page's addresses with the key, for the QR code.
func (receiver *Receiver) phoneAddresses() map[string][]string {
	receiver.mutex.Lock()
	phones := receiver.phones
	receiver.mutex.Unlock()
	result := []string{}
	if phones != nil && phones.port != 0 {
		for _, address := range ownAddresses() {
			result = append(result, "https://"+netip.AddrPortFrom(address, uint16(phones.port)).String()+"/#"+phones.key)
		}
	}
	return map[string][]string{"addresses": result}
}

// ServeHTTP serves phones on the field's network.
func (phones *Phones) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	address, err := netip.ParseAddrPort(r.RemoteAddr)
	ip := address.Addr().Unmap()
	if err != nil || !ip.IsLoopback() && !ip.IsPrivate() {
		http.Error(w, "only from the field's own network", http.StatusForbidden)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	if r.Method == http.MethodGet && r.URL.Path == "/" {
		// The key is not needed to get the page: it is behind the #, which browsers do not send.
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write(phonePage)
		return
	}
	if r.Method == http.MethodGet && look.Serve(w, strings.TrimPrefix(r.URL.Path, "/static/")) {
		return
	}
	if subtle.ConstantTimeCompare([]byte(r.Header.Get("X-Galaxia-Key")), []byte(phones.key)) != 1 {
		http.Error(w, "Scan the QR code on the driver station PC again.", http.StatusForbidden)
		return
	}
	if r.Method != http.MethodPost {
		http.NotFound(w, r)
		return
	}
	name := r.URL.Query().Get("name")
	if r.URL.Path == "/name" {
		phones.giveName(w, name, ip.String())
		return
	}
	if err := phones.receiver.mayBePhone(name, ip.String()); err != nil {
		http.Error(w, err.Error(), http.StatusConflict)
		return
	}
	switch r.URL.Path {
	case "/picture":
		phones.receiver.takePicture(w, r, ip.String())
	case "/start":
		phones.start(w, r, name, ip.String())
	case "/frames":
		phones.takeFrames(w, r, name)
	case "/stop":
		phones.stop(name, "")
		phones.receiver.forgetPhone(name)
		w.WriteHeader(http.StatusNoContent)
	default:
		http.NotFound(w, r)
	}
}

// giveName answers with the name a phone can have: the one it wants, or else the first free phone-1, phone-2 and so on.
func (phones *Phones) giveName(w http.ResponseWriter, wanted, from string) {
	err := phones.receiver.mayBePhone(wanted, from)
	if wanted != "" && err != nil {
		http.Error(w, err.Error(), http.StatusConflict)
		return
	}
	receiver := phones.receiver
	receiver.mutex.Lock()
	defer receiver.mutex.Unlock()
	for i := 1; wanted == ""; i++ {
		if name := "phone-" + strconv.Itoa(i); receiver.feeds[name] == nil {
			wanted = name
		}
	}
	if receiver.feeds[wanted] == nil {
		if len(receiver.feeds) >= maxCameras {
			http.Error(w, "There are already as many cameras as there can be.", http.StatusConflict)
			return
		}
		receiver.feeds[wanted] = &feed{Name: wanted, Kind: KindPhone, Device: "Phone"}
		receiver.saveKnown()
	}
	_, _ = io.WriteString(w, wanted)
}

// mayBePhone says whether a phone can send under a name: not under the name of another camera, or of a phone that is
// sending from elsewhere.
func (receiver *Receiver) mayBePhone(name, from string) error {
	if !validName.MatchString(name) {
		return errors.New("A name is 1-30 small letters, digits and dashes.")
	}
	receiver.mutex.Lock()
	defer receiver.mutex.Unlock()
	if one := receiver.feeds[name]; one != nil && (one.Kind != KindPhone || one.Live && one.From != from) {
		return errors.New("Another camera is already called " + name + ". Choose another name.")
	}
	return nil
}

// forgetPhone takes a phone off the list when its person stops it: then it is not missing but gone.
func (receiver *Receiver) forgetPhone(name string) {
	receiver.mutex.Lock()
	defer receiver.mutex.Unlock()
	if one := receiver.feeds[name]; one != nil && one.Label == "" {
		_ = os.Remove(receiver.picturePath(name))
		delete(receiver.feeds, name)
		receiver.saveKnown()
	} else if one != nil {
		receiver.dark(one)
	}
}

// start begins a video: the body is the H.264 decoder configuration.
func (phones *Phones) start(w http.ResponseWriter, r *http.Request, name, from string) {
	query := r.URL.Query()
	width, widthErr := strconv.ParseUint(query.Get("width"), 10, 16)
	height, heightErr := strconv.ParseUint(query.Get("height"), 10, 16)
	configuration, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1024))
	id := query.Get("video")
	if err := errors.Join(widthErr, heightErr, err); err != nil || id == "" || len(id) > 64 {
		http.Error(w, "not a video", http.StatusBadRequest)
		return
	}
	video := &phoneVideo{id: id}
	first, err := video.fragments.start(uint16(width), uint16(height), configuration)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	reader, writer := io.Pipe()
	video.writer = writer
	phones.stop(name, "")
	phones.mutex.Lock()
	video.silent = time.AfterFunc(staleAfter, func() { phones.stop(name, id) })
	phones.videos[name] = video
	phones.mutex.Unlock()
	go func() {
		err := phones.receiver.passVideo(name, from, reader)
		_ = reader.CloseWithError(errors.Join(errors.New("the video ended"), err))
		phones.stop(name, id)
	}()
	if _, err := writer.Write(first); err != nil {
		http.Error(w, err.Error(), http.StatusConflict)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// takeFrames takes the next pictures of a video. Each is its time in microseconds (8 bytes), whether it is a whole one
// (1), its length (4) and its data.
func (phones *Phones) takeFrames(w http.ResponseWriter, r *http.Request, name string) {
	phones.mutex.Lock()
	video := phones.videos[name]
	phones.mutex.Unlock()
	if video == nil || video.id != r.URL.Query().Get("video") {
		http.Error(w, "this video ended", http.StatusConflict)
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxFramesBytes))
	if err != nil {
		http.Error(w, "the pictures did not arrive whole", http.StatusBadRequest)
		return
	}
	frames := []frame{}
	for len(body) > 0 {
		if len(body) < 13 || uint64(len(body)-13) < uint64(binary.BigEndian.Uint32(body[9:])) {
			http.Error(w, "not pictures", http.StatusBadRequest)
			return
		}
		end := 13 + int(binary.BigEndian.Uint32(body[9:]))
		frames = append(frames, frame{at: binary.BigEndian.Uint64(body), key: body[8] == 1, data: body[13:end]})
		body = body[end:]
	}
	video.mutex.Lock()
	defer video.mutex.Unlock()
	video.silent.Reset(staleAfter)
	if piece := video.fragments.add(frames); piece != nil {
		if _, err := video.writer.Write(piece); err != nil {
			http.Error(w, "this video ended", http.StatusConflict)
			return
		}
	}
	w.WriteHeader(http.StatusNoContent)
}

// stop ends a phone's video; with an ID only that one.
func (phones *Phones) stop(name, id string) {
	phones.mutex.Lock()
	defer phones.mutex.Unlock()
	if video := phones.videos[name]; video != nil && (id == "" || video.id == id) {
		delete(phones.videos, name)
		video.silent.Stop()
		_ = video.writer.Close()
	}
}
