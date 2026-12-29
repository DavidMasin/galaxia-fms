// A client for the API that runs on Vivid-Hosting radios (github.com/patfair/frc-radio-api): the access point
// firmware answers it at 10.0.100.2, the ordinary radio firmware at its management address 192.168.69.1, both on
// port 80. Both accept a firmware upload at /firmware, which is how the field app moves the radio between modes.

package fieldctl

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// RadioStatus is what either firmware reports at /status; fields one firmware lacks stay empty.
type RadioStatus struct {
	Version string `json:"version"`
	Status  string `json:"status"`
	// The access point firmware.
	Channel         int                        `json:"channel"`
	StationStatuses map[string]*RadioLinkState `json:"stationStatuses"`
	// The ordinary radio firmware: TEAM_ROBOT_RADIO or TEAM_ACCESS_POINT.
	Mode           string          `json:"mode"`
	TeamNumber     int             `json:"teamNumber"`
	NetworkStatus6 *RadioLinkState `json:"networkStatus6"`
}

// Firmware versions differ in sending numbers as JSON numbers or as strings (the ordinary VH-109 firmware sends
// "channel" as a string, sometimes a word such as "auto"), so the status's numbers take either; a string that is
// not a number reads as 0.
type radioNumber int

func (number *radioNumber) UnmarshalJSON(data []byte) error {
	value, err := parseRadioNumber(data)
	*number = radioNumber(int(value))
	return err
}

type radioFloat float64

func (number *radioFloat) UnmarshalJSON(data []byte) error {
	value, err := parseRadioNumber(data)
	*number = radioFloat(value)
	return err
}

func (status *RadioStatus) UnmarshalJSON(data []byte) error {
	type plain RadioStatus
	lenient := struct {
		*plain
		Channel    radioNumber `json:"channel"`
		TeamNumber radioNumber `json:"teamNumber"`
	}{plain: (*plain)(status)}
	if err := json.Unmarshal(data, &lenient); err != nil {
		return err
	}
	status.Channel, status.TeamNumber = int(lenient.Channel), int(lenient.TeamNumber)
	return nil
}

func (link *RadioLinkState) UnmarshalJSON(data []byte) error {
	type plain RadioLinkState
	lenient := struct {
		*plain
		SignalNoiseRatio  radioNumber `json:"signalNoiseRatio"`
		BandwidthUsedMbps radioFloat  `json:"bandwidthUsedMbps"`
		RxRateMbps        radioFloat  `json:"rxRateMbps"`
		TxRateMbps        radioFloat  `json:"txRateMbps"`
	}{plain: (*plain)(link)}
	if err := json.Unmarshal(data, &lenient); err != nil {
		return err
	}
	link.SignalNoiseRatio, link.BandwidthUsedMbps = int(lenient.SignalNoiseRatio), float64(lenient.BandwidthUsedMbps)
	link.RxRateMbps, link.TxRateMbps = float64(lenient.RxRateMbps), float64(lenient.TxRateMbps)
	return nil
}

func parseRadioNumber(data []byte) (float64, error) {
	text := strings.TrimSpace(string(data))
	if text == "null" || text == "" {
		return 0, nil
	}
	if strings.HasPrefix(text, `"`) {
		if err := json.Unmarshal(data, &text); err != nil {
			return 0, err
		}
		value, err := strconv.ParseFloat(strings.TrimSpace(text), 64)
		if err != nil {
			return 0, nil
		}
		return value, nil
	}
	var value float64
	err := json.Unmarshal(data, &value)
	return value, err
}

// RadioLinkState is one wireless network on the radio.
type RadioLinkState struct {
	Ssid              string  `json:"ssid"`
	IsLinked          bool    `json:"isLinked"`
	SignalNoiseRatio  int     `json:"signalNoiseRatio"`
	BandwidthUsedMbps float64 `json:"bandwidthUsedMbps"`
	RxRateMbps        float64 `json:"rxRateMbps"`
	TxRateMbps        float64 `json:"txRateMbps"`
	ConnectionQuality string  `json:"connectionQuality"`
	// The radio never shows a WPA key, only its SHA-256 with a salt after it, so a known key can be checked.
	HashedWpaKey string `json:"hashedWpaKey"`
	WpaKeySalt   string `json:"wpaKeySalt"`
}

