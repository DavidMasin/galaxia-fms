package push

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"io"
	"math/big"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const phone = "00fc13adff785122b4ad28809a3420982341241421348097878e577c991de8f0"

func testKey(t *testing.T) (*ecdsa.PrivateKey, string) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	data, err := x509.MarshalPKCS8PrivateKey(key)
	require.NoError(t, err)
	return key, string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: data}))
}

// pretendApple answers as Apple's service, over HTTP/2 as there.
func pretendApple(t *testing.T, sender *Sender, answer http.HandlerFunc) {
	server := httptest.NewUnstartedServer(answer)
	server.EnableHTTP2 = true
	server.StartTLS()
	t.Cleanup(server.Close)
	sender.address, sender.client = server.URL, server.Client()
}

func TestAppleGetsTheLineAndNothingElse(t *testing.T) {
	key, text := testKey(t)
	sender := New(filepath.Join(t.TempDir(), "phones.json"))
	asked := 0
	var signature string
	pretendApple(t, sender, func(w http.ResponseWriter, r *http.Request) {
		asked++
		body, _ := io.ReadAll(r.Body)
		assert.Equal(t, `{"aps":{"alert":"Something at the field needs you","sound":"default"}}`, string(body))
		assert.Equal(t, "/3/device/"+phone, r.URL.String())
		assert.Equal(t, 2, r.ProtoMajor)
		var names []string
		for name := range r.Header {
			names = append(names, name)
		}
		assert.ElementsMatch(t, []string{"Authorization", "Apns-Topic", "Apns-Push-Type", "Apns-Priority", "Apns-Expiration",
			"Content-Length", "User-Agent", "Accept-Encoding"}, names)
		assert.Equal(t, "com.frcbom.galaxiafms", r.Header.Get("Apns-Topic"))
		signature = strings.TrimPrefix(r.Header.Get("Authorization"), "bearer ")
	})
	assert.ErrorIs(t, sender.Send(context.Background(), phone), ErrNoKey)
	assert.Zero(t, asked)

	require.NoError(t, sender.SetKey(text, " abc123defg", "DEF123GHIJ"))
	require.NoError(t, sender.Send(context.Background(), phone))
	first := signature
	parts := strings.Split(first, ".")
	require.Len(t, parts, 3)
	hash := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	signed, err := base64.RawURLEncoding.DecodeString(parts[2])
	require.NoError(t, err)
	require.Len(t, signed, 64)
	assert.True(t, ecdsa.Verify(&key.PublicKey, hash[:], new(big.Int).SetBytes(signed[:32]), new(big.Int).SetBytes(signed[32:])))
	head, _ := base64.RawURLEncoding.DecodeString(parts[0])
	assert.JSONEq(t, `{"alg":"ES256","kid":"ABC123DEFG"}`, string(head))
	assert.False(t, sender.State().SentAt.IsZero())

	// The same signature for a while, and then a new one.
	require.NoError(t, sender.Send(context.Background(), phone))
	assert.Equal(t, first, signature)
	sender.now = func() time.Time { return time.Now().Add(signatureFor) }
	require.NoError(t, sender.Send(context.Background(), phone))
	assert.NotEqual(t, first, signature)

	require.NoError(t, sender.RemoveKey())
	assert.ErrorIs(t, sender.Send(context.Background(), phone), ErrNoKey)
	assert.Equal(t, 3, asked)
}

func TestWhatAppleSaysIsSaidInWords(t *testing.T) {
	_, text := testKey(t)
	for _, test := range []struct {
		status int
		reason string
		gone   bool
		words  string
	}{
		{410, "Unregistered", true, ""},
		{400, "BadDeviceToken", true, ""},
		{403, "InvalidProviderToken", false, "check the Key ID"},
		{403, "BadEnvironmentKeyIdInToken", false, "Production"},
		{403, "ExpiredProviderToken", false, "clock"},
		{503, "<b>x</b>", false, "503, no reason given"},
	} {
		sender := New(filepath.Join(t.TempDir(), "phones.json"))
		pretendApple(t, sender, func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(test.status)
			_ = json.NewEncoder(w).Encode(map[string]string{"reason": test.reason})
		})
		require.NoError(t, sender.SetKey(text, "ABC123DEFG", "DEF123GHIJ"))
		err := sender.Send(context.Background(), phone)
		if test.gone {
			assert.ErrorIs(t, err, ErrGone)
			assert.Empty(t, sender.State().Problem)
		} else {
			assert.ErrorContains(t, err, test.words)
			assert.Equal(t, err.Error(), sender.State().Problem)
		}
	}
	sender := New(filepath.Join(t.TempDir(), "phones.json"))
	require.NoError(t, sender.SetKey(text, "ABC123DEFG", "DEF123GHIJ"))
	sender.address = "https://127.0.0.1:1"
	err := sender.Send(context.Background(), phone)
	assert.ErrorContains(t, err, "no internet")
	assert.NotContains(t, err.Error(), phone)
	assert.ErrorIs(t, sender.Send(context.Background(), "../../x"), ErrGone)
}

func TestTheSetUpIsKept(t *testing.T) {
	_, text := testKey(t)
	path := filepath.Join(t.TempDir(), "phones.json")
	sender := New(path)
	assert.Error(t, sender.SetKey("no key", "ABC123DEFG", "DEF123GHIJ"))
	assert.Error(t, sender.SetKey(text, "ABC", "DEF123GHIJ"))
	assert.Error(t, sender.SetKey(text, "ABC123DEFG", `"},{"x":"`))
	assert.False(t, sender.State().HasKey)
	require.NoError(t, sender.SetKey(text, "ABC123DEFG", "DEF123GHIJ"))
	require.NoError(t, sender.SetWifi([]string{" Galaxia-field ", "", "Galaxia-field"}))
	assert.Error(t, sender.SetWifi([]string{strings.Repeat("x", 33)}))

	state := New(path).State()
	assert.Equal(t, State{Wifi: []string{"Galaxia-field"}, HasKey: true, KeyId: "ABC123DEFG", TeamId: "DEF123GHIJ"}, state)
	require.NoError(t, New(path).RemoveKey())
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.NotContains(t, string(data), "PRIVATE")
	assert.Contains(t, string(data), "Galaxia-field")
}
