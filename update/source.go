package update

import (
	"archive/zip"
	"bufio"
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Where versions come from. A build for a test can have others (-ldflags "-X ..."); nothing in a setting or in the
// environment changes them, since what they lead to is run as administrator.
var (
	latestUrl      = "https://api.github.com/repos/Galaxia5987/galaxia-fms/releases/latest"
	downloadPrefix = "https://github.com/Galaxia5987/galaxia-fms/releases/download/"
)

// ChecksumsFile is the release's list of checksums, as sha256sum writes it.
const ChecksumsFile = "SHA256SUMS.txt"

const maxPackage = 500 << 20

// PackageName is the name of a version's package among a release's files.
func PackageName(kind Kind, version string) string {
	return fmt.Sprintf("galaxia-%s.v%s.zip", kind, version)
}

// Available is the newest release.
type Available struct {
	Version   string    `json:"version"`
	Notes     string    `json:"notes"`
	Page      string    `json:"page"`
	Published time.Time `json:"published"`
	Size      int64     `json:"size"`
	// Why it cannot be installed from here, if it cannot.
	Problem string `json:"problem,omitempty"`

	packageUrl, checksumsUrl, signatureUrl string

	digest string // SHA-256 of the package as GitHub itself counted it, if it says.
}

var client = &http.Client{
	Transport: &http.Transport{
		Proxy: http.ProxyFromEnvironment, TLSHandshakeTimeout: 15 * time.Second,
		ResponseHeaderTimeout: 30 * time.Second,
	},
	CheckRedirect: func(request *http.Request, via []*http.Request) error {
		if len(via) >= 10 {
			return errors.New("too many redirects")
		}
		if via[0].URL.Scheme == "https" && request.URL.Scheme != "https" {
			return errors.New("the download was sent to a page without encryption")
		}
		return nil
	},
}

func get(ctx context.Context, address string) (*http.Response, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, err
	}
	request.Header.Set("User-Agent", "galaxia-update")
	response, err := client.Do(request)
	if err != nil {
		if ctx.Err() != nil {
			return nil, context.Cause(ctx)
		}
		var failure *url.Error
		if errors.As(err, &failure) {
			err = failure.Err // Without the long address.
		}
		return nil, fmt.Errorf("GitHub cannot be reached from this computer; is it on the internet? (%w)", err)
	}
	if response.StatusCode == http.StatusOK {
		return response, nil
	}
	response.Body.Close()
	switch response.StatusCode {
	case http.StatusForbidden, http.StatusTooManyRequests:
		return nil, errors.New("GitHub takes no more questions from this internet connection for now: " +
			"try again in an hour")
	case http.StatusNotFound:
		return nil, errors.New("there is no release on GitHub yet, or a file of it is missing")
	}
	return nil, fmt.Errorf("GitHub answered %s", response.Status)
}

// Latest asks GitHub for the newest release.
func Latest(ctx context.Context, kind Kind) (*Available, error) {
	ctx, cancel := context.WithTimeout(ctx, 40*time.Second)
	defer cancel()
	response, err := get(ctx, latestUrl)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	var release struct {
		Tag       string    `json:"tag_name"`
		Notes     string    `json:"body"`
		Page      string    `json:"html_url"`
		Published time.Time `json:"published_at"`
		Assets    []struct {
			Name   string `json:"name"`
			Size   int64  `json:"size"`
			Digest string `json:"digest"`
		} `json:"assets"`
	}
	if err = json.NewDecoder(io.LimitReader(response.Body, 8<<20)).Decode(&release); err != nil {
		return nil, errors.New("what answered is not GitHub: this network may want a login in the browser first")
	}
	available := &Available{Version: strings.TrimPrefix(release.Tag, "v"), Notes: release.Notes, Page: release.Page,
		Published: release.Published}
	if !ValidVersion(available.Version) {
		return nil, fmt.Errorf("the newest release on GitHub, %q, has no version number", release.Tag)
	}
	for _, asset := range release.Assets {
		// Not the address in GitHub's answer: after the repository moves, that one has the new owner's name, while the
		// one known here is sent on to it.
		address := downloadPrefix + release.Tag + "/" + asset.Name
		switch asset.Name {
		case PackageName(kind, available.Version):
			available.packageUrl, available.Size = address, asset.Size
			available.digest, _ = strings.CutPrefix(asset.Digest, "sha256:")
		case ChecksumsFile:
			available.checksumsUrl = address
		case SignatureFile:
			available.signatureUrl = address
		}
	}
	switch {
	case available.packageUrl == "" || available.checksumsUrl == "":
		available.Problem = "This release has no package for the Update button."
	case available.signatureUrl == "":
		available.Problem = "It is not signed yet, so it cannot be installed from here."
	case len(SigningKeys()) == 0:
		available.Problem = "This program was built without a signing key, so it cannot tell whether the release is genuine."
	}
	return available, nil
}

