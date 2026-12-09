// Runs the kit's installer into a scratch folder and reads what it left there. The scripts are for a Raspberry
// Pi, so these tests only run on Linux with bash.

package mocksystemcore

import (
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

const bootConfig = "boot/firmware/config.txt"

// Makes a folder that stands for the Pi's disk, with the image's boot configuration in it.
func newRoot(t *testing.T) string {
	if runtime.GOOS != "linux" {
		t.Skip("the kit's scripts are for Linux")
	}
	if _, err := exec.LookPath("bash"); err != nil {
		t.Skip("bash is not installed")
	}
	root := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(root, "boot/firmware"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(root, bootConfig), []byte("arm_64bit=1\n"), 0o644))
	return root
}

func install(t *testing.T, root string, arguments ...string) (string, error) {
	command := exec.Command("bash", append([]string{"install.sh"}, arguments...)...)
	command.Env = append(os.Environ(), "GALAXIA_SC_ROOT="+root)
	output, err := command.CombinedOutput()
	return string(output), err
}

func read(t *testing.T, root, path string) string {
	content, err := os.ReadFile(filepath.Join(root, path))
	require.NoError(t, err)
	return string(content)
}

func TestInstallWritesSettingsProgramsAndTheHatOverlays(t *testing.T) {
	root := newRoot(t)
	output, err := install(t, root, "--team", "5987", "--hat-oscillator", "8000000")
	require.NoError(t, err, output)

	assert.Contains(t, read(t, root, "etc/galaxia-systemcore.conf"), "\nTEAM=5987\n")
	for _, program := range []string{"galaxia-sc", "galaxia-sc-can", "galaxia-sc-net"} {
		info, err := os.Stat(filepath.Join(root, "usr/local/sbin", program))
		require.NoError(t, err)
		assert.NotZero(t, info.Mode()&0o100, "%s must be executable", program)
	}
	for _, unit := range []string{"can-bringup.service", "galaxia-sc-net.service", "galaxia-sc-voltage.service"} {
		assert.FileExists(t, filepath.Join(root, "etc/systemd/system", unit))
	}
	config := read(t, root, bootConfig)
	assert.Contains(t, config, "arm_64bit=1\n")
	assert.Contains(t, config, "dtparam=spi=on\n")
	assert.Contains(t, config, "dtoverlay=mcp2515-can0,oscillator=8000000,interrupt=25\n")
	assert.Contains(t, config, "dtoverlay=mcp2515-can1,oscillator=8000000,interrupt=23\n")
	assert.Equal(t, "arm_64bit=1\n", read(t, root, bootConfig+".before-galaxia"))
}

func TestInstallingAgainKeepsSettingsAndTheBootConfiguration(t *testing.T) {
	root := newRoot(t)
	output, err := install(t, root, "--team", "5987", "--voltage", "fixed")
	require.NoError(t, err, output)
	config := read(t, root, bootConfig)

	// No team this time, and another crystal: the Pi's HAT lines are already there, so they stay.
	output, err = install(t, root, "--hat-oscillator", "8000000", "--voltage-topics", "/A /B")
	require.NoError(t, err, output)
	settings := read(t, root, "etc/galaxia-systemcore.conf")
	assert.Contains(t, settings, "\nTEAM=5987\n")
	assert.Contains(t, settings, "\nVOLTAGE_SOURCE=fixed\n")
	assert.Contains(t, settings, "\nVOLTAGE_TOPICS=\"/A /B\"\n")
	assert.Equal(t, config, read(t, root, bootConfig))
}

func TestInstallWithoutAHatLeavesTheBootConfigurationAlone(t *testing.T) {
	root := newRoot(t)
	output, err := install(t, root, "--team", "254", "--no-hat")
	require.NoError(t, err, output)
	assert.Equal(t, "arm_64bit=1\n", read(t, root, bootConfig))
	assert.Contains(t, read(t, root, "etc/galaxia-systemcore.conf"), "\nCAN_FORCE_VIRTUAL=1\n")
}

func TestInstallRefusesABadTeamOrCrystal(t *testing.T) {
	root := newRoot(t)
	for _, arguments := range [][]string{
		{"--team", "0"}, {"--team", "25600"}, {"--team", "59x7"}, {"--team", "5987", "--hat-oscillator", "16"},
		{"--team", "5987", "--voltage", "maybe"}, {},
	} {
		output, err := install(t, root, arguments...)
		assert.Error(t, err, "%v: %s", arguments, output)
	}
}

