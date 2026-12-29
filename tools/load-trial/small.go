package main

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/DavidMasin/galaxia-fms/obs"
	"os"
	"path/filepath"
	"strconv"
	"time"
)

const smallRate = 20

// makeSmall has OBS draw a small picture, seldom, at the same bitrate as ever. A computer without a graphics card cannot
// draw the usual one in time whatever else it does, and then nothing can be said about what else costs the stream.
func makeSmall(ctx context.Context) error {
	folder, err := os.UserConfigDir()
	if err != nil {
		return err
	}
	data, err := os.ReadFile(filepath.Join(folder, "obs-studio", "plugin_config", "obs-websocket", "config.json"))
	if err != nil {
		return err
	}
	var server struct {
		Password string `json:"server_password"`
		Port     int    `json:"server_port"`
	}
	if err := json.Unmarshal(data, &server); err != nil {
		return err
	}
	client, err := obs.Dial(ctx, fmt.Sprintf("localhost:%d", server.Port), server.Password)
	if err != nil {
		return err
	}
	defer client.Close()
	var profiles struct {
		Current  string   `json:"currentProfileName"`
		Profiles []string `json:"profiles"`
	}
	answer, err := client.Request(ctx, "GetProfileList", nil)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(answer, &profiles); err != nil {
		return err
	}
	for name, value := range map[string]int{"BaseCX": 640, "BaseCY": 360, "OutputCX": 640, "OutputCY": 360, "FPSCommon": smallRate} {
		if _, err := client.Request(ctx, "SetProfileParameter", map[string]string{"parameterCategory": "Video",
			"parameterName": name, "parameterValue": strconv.Itoa(value)}); err != nil {
			return err
		}
	}
	// OBS reads them when it opens the profile. It answers before it has.
	for _, other := range profiles.Profiles {
		if other == profiles.Current {
			continue
		}
		for _, name := range []string{other, profiles.Current} {
			if _, err := client.Request(ctx, "SetCurrentProfile", map[string]string{"profileName": name}); err != nil {
				return err
			}
			time.Sleep(2 * time.Second)
		}
		return nil
	}
	return fmt.Errorf("OBS has no other profile to change to")
}
