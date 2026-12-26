// HTTPS with the field's own certificate, on the same port as plain HTTP. No authority can vouch for a computer on a
// practice field's own network, so the app is told which certificate to expect by the code it scans, and accepts no
// other. Field devices, displays and scripts go on with plain HTTP.

package web

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"fmt"
	"github.com/DavidMasin/galaxia-fms/network"
	"io/fs"
	"log"
	"math/big"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
)

const (
	// FieldCertificateFile holds the field's certificate and its private key. It is not in the database because backups of
	// that are passed around.
	FieldCertificateFile = "field-certificate.pem"
	// How long a new connection may take to say its first byte, by which HTTPS is told from HTTP.
	firstByteTimeout = 10 * time.Second
	// The first byte of a TLS connection: a handshake record. No HTTP request starts with it.
	tlsHandshakeByte = 0x16
)

// certificatePath is where the certificate is kept: beside the database, where only the user who runs Galaxia may read
// it. Windows has no such permission for one file and Galaxia's folder there may be shared on the network, so there it is
// in privateFolder, the user's own application data, named after the field as a computer may run several.
func (web *Web) certificatePath(windows bool, privateFolder string) (string, error) {
	beside := filepath.Join(filepath.Dir(web.arena.Database.Path), FieldCertificateFile)
	if !windows {
		return beside, nil
	}
	if privateFolder == "" {
		log.Printf("Windows names no folder for application data, so the field's private key is in %s: do not share that "+
			"folder.", beside)
		return beside, nil
	}
	info, err := web.arena.Database.GetFieldInfo()
	if err != nil {
		return "", err
	}
	folder := filepath.Join(privateFolder, "Galaxia", "private")
	return filepath.Join(folder, "https-"+filepath.Base(info.FieldId)+".key"), os.MkdirAll(folder, 0o700)
}

// loadCertificate reads the field's certificate, making it the first time. It stays the same from then on: phones that
// know it would refuse another one.
func (web *Web) loadCertificate() error {
	path, err := web.certificatePath(runtime.GOOS == "windows", os.Getenv("LOCALAPPDATA"))
	if err != nil {
		return err
	}
	data, err := os.ReadFile(path)
	if err == nil {
		certificate, err := tls.X509KeyPair(data, data)
		if err == nil {
			web.certificate = &certificate
			return nil
		}
		// Kept rather than overwritten, as every phone has to scan the field's code again without it.
		log.Printf("Cannot use %s, so the field gets a new certificate: %v", path, err)
		if err = os.Rename(path, path+".broken"); err != nil {
			return err
		}
	} else if !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if data, err = newCertificate(); err != nil {
		return err
	}
	certificate, err := tls.X509KeyPair(data, data)
	if err != nil {
		return err
	}
	// Written whole under another name first, so that a computer switched off now does not leave half a file.
	if err = os.WriteFile(path+".new", data, 0o600); err != nil {
		return err
	}
	if err = os.Rename(path+".new", path); err != nil {
		return err
	}
	web.certificate = &certificate
	return nil
}

// newCertificate makes a certificate that vouches for itself, and its key, as PEM.
func newCertificate() ([]byte, error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, err
	}
	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 120))
	if err != nil {
		return nil, err
	}
	template := x509.Certificate{
		SerialNumber: serial, Subject: pkix.Name{CommonName: "Galaxia field"},
		// The clock of a computer without internet may be years off, on either side.
		NotBefore: time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC),
		NotAfter:  time.Date(2049, 12, 31, 0, 0, 0, 0, time.UTC),
		KeyUsage:  x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
		DNSNames:              []string{FieldHostname + ".local", "localhost"},
		IPAddresses:           []net.IP{net.ParseIP(network.DefaultServerIpAddress), net.IPv4(127, 0, 0, 1)},
	}
	der, err := x509.CreateCertificate(rand.Reader, &template, &template, &key.PublicKey, key)
	if err != nil {
		return nil, err
	}
	keyDer, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		return nil, err
	}
	var data bytes.Buffer
	if err = pem.Encode(&data, &pem.Block{Type: "CERTIFICATE", Bytes: der}); err != nil {
		return nil, err
	}
	err = pem.Encode(&data, &pem.Block{Type: "PRIVATE KEY", Bytes: keyDer})
	return data.Bytes(), err
}

// certificateHash is what the app knows the field's certificate by, or "" without one.
func (web *Web) certificateHash() string {
	if web.certificate == nil {
		return ""
	}
	hash := sha256.Sum256(web.certificate.Certificate[0])
	return base64.RawURLEncoding.EncodeToString(hash[:])
}

// certificateWords is the start of the certificate's hash as people compare it with the app's screen: "1A2B 3C4D ...".
func (web *Web) certificateWords() string {
	if web.certificate == nil {
		return ""
	}
	hash := sha256.Sum256(web.certificate.Certificate[0])
	digits := strings.ToUpper(hex.EncodeToString(hash[:8]))
	return fmt.Sprintf("%s %s %s %s", digits[:4], digits[4:8], digits[8:12], digits[12:])
}

