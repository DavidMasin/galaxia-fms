package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"golang.org/x/crypto/argon2"
	"golang.org/x/crypto/chacha20poly1305"
	"os"
	"path/filepath"
)

// keyFile is the signing key on disk. The private half is encrypted with the password.
type keyFile struct {
	About  string `json:"about"`
	Public []byte `json:"public"`
	Salt   []byte `json:"salt"`
	Sealed []byte `json:"sealed"`
}

const aboutKey = "Galaxia's signing key. Keep it, and a copy on a thumb drive. Never put it on GitHub or send it to anyone."

// lock turns a password into a cipher, slowly, so that a stolen key file cannot be opened by trying passwords fast.
func lock(password string, salt []byte) []byte {
	return argon2.IDKey([]byte(password), salt, 4, 256<<10, 4, chacha20poly1305.KeySize)
}

// makeKey writes a new key. It never replaces one.
func makeKey(path, password string) (ed25519.PublicKey, error) {
	public, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}
	key := keyFile{About: aboutKey, Public: public, Salt: make([]byte, 16)}
	_, _ = rand.Read(key.Salt)
	cipher, err := chacha20poly1305.NewX(lock(password, key.Salt))
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, cipher.NonceSize())
	_, _ = rand.Read(nonce)
	key.Sealed = cipher.Seal(nonce, nonce, private.Seed(), public)
	data, err := json.MarshalIndent(key, "", "  ")
	if err != nil {
		return nil, err
	}
	if err = os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return nil, err
	}
	_, err = file.Write(append(data, '\n'))
	if err = errors.Join(err, file.Sync(), file.Close()); err != nil {
		_ = os.Remove(path)
		return nil, err
	}
	return public, nil
}

func readKey(path string) (*keyFile, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var key keyFile
	if json.Unmarshal(data, &key) != nil || len(key.Public) != ed25519.PublicKeySize || len(key.Salt) == 0 {
		return nil, fmt.Errorf("%s is not a signing key", path)
	}
	return &key, nil
}

func (key *keyFile) open(password string) (ed25519.PrivateKey, error) {
	cipher, err := chacha20poly1305.NewX(lock(password, key.Salt))
	if err != nil {
		return nil, err
	}
	if len(key.Sealed) < cipher.NonceSize() {
		return nil, errors.New("the key file is damaged: use your copy of it")
	}
	seed, err := cipher.Open(nil, key.Sealed[:cipher.NonceSize()], key.Sealed[cipher.NonceSize():], key.Public)
	if err != nil || len(seed) != ed25519.SeedSize {
		return nil, errors.New("the password is wrong")
	}
	return ed25519.NewKeyFromSeed(seed), nil
}

func publicText(public []byte) string { return base64.StdEncoding.EncodeToString(public) }