func TestTheTeamAddress(t *testing.T) {
	root := newRoot(t)
	settings := filepath.Join(root, "conf")
	for content, want := range map[string]string{
		"TEAM=5987\nROBOT_IFACE=eth7\n":                          "10.59.87.2/24 on eth7",
		"TEAM=254\nROBOT_IFACE=eth7\n":                           "10.2.54.2/24 on eth7",
		"TEAM=0099\nROBOT_IFACE=eth7\n":                          "10.0.99.2/24 on eth7",
		"TEAM=5987\nROBOT_IFACE=eth7\nROBOT_ADDRESS=10.0.0.9\n":  "10.0.0.9/24 on eth7",
		"TEAM=5987\nROBOT_IFACE=eth7\nROBOT_ADDRESS=10.1.2.3/16": "10.1.2.3/16 on eth7",
	} {
		require.NoError(t, os.WriteFile(settings, []byte(content), 0o644))
		command := exec.Command("bash", "sbin/galaxia-sc-net", "--print")
		command.Env = append(os.Environ(), "GALAXIA_SC_CONF="+settings)
		output, err := command.Output()
		require.NoError(t, err, content)
		assert.Equal(t, want, strings.TrimSpace(string(output)), content)
	}
}

// firstStart lays out a prepared card's boot partition in a folder, runs the first-start script the way the
// kernel command line does and returns the card's folder.
func firstStart(t *testing.T, root string, answers string) (string, error) {
	card := filepath.Join(root, "boot/firmware")
	kit, err := Archive([]byte("the voltage program"))
	require.NoError(t, err)
	require.NoError(t, os.MkdirAll(filepath.Join(card, "galaxia"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(card, "galaxia/kit.tgz"), kit, 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(card, "galaxia/setup.sh"), FirstBoot(), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(card, "galaxia/setup.txt"), []byte(answers), 0o644))
	cmdline := `console=tty1 rootwait systemd.run="/bin/bash -c '. /boot/firmware/galaxia/setup.sh || ` +
		`. /boot/galaxia/setup.sh'" systemd.run_success_action=reboot systemd.run_failure_action=reboot ` +
		"systemd.unit=kernel-command-line.target\n"
	require.NoError(t, os.WriteFile(filepath.Join(card, "cmdline.txt"), []byte(cmdline), 0o644))

	script := filepath.Join(card, "galaxia/setup.sh")
	command := exec.Command("bash", "-c", ". "+filepath.Join(root, "no/such/setup.sh")+" || . "+script)
	command.Env = append(os.Environ(), "GALAXIA_SC_ROOT="+root)
	return card, command.Run()
}

func TestFirstStartInstallsTheKitAndPutsTheCommandLineBack(t *testing.T) {
	root := newRoot(t)
	// Written on Windows, so with its line ends.
	card, err := firstStart(t, root, "# answers\r\nTEAM=5987\r\nHAT=yes\r\nHAT_OSCILLATOR=12000000\r\nVOLTAGE=fixed\r\n")
	log := read(t, root, "boot/firmware/galaxia/setup.log")
	require.NoError(t, err, log)

	assert.Equal(t, "console=tty1 rootwait\n", read(t, root, "boot/firmware/cmdline.txt"))
	settings := read(t, root, "etc/galaxia-systemcore.conf")
	assert.Contains(t, settings, "\nTEAM=5987\n")
	assert.Contains(t, settings, "\nVOLTAGE_SOURCE=fixed\n")
	assert.Contains(t, read(t, root, bootConfig), "dtoverlay=mcp2515-can0,oscillator=12000000,interrupt=25\n")
	assert.Equal(t, "the voltage program", read(t, root, "usr/local/sbin/galaxia-sc-agent"))
	assert.FileExists(t, filepath.Join(root, "usr/local/share/galaxia-mock-systemcore/install.sh"))
	assert.Contains(t, read(t, root, "etc/systemd/system/galaxia-sc-firstcheck.service"),
		filepath.Join(card, "galaxia/check.txt"))
	assert.Contains(t, log, "DONE")
}

func TestFirstStartWithoutAHat(t *testing.T) {
	root := newRoot(t)
	_, err := firstStart(t, root, "TEAM=254\nHAT=no\nHAT_OSCILLATOR=16000000\nVOLTAGE=auto\n")
	require.NoError(t, err, read(t, root, "boot/firmware/galaxia/setup.log"))
	assert.Equal(t, "arm_64bit=1\n", read(t, root, bootConfig))
	assert.Contains(t, read(t, root, "etc/galaxia-systemcore.conf"), "\nCAN_FORCE_VIRTUAL=1\n")
}

func TestAFailedFirstStartSaysSoAndDoesNotRunAgain(t *testing.T) {
	root := newRoot(t)
	_, err := firstStart(t, root, "TEAM=\n")
	assert.Error(t, err)
	assert.Equal(t, "console=tty1 rootwait\n", read(t, root, "boot/firmware/cmdline.txt"))
	assert.Contains(t, read(t, root, "boot/firmware/galaxia/setup.log"), "FAILED")
	assert.NoFileExists(t, filepath.Join(root, "etc/systemd/system/galaxia-sc-firstcheck.service"))
}