// getSmall reads a small file of the release.
func getSmall(ctx context.Context, address string) ([]byte, error) {
	response, err := get(ctx, address)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	return io.ReadAll(io.LimitReader(response.Body, 1<<20))
}

// checksum reads the package's checksum from the release's list, once its signature is found good. GitHub counts one of its own for each file: both
// have to agree where it gives one.
func (available *Available) checksum(ctx context.Context, name string) (string, error) {
	list, err := getSmall(ctx, available.checksumsUrl)
	if err != nil {
		return "", err
	}
	signature, err := getSmall(ctx, available.signatureUrl)
	if err != nil {
		return "", err
	}
	if err = CheckSignature(SigningKeys(), list, signature); err != nil {
		return "", err
	}
	found := ""
	lines := bufio.NewScanner(bytes.NewReader(list))
	for lines.Scan() {
		sum, file, ok := strings.Cut(strings.TrimSpace(lines.Text()), " ")
		if ok && strings.TrimPrefix(strings.TrimSpace(file), "*") == name {
			found = strings.ToLower(sum)
		}
	}
	if raw, err := hex.DecodeString(found); err != nil || len(raw) != 32 {
		return "", fmt.Errorf("the release's list of checksums does not have %s", name)
	}
	if available.digest != "" && !strings.EqualFold(available.digest, found) {
		return "", fmt.Errorf("the release's list and GitHub give different checksums for %s: it is not installed",
			name)
	}
	return found, nil
}

// Fetch downloads the release's package, checks it against its checksum and only then opens and unpacks it beside the
// versions that are there. It returns the version, which nothing uses yet.
func (installation *Installation) Fetch(ctx context.Context, available *Available,
	progress func(done, total int64)) (string, error) {
	if available.Problem != "" {
		return "", errors.New(available.Problem)
	}
	name := PackageName(installation.Kind, available.Version)
	want, err := available.checksum(ctx, name)
	if err != nil {
		return "", err
	}
	folder := filepath.Join(installation.root, versionsFolder)
	if err = os.MkdirAll(folder, 0o755); err != nil {
		return "", err
	}
	file, err := os.CreateTemp(folder, ".download-*.zip")
	if err != nil {
		return "", err
	}
	defer os.Remove(file.Name())
	defer file.Close()
	if err = download(ctx, available.packageUrl, file, progress); err != nil {
		return "", err
	}
	size, err := file.Seek(0, io.SeekEnd)
	if err != nil {
		return "", err
	}
	got, err := hashFile(file.Name())
	if err != nil {
		return "", err
	}
	if got != want {
		return "", errors.New("the download is damaged (its checksum is wrong), so nothing was changed: try again")
	}
	archive, err := zip.NewReader(file, size)
	if err != nil {
		return "", err
	}
	if release, err := ReadPackage(archive); err != nil {
		return "", err
	} else if release.Version != available.Version {
		return "", fmt.Errorf("the package of version %s holds version %s", available.Version, release.Version)
	}
	return installation.Stage(ctx, archive)
}

// stalled is how long a download may bring nothing before it is given up.
var stalled = time.Minute

func download(ctx context.Context, address string, out io.Writer, progress func(done, total int64)) error {
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	timer := time.AfterFunc(stalled, func() { cancel(errors.New("the download has stopped: try again")) })
	defer timer.Stop()
	response, err := get(ctx, address)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	var done int64
	buffer := make([]byte, 256<<10)
	for {
		read, err := response.Body.Read(buffer)
		if read > 0 {
			timer.Reset(stalled)
			if done += int64(read); done > maxPackage {
				return errors.New("the download is too large")
			}
			if _, err := out.Write(buffer[:read]); err != nil {
				return fmt.Errorf("the download could not be saved: %w", err)
			}
			progress(done, response.ContentLength)
		}
		if err == io.EOF {
			return nil
		}
		if err != nil {
			if ctx.Err() != nil {
				return context.Cause(ctx)
			}
			return errors.New("the internet connection was lost during the download: try again")
		}
	}
}