// serve answers HTTP on the listener, and HTTPS too if the field has a certificate, until the listener fails.
func (web *Web) serve(listener net.Listener, handler http.Handler) error {
	newServer := func() *http.Server {
		// A client that sends its request's headers slowly, or never, does not hold a connection for good.
		return &http.Server{Handler: handler, ReadHeaderTimeout: 10 * time.Second}
	}
	if web.certificate == nil {
		return newServer().Serve(listener)
	}
	plain, secure := splitListener(listener)
	secureServer := newServer()
	secureServer.TLSConfig = &tls.Config{
		Certificates: []tls.Certificate{*web.certificate},
		MinVersion:   tls.VersionTLS12,
		// Not HTTP/2, which has no websockets here.
		NextProtos: []string{"http/1.1"},
	}
	secureServer.ErrorLog = log.New(handshakeSilencer{}, "", 0)
	secureServer.TLSNextProto = map[string]func(*http.Server, *tls.Conn, http.Handler){}
	failed := make(chan error, 2)
	go func() { failed <- secureServer.ServeTLS(secure, "", "") }()
	go func() { failed <- newServer().Serve(plain) }()
	return <-failed
}

// handshakeSilencer passes the HTTPS server's messages on to the log, but for the connections that ended before they were
// secure: a phone asking for the certificate does that, and so does each browser before somebody accepts it.
type handshakeSilencer struct{}

func (handshakeSilencer) Write(message []byte) (int, error) {
	if !bytes.Contains(message, []byte("TLS handshake error")) {
		log.Print(string(message))
	}
	return len(message), nil
}

// splitListener shares a listener's connections out between HTTP and HTTPS by their first byte.
func splitListener(listener net.Listener) (plain, secure *sharedListener) {
	ended := make(chan struct{})
	var once sync.Once
	var failure error
	end := func(err error) {
		once.Do(func() {
			failure = err
			close(ended)
			_ = listener.Close()
		})
	}
	share := func() *sharedListener {
		return &sharedListener{
			address: listener.Addr(), connections: make(chan net.Conn), ended: ended,
			failure: func() error { return failure }, end: end,
		}
	}
	plain, secure = share(), share()
	go func() {
		wait := 5 * time.Millisecond
		for {
			connection, err := listener.Accept()
			if err != nil {
				// Too many open files, for one, passes; net/http's server goes on after such an error too.
				var netErr net.Error
				if errors.As(err, &netErr) && netErr.Temporary() {
					time.Sleep(wait)
					wait = min(2*wait, time.Second)
					continue
				}
				end(err)
				return
			}
			wait = 5 * time.Millisecond
			// Each on its own, as one that says nothing must not keep the others waiting.
			go sortConnection(connection, plain, secure)
		}
	}()
	return plain, secure
}

func sortConnection(connection net.Conn, plain, secure *sharedListener) {
	first := make([]byte, 1)
	_ = connection.SetReadDeadline(time.Now().Add(firstByteTimeout))
	if _, err := connection.Read(first); err != nil {
		_ = connection.Close()
		return
	}
	_ = connection.SetReadDeadline(time.Time{})
	to := plain
	if first[0] == tlsHandshakeByte {
		to = secure
	}
	select {
	case to.connections <- &startedConn{Conn: connection, first: first}:
	case <-to.ended:
		_ = connection.Close()
	}
}

// sharedListener is one side of a split listener.
type sharedListener struct {
	address     net.Addr
	connections chan net.Conn
	ended       chan struct{}
	failure     func() error // Why it ended; only read after that.
	end         func(error)
}

func (listener *sharedListener) Accept() (net.Conn, error) {
	select {
	case connection := <-listener.connections:
		return connection, nil
	case <-listener.ended:
		return nil, listener.failure()
	}
}

func (listener *sharedListener) Close() error {
	listener.end(net.ErrClosed)
	return nil
}

func (listener *sharedListener) Addr() net.Addr { return listener.address }

// startedConn is a connection whose first byte has been read already.
type startedConn struct {
	net.Conn
	first []byte
}

func (connection *startedConn) Read(data []byte) (int, error) {
	if len(connection.first) > 0 && len(data) > 0 {
		n := copy(data, connection.first)
		connection.first = connection.first[n:]
		return n, nil
	}
	return connection.Conn.Read(data)
}

// secureLoginAddress is the login page's address over HTTPS, or "" if the request already uses it, comes from this
// computer, whose traffic nobody else sees, or there is no certificate.
func (web *Web) secureLoginAddress(r *http.Request) string {
	if web.certificate == nil || r.TLS != nil || isLoopback(clientAddress(r)) || r.Host == "" {
		return ""
	}
	return "https://" + r.Host + r.URL.RequestURI()
}