// KeyIs says whether the network's key is the given one: true or false when the radio reported the key's hash, nil
// when it did not (an older firmware, or no network).
func (link *RadioLinkState) KeyIs(key string) *bool {
	if link == nil || link.HashedWpaKey == "" {
		return nil
	}
	sum := sha256.Sum256([]byte(key + link.WpaKeySalt))
	same := strings.EqualFold(hex.EncodeToString(sum[:]), link.HashedWpaKey)
	return &same
}

// IsAccessPointFirmware says whether the status came from the field access point firmware.
func (status *RadioStatus) IsAccessPointFirmware() bool {
	return status.Mode == ""
}

// Radio talks to one radio's API.
type Radio struct {
	Address  string
	Password string
	Client   *http.Client
}

func NewRadio(address, password string) *Radio {
	return &Radio{Address: address, Password: password, Client: &http.Client{Timeout: 4 * time.Second}}
}

func (radio *Radio) url(path string) string {
	address := radio.Address
	if !strings.Contains(address, "://") {
		address = "http://" + address
	}
	return strings.TrimRight(address, "/") + path
}

func (radio *Radio) do(ctx context.Context, request *http.Request, client *http.Client) ([]byte, error) {
	if radio.Password != "" {
		request.Header.Set("Authorization", "Bearer "+radio.Password)
	}
	response, err := client.Do(request.WithContext(ctx))
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(response.Body, 1<<20))
	if response.StatusCode == http.StatusUnauthorized || response.StatusCode == http.StatusForbidden {
		// The radio's API has a password (it only asks for one on changes) and this one is missing or wrong.
		if radio.Password == "" {
			return body, errors.New("the radio's API has a password: enter it as Field radio password on the Radio tab")
		}
		return body, errors.New("the radio refused the password: check Field radio password on the Radio tab")
	}
	if response.StatusCode/100 != 2 {
		return body, fmt.Errorf("the radio answered %s: %s", response.Status, strings.TrimSpace(string(body)))
	}
	return body, nil
}

// Status reads /status.
func (radio *Radio) Status(ctx context.Context) (*RadioStatus, error) {
	request, _ := http.NewRequest(http.MethodGet, radio.url("/status"), nil)
	body, err := radio.do(ctx, request, radio.Client)
	if err != nil {
		return nil, err
	}
	status := &RadioStatus{}
	if err = json.Unmarshal(body, status); err != nil {
		return nil, fmt.Errorf("the radio's status could not be read: %w", err)
	}
	return status, nil
}

