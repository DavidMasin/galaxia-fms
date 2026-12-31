package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// An OS build of the SystemCore image that this program knows how to fetch, with CTRE's CANivore driver for its
// kernel.
type osBuild struct {
	version  string
	image    string
	canivore string
}

const imageDownloads = "https://github.com/LimelightVision/systemcore-os-public/releases/download/"

// The OS builds this program knows, the usual one first. Each has the same kernel in the image and in the driver:
// 6.12.121-v8-16k (2027.1.1, checked 2026-12-29) and 6.12.112-v8-16k (beta17, checked 2026-12-19). Robot code goes
// with one of them: 2027.1.1 takes what WPILib 2027.1 builds.
var osBuilds = []osBuild{
	{
		version: "2027.1.1",
		image: imageDownloads + "limelightosr-2027.1.1-beta-release-274/" +
			"limelightsystemcorebetacm5-limelightosr-2027.1.1-beta-release.zip",
		canivore: "https://ctre.download/files/systemcore/canivore-usb_1.18_systemcoreos_27.1.ipk",
	},
	{
		version: "2027.0.0-beta17",
		image: imageDownloads + "limelightosr-2027.0.0-beta17-233/" +
			"limelightsystemcorebetacm5-limelightosr-2027.0.0-beta17.zip",
		canivore: "https://ctre.download/files/systemcore/canivore-usb_1.18_systemcoreos_alphabeta_17.ipk",
	},
}

func (b osBuild) String() string {
	return "SystemCore OS " + b.version
}

// chooseBuild finds the OS build to use: the one asked for, else the one an image file's name speaks of, else the
// usual one. The Pi leaves out a driver that is not for its kernel, so a wrong guess costs only the CANivore.
func chooseBuild(version string, image string) (osBuild, error) {
	if version == "" {
		for _, b := range osBuilds {
			if strings.Contains(filepath.Base(image), b.version) {
				return b, nil
			}
		}
		return osBuilds[0], nil
	}
	var known []string
	for _, b := range osBuilds {
		if b.version == version {
			return b, nil
		}
		known = append(known, b.version)
	}
	return osBuild{}, fmt.Errorf("-os is one of: %s", strings.Join(known, ", "))
}

// cacheFolder is where downloads are kept, so that the next card does not fetch them again.
func cacheFolder() (string, error) {
	base, err := os.UserCacheDir()
	if err != nil {
		base = os.TempDir()
	}
	folder := filepath.Join(base, "Galaxia", "sc-setup")
	return folder, os.MkdirAll(folder, 0o755)
}

// fetch returns the file at url from the cache folder, downloading it first when it is not there yet.
func fetch(url string, what string) (string, error) {
	folder, err := cacheFolder()
	if err != nil {
		return "", err
	}
	path := filepath.Join(folder, filepath.Base(url))
	if info, err := os.Stat(path); err == nil && info.Size() > 0 {
		fmt.Printf("%s: already downloaded (%s).\n", what, path)
		return path, nil
	}
	fmt.Printf("Downloading %s ...\n", what)
	client := &http.Client{Timeout: 2 * time.Hour}
	response, err := client.Get(url)
	if err != nil {
		return "", fmt.Errorf("downloading %s: %w", what, err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return "", fmt.Errorf("downloading %s: %s answered %s", what, url, response.Status)
	}
	partial := path + ".part"
	out, err := os.Create(partial)
	if err != nil {
		return "", err
	}
	written, err := io.Copy(out, &progress{reader: response.Body, total: response.ContentLength})
	fmt.Println()
	if closeErr := out.Close(); err == nil {
		err = closeErr
	}
	if err == nil && response.ContentLength > 0 && written != response.ContentLength {
		err = fmt.Errorf("the download stopped after %d of %d bytes", written, response.ContentLength)
	}
	if err != nil {
		os.Remove(partial)
		return "", fmt.Errorf("downloading %s: %w", what, err)
	}
	return path, os.Rename(partial, path)
}

// progress prints how far a long copy has come, in whole percent (or megabytes when the size is unknown).
type progress struct {
	reader io.Reader
	total  int64
	done   int64
	shown  int64
}

func (p *progress) Read(buffer []byte) (int, error) {
	n, err := p.reader.Read(buffer)
	p.done += int64(n)
	if p.total > 0 {
		if percent := p.done * 100 / p.total; percent != p.shown {
			p.shown = percent
			fmt.Printf("\r  %d%% of %d MB", percent, p.total>>20)
		}
	} else if megabytes := p.done >> 20; megabytes/50 != p.shown {
		p.shown = megabytes / 50
		fmt.Printf("\r  %d MB", megabytes)
	}
	return n, err
}

// canivoreDriver takes CTRE's canivore-usb package (an .ipk: an ar archive of control.tar.gz and data.tar.gz) and
// returns its files as a .tar.gz, for the first start to put in place, with the kernel its driver is built for.
func canivoreDriver(ipk []byte) (files []byte, kernel string, err error) {
	if !bytes.HasPrefix(ipk, []byte("!<arch>\n")) {
		return nil, "", errors.New("the CANivore package is not an .ipk file")
	}
	for at := 8; at+60 <= len(ipk); {
		header := ipk[at : at+60]
		name := strings.TrimRight(strings.TrimSpace(string(header[:16])), "/")
		size, err := strconv.Atoi(strings.TrimSpace(string(header[48:58])))
		if err != nil || at+60+size > len(ipk) {
			break
		}
		if name == "data.tar.gz" {
			files = ipk[at+60 : at+60+size]
			break
		}
		at += 60 + size + size%2
	}
	if files == nil {
		return nil, "", errors.New("the CANivore package has no data.tar.gz")
	}
	unpacked, err := gzip.NewReader(bytes.NewReader(files))
	if err != nil {
		return nil, "", fmt.Errorf("the CANivore package does not unpack: %w", err)
	}
	archive := tar.NewReader(unpacked)
	for {
		header, err := archive.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, "", fmt.Errorf("the CANivore package does not unpack: %w", err)
		}
		if filepath.Base(header.Name) != "canivore-usb.ko" {
			continue
		}
		module, err := io.ReadAll(archive)
		if err != nil {
			return nil, "", err
		}
		// The module's information holds "vermagic=6.12.112-v8-16k SMP preempt_rt ...".
		if at := bytes.Index(module, []byte("vermagic=")); at >= 0 {
			rest := module[at+len("vermagic="):]
			if end := bytes.IndexAny(rest, " \x00"); end > 0 {
				kernel = string(rest[:end])
			}
		}
		return files, kernel, nil
	}
	return nil, "", errors.New("the CANivore package has no canivore-usb.ko")
}
