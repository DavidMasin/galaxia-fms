// The shared folder: a Windows network folder on this computer (\\10.0.100.5\Galaxia) that David chooses, port by
// port and device by device on the Network tab, who may open, and whether to read it or also write to it.
//
// Two locks, because Windows cannot tie a folder to an address by itself:
//   - Who may connect at all: the firewall lets in the file-sharing port (TCP 445) only from the addresses whose
//     rule says read or write, kept up to date from the map as addresses change. Windows' own "File and Printer
//     Sharing (SMB-In)" rules are turned off, since they would let the whole network in.
//   - Read or write: two local accounts, galaxia-read (may read) and galaxia-write (may also change and delete).
//     A device signs in with the account for its level, and the app shows which one each device should use.
//
// So a device the firewall lets in for reading could write only if someone gave it the write account's password.

package fieldctl

import (
	"context"
	"crypto/rand"
	"fmt"
	"math/big"
	"regexp"
	"sort"
	"strings"
	"time"
)

// The shared folder's accounts on this computer, one per level.
const (
	ShareReadUser  = "galaxia-read"
	ShareWriteUser = "galaxia-write"
)

// The defaults for the shared folder.
const (
	DefaultShareFolder = `C:\Galaxia shared`
	DefaultShareName   = "Galaxia"
)

// The shared folder choices for a port or a device: empty follows its port (for a port, no access), "none" keeps it
// out even where its port lets it in, "read" opens and copies, "write" also adds, changes and deletes.
var ShareAccessChoices = []string{"", "none", "read", "write"}

// ShareSettings is the shared folder as Setup keeps it.
type ShareSettings struct {
	On bool `yaml:"on,omitempty" json:"on"`
	// The folder on this computer, and the name other computers open it by.
	Folder string `yaml:"folder,omitempty" json:"folder"`
	Name   string `yaml:"name,omitempty" json:"name"`
	// The two accounts' passwords, made by the app when the folder is first shared.
	ReadPassword  string `yaml:"read_password,omitempty" json:"readPassword"`
	WritePassword string `yaml:"write_password,omitempty" json:"writePassword"`
}

func (settings ShareSettings) folder() string {
	return nonEmpty(strings.TrimSpace(settings.Folder), DefaultShareFolder)
}

func (settings ShareSettings) name() string {
	return nonEmpty(strings.TrimSpace(settings.Name), DefaultShareName)
}

// ShareSetup is what the hardware needs to share the folder.
type ShareSetup struct {
	Folder        string
	Name          string
	ReadPassword  string
	WritePassword string
}

// ShareView is the shared folder as the Network tab shows it, without the passwords.
type ShareView struct {
	On     bool   `json:"on"`
	Folder string `json:"folder"`
	Name   string `json:"name"`
	// Where other computers open it: \\10.0.100.5\Galaxia.
	Path    string        `json:"path"`
	Readers []ShareMember `json:"readers"`
	Writers []ShareMember `json:"writers"`
	// Devices whose rule lets them in but whose address the app does not know yet.
	Waiting []string `json:"waiting"`
	// The last problem sharing it or letting the devices in.
	Error string `json:"error"`
	// When the firewall last got the list of addresses.
	Updated time.Time `json:"updated"`
}

// ShareMember is one computer that may open the folder.
type ShareMember struct {
	Name string `json:"name"`
	Ip   string `json:"ip"`
}

// shareState is the controller's part of the shared folder.
type shareState struct {
	// The addresses last given to the firewall, and when.
	applied   string
	appliedAt time.Time
	err       string
}

var shareNamePattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9 ._-]{0,47}$`)
var shareFolderPattern = regexp.MustCompile(`^[A-Za-z]:\\[^<>:"/|?*]+$`)

// validateShare says what is wrong with the shared folder's settings, if anything.
func validateShare(settings ShareSettings) []string {
	var problems []string
	name, folder := settings.name(), settings.folder()
	if !shareNamePattern.MatchString(name) {
		problems = append(problems, fmt.Sprintf("shared folder: the name %q may have only letters, digits, spaces, "+
			"dots, dashes and underscores, up to 48", name))
	}
	switch upper := strings.ToUpper(name); upper {
	case "ADMIN", "IPC", "PRINT", "USERS", "NETLOGON", "SYSVOL":
		problems = append(problems, fmt.Sprintf("shared folder: %q is a name Windows uses", name))
	}
	if !shareFolderPattern.MatchString(folder) {
		problems = append(problems, fmt.Sprintf(`shared folder: %q is not a folder such as C:\Galaxia shared`, folder))
	} else {
		// Sharing one of Windows' own folders would hand its files to the field.
		lower := strings.ToLower(strings.TrimRight(folder, `\`))
		system := lower == `c:\users` || lower == `c:\users\public`
		for _, root := range []string{`c:\windows`, `c:\program files`, `c:\program files (x86)`, `c:\programdata`} {
			system = system || lower == root || strings.HasPrefix(lower, root+`\`)
		}
		if system {
			problems = append(problems, fmt.Sprintf("shared folder: %s is a Windows folder: choose one of its own, "+
				`such as C:\Galaxia shared`, folder))
		}
	}
	return problems
}

// newSharePassword makes a password Windows takes under any password policy: 16 letters and digits, with at least one
// capital, one small letter and one digit, and none that look alike (0/O, 1/l/I).
func newSharePassword() (string, error) {
	sets := []string{"ABCDEFGHJKLMNPQRSTUVWXYZ", "abcdefghijkmnopqrstuvwxyz", "23456789"}
	all := strings.Join(sets, "")
	pick := func(from string) (byte, error) {
		index, err := rand.Int(rand.Reader, big.NewInt(int64(len(from))))
		if err != nil {
			return 0, err
		}
		return from[index.Int64()], nil
	}
	for {
		password := make([]byte, 16)
		for i := range password {
			char, err := pick(all)
			if err != nil {
				return "", err
			}
			password[i] = char
		}
		complete := true
		for _, set := range sets {
			if !strings.ContainsAny(string(password), set) {
				complete = false
			}
		}
		if complete {
			return string(password), nil
		}
	}
}

// shareGrantsOf is who may open the shared folder, by address, from a map: those that may read, and those that may
// also write, each sorted; and the names of devices let in whose address is not known yet.
func shareGrantsOf(networkMap *NetworkMap) (readers, writers []ShareMember, waiting []string) {
	for _, node := range networkMap.Nodes {
		if node.Kind == "fms" || node.Kind == "radio" || node.Kind == "switch" {
			continue
		}
		level := node.Effective.Share
		if level != "read" && level != "write" {
			continue
		}
		if node.Ip == "" {
			waiting = append(waiting, node.Name)
			continue
		}
		member := ShareMember{Name: node.Effective.Name, Ip: node.Ip}
		if level == "write" {
			writers = append(writers, member)
		} else {
			readers = append(readers, member)
		}
	}
	byAddress := func(list []ShareMember) {
		sort.Slice(list, func(i, j int) bool { return list[i].Ip < list[j].Ip })
	}
	byAddress(readers)
	byAddress(writers)
	sort.Strings(waiting)
	return orEmpty(readers), orEmpty(writers), orEmpty(waiting)
}

// shareAddresses is every address the firewall should let in, sorted and without repeats.
func shareAddresses(readers, writers []ShareMember) []string {
	seen := map[string]bool{}
	var addresses []string
	for _, member := range append(append([]ShareMember(nil), readers...), writers...) {
		if !seen[member.Ip] {
			seen[member.Ip] = true
			addresses = append(addresses, member.Ip)
		}
	}
	sort.Strings(addresses)
	return addresses
}

// updateShare fills in the map's shared folder and, when the folder is shared and the addresses changed (or every
// ten minutes, in case Windows lost the rule), gives the firewall the new list.
func (controller *Controller) updateShare(ctx context.Context, networkMap *NetworkMap) {
	profile := controller.Profile
	settings := profile.ShareSettings()
	readers, writers, waiting := shareGrantsOf(networkMap)
	view := ShareView{On: settings.On, Folder: settings.folder(), Name: settings.name(), Readers: readers,
		Writers: writers, Waiting: waiting}
	if own, _, _ := profile.fieldAddressing(); own != "" {
		view.Path = `\\` + own + `\` + settings.name()
	}
	if settings.On {
		addresses := shareAddresses(readers, writers)
		key := strings.Join(addresses, ",")
		controller.mutex.Lock()
		stale := key != controller.share.applied || time.Since(controller.share.appliedAt) > 10*time.Minute
		controller.mutex.Unlock()
		if stale {
			err := controller.Hardware.SetShareFirewall(ctx, addresses)
			controller.mutex.Lock()
			if err != nil {
				controller.share.err = "The firewall did not take the list of who may open the shared folder: " +
					err.Error()
			} else {
				controller.share.applied, controller.share.appliedAt, controller.share.err = key, time.Now(), ""
			}
			controller.mutex.Unlock()
		}
	}
	controller.mutex.Lock()
	view.Error, view.Updated = controller.share.err, controller.share.appliedAt
	controller.mutex.Unlock()
	networkMap.Share = view
}

// ShareSettings returns a copy of the shared folder's settings, safe to read while they change.
func (profile *Profile) ShareSettings() ShareSettings {
	networkMutex.Lock()
	defer networkMutex.Unlock()
	return profile.Share
}

// SetShare shares the folder, or stops sharing it, and keeps the settings in the profile (the caller saves it).
// Sharing it again with new passwords replaces both accounts' passwords; devices then have to sign in again.
func (controller *Controller) SetShare(ctx context.Context, wanted ShareSettings, newPasswords bool) error {
	profile := controller.Profile
	current := profile.ShareSettings()
	wanted.Folder, wanted.Name = strings.TrimSpace(wanted.Folder), strings.TrimSpace(wanted.Name)
	wanted.ReadPassword, wanted.WritePassword = current.ReadPassword, current.WritePassword
	if problems := validateShare(wanted); len(problems) > 0 {
		return fmt.Errorf("%s", capitalize(strings.TrimPrefix(strings.Join(problems, "; "), "shared folder: ")))
	}
	for _, password := range []*string{&wanted.ReadPassword, &wanted.WritePassword} {
		if *password == "" || newPasswords {
			made, err := newSharePassword()
			if err != nil {
				return err
			}
			*password = made
		}
	}
	setup := ShareSetup{Folder: wanted.folder(), Name: wanted.name(), ReadPassword: wanted.ReadPassword,
		WritePassword: wanted.WritePassword}
	var err error
	if wanted.On {
		err = controller.Hardware.SetupShare(ctx, setup)
	} else if current.On {
		err = controller.Hardware.RemoveShare(ctx, setup)
		if err == nil {
			err = controller.Hardware.SetShareFirewall(ctx, nil)
		}
	}
	controller.mutex.Lock()
	// The firewall gets the list again at the next refresh of the map.
	controller.share.applied, controller.share.appliedAt = "", time.Time{}
	if err != nil {
		controller.share.err = err.Error()
	} else {
		controller.share.err = ""
	}
	controller.mutex.Unlock()
	if err != nil {
		return err
	}
	networkMutex.Lock()
	profile.Share = wanted
	networkMutex.Unlock()
	return nil
}