// ConfigureTeamAccessPoint makes a radio on the ordinary firmware an access point for one team's robot.
func (radio *Radio) ConfigureTeamAccessPoint(ctx context.Context, config TeamAccessPoint) error {
	config.WpaKey24 = config.wpaKey24()
	payload := map[string]any{
		"mode": "TEAM_ACCESS_POINT", "teamNumber": config.TeamNumber, "wpaKey6": config.WpaKey6,
		"wpaKey24": config.WpaKey24, "ssidSuffix": config.SsidSuffix, "channel": config.Channel,
	}
	body, _ := json.Marshal(payload)
	request, _ := http.NewRequest(http.MethodPost, radio.url("/configuration"), bytes.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	_, err := radio.do(ctx, request, radio.Client)
	return err
}

// ConfigureRobotRadio makes a radio on the ordinary firmware a robot radio for one team: it then joins the 6 GHz
// network named after the team number with that key, wherever one is (the field radio in either mode).
func (radio *Radio) ConfigureRobotRadio(ctx context.Context, config RobotRadioSettings) error {
	if config.WpaKey24 == "" {
		// The radio refuses an empty 2.4 GHz key; the 6 GHz one serves when none was chosen.
		config.WpaKey24 = config.WpaKey6
	}
	payload := map[string]any{
		"mode": "TEAM_ROBOT_RADIO", "teamNumber": config.TeamNumber, "wpaKey6": config.WpaKey6,
		"wpaKey24": config.WpaKey24,
	}
	body, _ := json.Marshal(payload)
	request, _ := http.NewRequest(http.MethodPost, radio.url("/configuration"), bytes.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	_, err := radio.do(ctx, request, radio.Client)
	return err
}

// UploadFirmware sends a firmware image and the checksum the radio checks it against. The radio answers at once
// and then flashes and reboots several times, which takes two to three minutes.
func (radio *Radio) UploadFirmware(ctx context.Context, path, checksum string, progress func(sent, total int64)) error {
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return err
	}
	reader, writer := io.Pipe()
	form := multipart.NewWriter(writer)
	go func() {
		err := func() error {
			if err := form.WriteField("checksum", checksum); err != nil {
				return err
			}
			part, err := form.CreateFormFile("file", filepath.Base(path))
			if err != nil {
				return err
			}
			if _, err = io.Copy(part, &progressReader{reader: file, total: info.Size(), report: progress}); err != nil {
				return err
			}
			return form.Close()
		}()
		_ = writer.CloseWithError(err)
	}()
	request, _ := http.NewRequest(http.MethodPost, radio.url("/firmware"), reader)
	request.Header.Set("Content-Type", form.FormDataContentType())
	_, err = radio.do(ctx, request, &http.Client{Timeout: 5 * time.Minute})
	return err
}

type progressReader struct {
	reader io.Reader
	sent   int64
	total  int64
	report func(sent, total int64)
}

func (reader *progressReader) Read(buffer []byte) (int, error) {
	n, err := reader.reader.Read(buffer)
	reader.sent += int64(n)
	if reader.report != nil {
		reader.report(reader.sent, reader.total)
	}
	return n, err
}

// radioPollInterval is how often a radio that is coming back is asked again; tests shorten it.
var radioPollInterval = 3 * time.Second

var sha256Pattern = regexp.MustCompile(`(?i)\b[0-9a-f]{64}\b`)

// FirmwareChecksum finds the checksum to send with a firmware image: the profile's, a .sha256 file beside the
// image, or else nothing, since an encrypted image's own hash is not the one the radio checks.
func FirmwareChecksum(imagePath, configured string) (string, error) {
	if configured != "" {
		if !sha256Pattern.MatchString(configured) || len(strings.TrimSpace(configured)) != 64 {
			return "", fmt.Errorf("the checksum %q is not a SHA-256 (64 hex digits): fix it in the mode's radio "+
				"settings on Setup, or leave it empty to use the built-in one", configured)
		}
		return strings.ToLower(strings.TrimSpace(configured)), nil
	}
	for _, candidate := range []string{imagePath + ".sha256", strings.TrimSuffix(imagePath,
		filepath.Ext(imagePath)) + ".sha256"} {
		if data, err := os.ReadFile(candidate); err == nil {
			if match := sha256Pattern.Find(data); match != nil {
				return strings.ToLower(string(match)), nil
			}
		}
	}
	return "", errors.New("no checksum: paste the SHA-256 from Vivid-Hosting's release page as the mode's " +
		"firmware checksum on the Radio tab, or put it in a .sha256 file beside the firmware")
}

// FileSha256 hashes a file, to show which image is which.
func FileSha256(path string) (string, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer file.Close()
	hash := sha256.New()
	if _, err = io.Copy(hash, file); err != nil {
		return "", err
	}
	return hex.EncodeToString(hash.Sum(nil)), nil
}

// WaitForRadio polls the radio's status until check accepts it or the time runs out, reporting each try.
func WaitForRadio(
	ctx context.Context, radio RadioApi, timeout time.Duration, check func(*RadioStatus) error,
	report func(elapsed time.Duration, err error),
) (*RadioStatus, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	start := time.Now()
	var lastErr error
	for {
		status, err := radio.Status(ctx)
		if err == nil {
			if err = check(status); err == nil {
				return status, nil
			}
		}
		lastErr = err
		if report != nil {
			report(time.Since(start), err)
		}
		select {
		case <-ctx.Done():
			return nil, fmt.Errorf("the radio was not ready after %s: %v", timeout.Round(time.Second), lastErr)
		case <-time.After(radioPollInterval):
		}
	}
}
