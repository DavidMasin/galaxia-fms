// The field app's part of a field backup (Galaxia's Setup → Back up and move): the profile, with its passwords and
// keys taken out and kept apart, so that Galaxia can lock them, or leave them out.
//
// What belongs to this computer rather than to the field never travels: its network adapter, where the FMS program
// is, the token Galaxia gave the app, the shared folder, and whether the sign-in page and the robot relay are open.

package fieldctl

import (
	"fmt"
	"go.yaml.in/yaml/v3"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
)

// ProfileBackup is a profile as a field backup holds it.
type ProfileBackup struct {
	// The profile as YAML, without its passwords and keys.
	Profile string `json:"profile"`
	// Those, by their place in the file, such as "switch/password".
	Secrets map[string]string `json:"secrets,omitempty"`
}

// The names in the profile's file whose values are secret. A test checks that every such field is caught.
var secretProfileName = regexp.MustCompile(`(?i)password|token|secret|community|^enable$|(^|_)key(_|$)`)

// Backup returns the profile for a backup. whole is for a copy that stays on this computer, which has everything.
func (profile *Profile) Backup(whole bool) (*ProfileBackup, error) {
	copied := *profile
	copied.Network, copied.Share, copied.Access, copied.RobotLogin =
		profile.NetworkRules(), profile.ShareSettings(), profile.AccessSettings(), profile.RobotLoginSettings()
	if !whole {
		copied.keepComputer(&Profile{})
	}
	var document yaml.Node
	if err := document.Encode(&copied); err != nil {
		return nil, err
	}
	secrets := map[string]string{}
	takeSecrets(&document, "", secrets)
	data, err := yaml.Marshal(&document)
	if err != nil {
		return nil, err
	}
	return &ProfileBackup{Profile: string(data), Secrets: secrets}, nil
}

// keepComputer gives the profile what another one says of the computer.
func (profile *Profile) keepComputer(own *Profile) {
	profile.Adapter, profile.Share, profile.SetupDone = own.Adapter, own.Share, own.SetupDone
	profile.Fms.Exe, profile.Fms.Args, profile.Fms.Token = own.Fms.Exe, own.Fms.Args, own.Fms.Token
	profile.Access.On, profile.Access.Welcome, profile.Access.Robot =
		own.Access.On, own.Access.Welcome, own.Access.Robot
}

// FromBackup returns the profile a backup makes of this one, checked and not saved. Without secrets (nil), the
// passwords and keys are this computer's. whole is for a copy that was made on this computer.
func (profile *Profile) FromBackup(backup *ProfileBackup, whole bool) (*Profile, error) {
	own, err := profile.Backup(true)
	if err != nil {
		return nil, err
	}
	var document yaml.Node
	if err = yaml.Unmarshal([]byte(backup.Profile), &document); err != nil {
		return nil, fmt.Errorf("the field app's setup does not read: %w", err)
	}
	if len(document.Content) != 1 || document.Content[0].Kind != yaml.MappingNode {
		return nil, fmt.Errorf("the field app's setup is not one")
	}
	secrets := backup.Secrets
	if secrets == nil {
		secrets = own.Secrets
	}
	// A secret that somebody wrote into the open part does not count.
	takeSecrets(document.Content[0], "", map[string]string{})
	for path, value := range secrets {
		putSecret(document.Content[0], strings.Split(path, "/"), value)
	}
	restored := &Profile{}
	if err = document.Decode(restored); err != nil {
		return nil, fmt.Errorf("the field app's setup does not read: %w", err)
	}
	restored.path, restored.programs = profile.path, profile.programs
	if whole {
		return restored, restored.Validate()
	}
	copied := *profile
	copied.Share, copied.Access = profile.ShareSettings(), profile.AccessSettings()
	restored.keepComputer(&copied)
	if restored.Key == "" {
		// A backup without a field key does not open a field app that has one.
		restored.Key = profile.Key
	}
	return restored, restored.ValidateEdit()
}

// MissingFirmware lists the firmware files the profile names that are not on this computer.
func (profile *Profile) MissingFirmware() []string {
	missing := []string{}
	for _, id := range profile.ModeIds() {
		file := profile.Modes[id].Radio.Firmware
		if file == "" || slices.Contains(missing, file) {
			continue
		}
		if _, err := os.Stat(profile.Resolve(file)); err != nil {
			missing = append(missing, file)
		}
	}
	return missing
}

const (
	copyTime   = "20060102-150405"
	copiesKept = 5
)

// SaveCopy keeps the profile's file as it is now beside it, before it is replaced, and returns the copy's path. Only
// the newest copies are kept, as they hold passwords.
func (profile *Profile) SaveCopy(now time.Time) (string, error) {
	path := profile.Path()
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	extension := filepath.Ext(path)
	start := strings.TrimSuffix(path, extension) + "-before-restore-"
	target := start + now.Format(copyTime) + extension
	if err = WriteFileAtomic(target, data, 0o600); err != nil {
		return "", err
	}
	entries, _ := os.ReadDir(filepath.Dir(path)) // By name, so the oldest is first.
	var copies []string
	for _, entry := range entries {
		middle, isCopy := strings.CutPrefix(entry.Name(), filepath.Base(start))
		if _, err := time.Parse(copyTime, strings.TrimSuffix(middle, extension)); isCopy && err == nil {
			copies = append(copies, entry.Name())
		}
	}
	for i := range len(copies) - copiesKept {
		if err := os.Remove(filepath.Join(filepath.Dir(path), copies[i])); err != nil {
			log.Printf("Failed to delete an old copy of the profile: %v", err)
		}
	}
	return target, nil
}

// takeSecrets removes every secret from a YAML mapping, and puts those that are set into secrets by their path.
func takeSecrets(node *yaml.Node, path string, secrets map[string]string) {
	if node.Kind != yaml.MappingNode {
		return
	}
	kept := node.Content[:0]
	for i := 0; i+1 < len(node.Content); i += 2 {
		name, value := node.Content[i], node.Content[i+1]
		if value.Kind == yaml.ScalarNode && secretProfileName.MatchString(name.Value) {
			if value.Value != "" {
				secrets[path+name.Value] = value.Value
			}
			continue
		}
		takeSecrets(value, path+name.Value+"/", secrets)
		kept = append(kept, name, value)
	}
	node.Content = kept
}

// putSecret puts a secret back in its place. One whose place is not in the profile, such as a mode there no longer
// is, is left out.
func putSecret(node *yaml.Node, path []string, value string) {
	if node.Kind != yaml.MappingNode {
		return
	}
	if len(path) == 1 {
		if secretProfileName.MatchString(path[0]) {
			node.Style = 0
			node.Content = append(node.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: path[0]},
				&yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: value})
		}
		return
	}
	for i := 0; i+1 < len(node.Content); i += 2 {
		if node.Content[i].Value == path[0] {
			putSecret(node.Content[i+1], path[1:], value)
			return
		}
	}
}
