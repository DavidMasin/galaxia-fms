package storage

import (
	"encoding/json"
	"errors"
	"fmt"
	"github.com/DavidMasin/galaxia-fms/secrets"
	"hash/fnv"
	"os"
	"path/filepath"
	"strings"
)

// ErrNoCredentials means that nobody has entered this storage's key on this computer.
var ErrNoCredentials = errors.New("the storage's key has not been entered on this computer")

// Credentials open an S3 storage. They print as "hidden" and are left out of JSON, so that neither a log line nor a
// page shows them by accident.
type Credentials struct {
	AccessKeyID     string `json:"-"`
	SecretAccessKey string `json:"-"`
}

func (credentials Credentials) String() string   { return "hidden" }
func (credentials Credentials) GoString() string { return "hidden" }

type savedCredentials struct {
	AccessKeyID     string `json:"access_key_id"`
	SecretAccessKey string `json:"secret_access_key"`
}

// credentialsPath gives each bucket its own file: a pretend storage on the same computer must not replace the real key.
func credentialsPath(endpoint, bucket string) (string, error) {
	folder, err := secrets.Folder()
	if err != nil {
		return "", err
	}
	hash := fnv.New64a()
	_, _ = hash.Write([]byte(strings.ToLower(strings.TrimRight(strings.TrimSpace(endpoint), "/")) + "|" + bucket))
	return filepath.Join(folder, fmt.Sprintf("storage-%016x.json", hash.Sum64())), nil
}

// SaveCredentials keeps a bucket's key in the user's private folder.
func SaveCredentials(endpoint, bucket string, credentials Credentials) error {
	saved := savedCredentials{strings.TrimSpace(credentials.AccessKeyID), strings.TrimSpace(credentials.SecretAccessKey)}
	if saved.AccessKeyID == "" || saved.SecretAccessKey == "" {
		return ErrNoCredentials
	}
	path, err := credentialsPath(endpoint, bucket)
	if err != nil {
		return err
	}
	data, err := json.Marshal(saved)
	if err != nil {
		return err
	}
	return secrets.Write(path, data)
}

// LoadCredentials reads a bucket's key, or returns ErrNoCredentials.
func LoadCredentials(endpoint, bucket string) (Credentials, error) {
	path, err := credentialsPath(endpoint, bucket)
	if err != nil {
		return Credentials{}, err
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return Credentials{}, ErrNoCredentials
	}
	if err != nil {
		return Credentials{}, err
	}
	var saved savedCredentials
	// The error of a broken file could quote it.
	if json.Unmarshal(data, &saved) != nil || saved.AccessKeyID == "" || saved.SecretAccessKey == "" {
		return Credentials{}, ErrNoCredentials
	}
	return Credentials(saved), nil
}

// ForgetCredentials deletes a bucket's key from this computer.
func ForgetCredentials(endpoint, bucket string) error {
	path, err := credentialsPath(endpoint, bucket)
	if err != nil {
		return err
	}
	if err = os.Remove(path); errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}
