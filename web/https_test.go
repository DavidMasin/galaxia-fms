package web

import (
	"crypto/sha256"
	"crypto/tls"
	"encoding/base64"
	"fmt"
	"github.com/DavidMasin/galaxia-fms/secrets"
	"github.com/gorilla/websocket"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// serveForTest starts the server with HTTPS and returns its host:port.
func serveForTest(t *testing.T, web *Web) string {
	require.Nil(t, web.loadCertificate())
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.Nil(t, err)
	t.Cleanup(func() { _ = listener.Close() })
	go func() { _ = web.serve(listener, web.newHandler()) }()
	return listener.Addr().String()
}

// pinnedConfig trusts the certificate with the hash and no other, as the app does.
func pinnedConfig(hash string) *tls.Config {
	return &tls.Config{
		InsecureSkipVerify: true,
		VerifyConnection: func(state tls.ConnectionState) error {
			got := sha256.Sum256(state.PeerCertificates[0].Raw)
			if base64.RawURLEncoding.EncodeToString(got[:]) != hash {
				return fmt.Errorf("another certificate")
			}
			return nil
		},
	}
}

func TestHttpsAndHttpOnOnePort(t *testing.T) {
	web := setupTestWeb(t)
	host := serveForTest(t, web)
	hash := web.certificateHash()
	transport := &http.Transport{TLSClientConfig: pinnedConfig(hash), ForceAttemptHTTP2: true}
	defer transport.CloseIdleConnections()
	client := &http.Client{Transport: transport, Timeout: 10 * time.Second}

	// A connection that says nothing holds nobody up.
	silent, err := net.Dial("tcp", host)
	require.Nil(t, err)
	defer silent.Close()

	for _, scheme := range []string{"http", "https"} {
		response, err := client.Get(scheme + "://" + host + "/api/v1/field")
		require.Nil(t, err, scheme)
		body, err := io.ReadAll(response.Body)
		_ = response.Body.Close()
		require.Nil(t, err)
		assert.Equal(t, 200, response.StatusCode)
		assert.Equal(t, 1, response.ProtoMajor)
		assert.Contains(t, string(body), web.fieldInfo().FieldId)
	}
	for _, scheme := range []string{"ws", "wss"} {
		dialer := websocket.Dialer{TLSClientConfig: pinnedConfig(hash), HandshakeTimeout: 10 * time.Second}
		connection, _, err := dialer.Dial(scheme+"://"+host+"/api/arena/websocket", nil)
		require.Nil(t, err, scheme)
		_ = connection.SetReadDeadline(time.Now().Add(10 * time.Second))
		_, message, err := connection.ReadMessage()
		require.Nil(t, err, scheme)
		assert.Contains(t, string(message), `"type"`)
		_ = connection.Close()
	}

	other := &http.Client{Transport: &http.Transport{TLSClientConfig: pinnedConfig("another")}}
	_, err = other.Get("https://" + host + "/api/v1/field")
	assert.ErrorContains(t, err, "another certificate")
}

func TestServeEndsWithItsListener(t *testing.T) {
	web := setupTestWeb(t)
	require.Nil(t, web.loadCertificate())
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.Nil(t, err)
	ended := make(chan error, 1)
	go func() { ended <- web.serve(listener, http.NotFoundHandler()) }()
	_ = listener.Close()
	select {
	case err = <-ended:
		assert.ErrorIs(t, err, net.ErrClosed)
	case <-time.After(10 * time.Second):
		t.Fatal("the server goes on without its listener")
	}
}

func TestCertificateStaysTheSame(t *testing.T) {
	web := setupTestWeb(t)
	assert.Empty(t, web.certificateHash())
	link := func() string {
		r, err := http.NewRequest("GET", "/setup/users", nil)
		require.Nil(t, err)
		return web.joinLink(r, "code", "K7QM4TXB")
	}
	assert.NotContains(t, link(), "cert=")
	require.Nil(t, web.loadCertificate())
	hash := web.certificateHash()
	assert.Regexp(t, `^[A-Za-z0-9_-]{43}$`, hash)
	assert.Regexp(t, `^([0-9A-F]{4} ){3}[0-9A-F]{4}$`, web.certificateWords())
	require.Nil(t, web.loadCertificate())
	assert.Equal(t, hash, web.certificateHash())

	assert.True(t, strings.HasPrefix(link(), "galaxia://join?cert="+hash+"&code=K7QM4TXB&"), link())

	// A file that cannot be read is put aside, not lost.
	path, err := web.certificatePath()
	require.Nil(t, err)
	require.Nil(t, os.WriteFile(path, []byte("half a file"), 0o600))
	require.Nil(t, web.loadCertificate())
	assert.NotEqual(t, hash, web.certificateHash())
	kept, err := os.ReadFile(path + ".broken")
	require.Nil(t, err)
	assert.Equal(t, "half a file", string(kept))
}

func TestCertificateIsKeptWithTheSecrets(t *testing.T) {
	web := setupTestWeb(t)
	base := secrets.Base
	defer func() { secrets.Base = base }()
	secrets.Base = t.TempDir()
	path, err := web.certificatePath()
	require.Nil(t, err)
	assert.Equal(t, filepath.Join(secrets.Base, "private", "https-"+web.fieldInfo().FieldId+".key"), path)

	// Without such a folder there still is HTTPS.
	secrets.Base = filepath.Join(secrets.Base, "file")
	require.Nil(t, os.WriteFile(secrets.Base, nil, 0o600))
	path, err = web.certificatePath()
	require.Nil(t, err)
	assert.Equal(t, filepath.Join(filepath.Dir(web.arena.Database.Path), FieldCertificateFile), path)
}

func TestLoginOverHttpsHasACookieOfItsOwn(t *testing.T) {
	web := setupTestWeb(t)
	web.arena.EventSettings.AdminPassword = "correct horse"
	host := serveForTest(t, web)
	client := &http.Client{
		Transport:     &http.Transport{TLSClientConfig: pinnedConfig(web.certificateHash())},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	login := func(scheme string) *http.Cookie {
		response, err := client.PostForm(
			scheme+"://"+host+"/login", url.Values{"username": {"admin"}, "password": {"correct horse"}},
		)
		require.Nil(t, err)
		_ = response.Body.Close()
		require.Equal(t, 303, response.StatusCode)
		require.Len(t, response.Cookies(), 1)
		return response.Cookies()[0]
	}
	status := func(method, address string, cookie *http.Cookie) (int, []*http.Cookie) {
		request, err := http.NewRequest(method, address, nil)
		require.Nil(t, err)
		request.AddCookie(&http.Cookie{Name: cookie.Name, Value: cookie.Value})
		response, err := client.Do(request)
		require.Nil(t, err)
		_ = response.Body.Close()
		return response.StatusCode, response.Cookies()
	}
	plain, secure := login("http"), login("https")
	assert.Equal(t, sessionTokenCookie, plain.Name)
	assert.False(t, plain.Secure)
	assert.Equal(t, secureSessionTokenCookie, secure.Name)
	assert.True(t, secure.Secure)

	code, _ := status("GET", "https://"+host+"/setup/settings", secure)
	assert.Equal(t, 200, code)
	// Over HTTP it counts for nothing, whoever sends it.
	code, _ = status("GET", "http://"+host+"/setup/settings", secure)
	assert.Equal(t, 307, code)
	_, cleared := status("POST", "https://"+host+"/logout", secure)
	assert.Len(t, cleared, 2)
	code, _ = status("GET", "https://"+host+"/setup/settings", secure)
	assert.Equal(t, 307, code)
}

func TestLoginPageOffersHttps(t *testing.T) {
	web := setupTestWeb(t)
	require.Nil(t, web.loadCertificate())
	request := func(address string) *http.Request {
		r, err := http.NewRequest("GET", "/login?redirect=/match_play", nil)
		require.Nil(t, err)
		r.Host, r.RemoteAddr = "10.0.100.5:8080", address
		return r
	}
	far := request("10.0.100.40:5000")
	assert.Equal(t, "https://10.0.100.5:8080/login?redirect=/match_play", web.secureLoginAddress(far))
	far.TLS = &tls.ConnectionState{}
	assert.Empty(t, web.secureLoginAddress(far))
	assert.Empty(t, web.secureLoginAddress(request("127.0.0.1:5000")))
	assert.False(t, strings.Contains(web.getHttpResponse("/login").Body.String(), "https://10."))
}
