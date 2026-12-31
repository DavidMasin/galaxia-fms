package main

import (
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/DavidMasin/galaxia-fms/update"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
	"unicode"
)

const repository = "Galaxia5987/galaxia-fms"

// builder is who puts up the files that the release workflow made. Files put there by hand have a person's name.
const builder = "github-actions[bot]"

var (
	apiUrl = "https://api.github.com/repos/" + repository
	client = &http.Client{Timeout: time.Minute}
)

type release struct {
	Tag       string    `json:"tag_name"`
	Page      string    `json:"html_url"`
	Published time.Time `json:"published_at"`
	Assets    []struct {
		Name     string `json:"name"`
		Url      string `json:"browser_download_url"`
		Digest   string `json:"digest"`
		Uploader struct {
			Login string `json:"login"`
		} `json:"uploader"`
	} `json:"assets"`

	checksums []byte
	made      commit
}

// commit is the state of the code that a release was made from.
type commit struct {
	Sha    string `json:"sha"`
	Page   string `json:"html_url"`
	Commit struct {
		Message   string `json:"message"`
		Committer struct {
			Name string    `json:"name"`
			Date time.Time `json:"date"`
		} `json:"committer"`
	} `json:"commit"`
}

func (made commit) title() string {
	title, _, _ := strings.Cut(made.Commit.Message, "\n")
	return printable(title)
}

// printable keeps text from GitHub from moving the cursor or colouring over what this program says.
func printable(text string) string {
	return strings.Map(func(letter rune) rune {
		if !unicode.IsPrint(letter) {
			return -1
		}
		return letter
	}, text)
}

func get(address string) ([]byte, error) {
	request, err := http.NewRequest(http.MethodGet, address, nil)
	if err != nil {
		return nil, err
	}
	request.Header.Set("User-Agent", "galaxia-sign")
	response, err := client.Do(request)
	if err != nil {
		return nil, fmt.Errorf("GitHub cannot be reached: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode == http.StatusNotFound {
		return nil, errors.New("GitHub has no such release")
	}
	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GitHub answered %s", response.Status)
	}
	return io.ReadAll(io.LimitReader(response.Body, 8<<20))
}

// findRelease reads a release, the newest one if no tag is given, and refuses one that was changed by hand after the
// workflow made it.
func findRelease(tag string) (*release, error) {
	address := apiUrl + "/releases/latest"
	if tag != "" {
		address = apiUrl + "/releases/tags/" + url.PathEscape(tag)
	}
	data, err := get(address)
	if err != nil {
		return nil, err
	}
	var found release
	if err = json.Unmarshal(data, &found); err != nil {
		return nil, errors.New("what answered is not GitHub")
	}
	digests := map[string]string{}
	for _, asset := range found.Assets {
		if asset.Name == update.SignatureFile {
			return nil, fmt.Errorf("%s has a signature already. If it is not a good one, delete %s from the release "+
				"first", found.Tag, asset.Name)
		}
		if asset.Uploader.Login != builder {
			return nil, fmt.Errorf("%s was put into %s by %s, not by the release workflow, so it is not signed. If "+
				"that was not you, somebody is in your GitHub account", asset.Name, found.Tag, asset.Uploader.Login)
		}
		digests[asset.Name], _ = strings.CutPrefix(asset.Digest, "sha256:")
		if asset.Name == update.ChecksumsFile {
			if found.checksums, err = get(asset.Url); err != nil {
				return nil, err
			}
		}
	}
	if found.checksums == nil {
		return nil, fmt.Errorf("%s has no %s, so it was not made by the new release workflow", found.Tag,
			update.ChecksumsFile)
	}
	listed := map[string]bool{}
	for line := range strings.Lines(string(found.checksums)) {
		sum, name, ok := strings.Cut(strings.TrimSpace(line), " ")
		name = strings.TrimPrefix(strings.TrimSpace(name), "*")
		if raw, err := hex.DecodeString(sum); !ok || err != nil || len(raw) != 32 {
			return nil, fmt.Errorf("%s of %s does not read", update.ChecksumsFile, found.Tag)
		}
		if digests[name] != sum {
			return nil, fmt.Errorf("%s in %s is not the file that the list of checksums names", name, found.Tag)
		}
		listed[name] = true
	}
	version := strings.TrimPrefix(found.Tag, "v")
	for _, kind := range []update.Kind{update.FieldPc, update.DriverStationPc} {
		if name := update.PackageName(kind, version); !listed[name] {
			return nil, fmt.Errorf("%s has no %s", found.Tag, name)
		}
	}
	if data, err = get(apiUrl + "/commits/" + url.PathEscape(found.Tag)); err != nil {
		return nil, fmt.Errorf("what %s was made from cannot be read: %w", found.Tag, err)
	}
	if json.Unmarshal(data, &found.made) != nil || len(found.made.Sha) < 12 {
		return nil, fmt.Errorf("GitHub does not say what %s was made from", found.Tag)
	}
	return &found, nil
}
