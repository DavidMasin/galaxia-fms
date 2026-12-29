package update

import (
	"crypto/ed25519"
	_ "embed"
	"encoding/base64"
	"errors"
	"strings"
)

// A release's files are made by GitHub, so whoever gets into the GitHub account can put any program there. What makes
// a release David's is a signature over its list of checksums, made with a key that GitHub never has. The list names
// each package with its version, so an older package cannot be passed off as a newer one.

// SignatureFile is the signature's name among a release's files.
const SignatureFile = ChecksumsFile + ".sig"

// signedText comes before the list in what is signed, so that a signature is good for nothing else.
const signedText = "Galaxia release checksums, version 1\n"

//go:embed signing_keys.txt
var signingKeysFile string

// testKey is another key, for a test build only (-ldflags "-X ...").
var testKey string

// SigningKeys are the public keys this program accepts.
func SigningKeys() []ed25519.PublicKey {
	var keys []ed25519.PublicKey
	for line := range strings.Lines(signingKeysFile + "\n" + testKey) {
		if key, err := base64.StdEncoding.DecodeString(strings.TrimSpace(line)); err == nil &&
			len(key) == ed25519.PublicKeySize {
			keys = append(keys, key)
		}
	}
	return keys
}

// Sign makes the signature file for a list of checksums.
func Sign(key ed25519.PrivateKey, checksums []byte) []byte {
	signature := ed25519.Sign(key, append([]byte(signedText), checksums...))
	return []byte(base64.StdEncoding.EncodeToString(signature) + "\n")
}

// CheckSignature refuses a list of checksums that none of the keys signed.
func CheckSignature(keys []ed25519.PublicKey, checksums, signature []byte) error {
	raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(signature)))
	if err == nil && len(raw) == ed25519.SignatureSize {
		signed := append([]byte(signedText), checksums...)
		for _, key := range keys {
			if ed25519.Verify(key, signed, raw) {
				return nil
			}
		}
	}
	return errors.New("this release is not signed with Galaxia's own key, so it is not installed: somebody else may " +
		"have made or changed it")
}
