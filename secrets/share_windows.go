package secrets

import (
	"golang.org/x/sys/windows/registry"
	"path/filepath"
	"strings"
)

// sharesKey is where Windows keeps the folders shared on the network. The hidden shares of whole drives, which only
// administrators can open, are not in it.
const sharesKey = `SYSTEM\CurrentControlSet\Services\LanmanServer\Shares`

// SharedAs returns the name a file's folder is shared as on the network, or "". A file that is itself on another
// computer is shared by that one, under the name it was opened with.
func SharedAs(path string) string {
	path, err := filepath.Abs(path)
	if err != nil {
		return ""
	}
	if real, err := filepath.EvalSymlinks(path); err == nil {
		path = real
	}
	if strings.HasPrefix(path, `\\`) && !strings.HasPrefix(path, `\\?\`) {
		return filepath.VolumeName(path)
	}
	key, err := registry.OpenKey(registry.LOCAL_MACHINE, sharesKey, registry.QUERY_VALUE)
	if err != nil {
		return ""
	}
	defer key.Close()
	names, err := key.ReadValueNames(-1)
	if err != nil {
		return ""
	}
	shares := map[string]string{}
	for _, name := range names {
		lines, _, err := key.GetStringsValue(name)
		if err != nil {
			continue
		}
		for _, line := range lines {
			if folder, ok := strings.CutPrefix(line, "Path="); ok {
				shares[name] = folder
			}
		}
	}
	return shareHolding(shares, path)
}
