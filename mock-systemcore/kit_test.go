// Runs the kit's installer into a scratch folder and reads what it left there. The scripts are for a Raspberry
// Pi, so these tests only run on Linux with bash.

package mocksystemcore

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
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
	for _, unit := range []string{"can-bringup.service", "galaxia-sc-net.service", "galaxia-sc-voltage.service",
		"galaxia-sc-rsl.service"} {
		assert.FileExists(t, filepath.Join(root, "etc/systemd/system", unit))
	}
	config := read(t, root, bootConfig)
	assert.Contains(t, config, "arm_64bit=1\n")
	assert.Contains(t, config, "dtparam=spi=on\n")
	assert.Contains(t, config, "dtoverlay=mcp2515-can0,oscillator=8000000,interrupt=23\n")
	assert.Contains(t, config, "dtoverlay=mcp2515-can1,oscillator=8000000,interrupt=25\n")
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

func TestInstallSetsTheSignalLightsPin(t *testing.T) {
	root := newRoot(t)
	output, err := install(t, root, "--team", "5987")
	require.NoError(t, err, output)
	assert.Contains(t, read(t, root, "etc/galaxia-systemcore.conf"), "\nRSL_GPIO=16\n")
	output, err = install(t, root, "--rsl", "off")
	require.NoError(t, err, output)
	assert.Contains(t, read(t, root, "etc/galaxia-systemcore.conf"), "\nRSL_GPIO=off\n")
}

func TestInstallRefusesABadTeamOrCrystal(t *testing.T) {
	root := newRoot(t)
	for _, arguments := range [][]string{
		{"--team", "0"}, {"--team", "25600"}, {"--team", "59x7"}, {"--team", "5987", "--hat-oscillator", "16"},
		{"--team", "5987", "--voltage", "maybe"},
		{"--team", "5987", "--rsl", "28"}, {"--team", "5987", "--rsl", "-1"}, {},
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
	assert.Contains(t, read(t, root, bootConfig), "dtoverlay=mcp2515-can0,oscillator=12000000,interrupt=23\n")
	assert.Equal(t, "the voltage program", read(t, root, "usr/local/sbin/galaxia-sc-agent"))
	assert.FileExists(t, filepath.Join(root, "usr/local/share/galaxia-mock-systemcore/install.sh"))
	assert.Contains(t, read(t, root, "etc/systemd/system/galaxia-sc-firstcheck.service"),
		"galaxia-sc first-check ")
	assert.DirExists(t, filepath.Join(card, "galaxia"))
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

// The lines of the SystemCore image's config.txt that matter here: its own CAN controllers, on pins the HAT uses.
const systemcoreConfig = `[all]
kernel=Image
dtparam=audio=off
dtparam=spi=off
enable_uart=1
dtoverlay=spi2-2cs-pi5,cs0_pin=0,cs0_spidev=off,cs1_pin=24,cs1_spidev=off
dtoverlay=sc-mcp2518-can0-spi2,oscillator=40000000,interrupt=22,spimaxfrequency=20000000
dtoverlay=spi3-1cs,cs0_pin=27,cs0_spidev=off
dtoverlay=sc-mcp2518-can2-spi3,oscillator=40000000,interrupt=9,spimaxfrequency=20000000
dtoverlay=spi1-2cs,cs0_pin=25,cs0_spidev=off,cs1_pin=18,cs1_spidev=off
dtoverlay=sc-mcp2518-can4-spi1-beta,oscillator=40000000,interrupt=8,spimaxfrequency=20000000
dtoverlay=dwc2,dr_mode=peripheral
dtoverlay=i2c1,pins_10_11
`

// newSystemcoreRoot stands for the SystemCore image: the boot partition is mounted nowhere under /boot, and the
// image's own CAN services and robot.service are there.
func newSystemcoreRoot(t *testing.T) (root string, boot string) {
	root = newRoot(t)
	require.NoError(t, os.RemoveAll(filepath.Join(root, "boot")))
	boot = filepath.Join(root, "mnt")
	units := filepath.Join(root, "etc/systemd/system")
	require.NoError(t, os.MkdirAll(boot, 0o755))
	require.NoError(t, os.MkdirAll(filepath.Join(units, "default.target.wants"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(boot, "config.txt"), []byte(systemcoreConfig), 0o644))
	for _, unit := range []string{"limelight_canbusprocess.service", "limelight_canbuswatchdog.service",
		"limelight_hwmon.service", "robot.service"} {
		require.NoError(t, os.WriteFile(filepath.Join(units, unit), []byte("[Service]\n"), 0o644))
		require.NoError(t, os.Symlink("../"+unit, filepath.Join(units, "default.target.wants", unit)))
	}
	return root, boot
}

func TestInstallOnTheSystemcoreImageMakesRoomForTheHat(t *testing.T) {
	root, boot := newSystemcoreRoot(t)
	command := exec.Command("bash", "install.sh", "--team", "5987")
	command.Env = append(os.Environ(), "GALAXIA_SC_ROOT="+root, "GALAXIA_SC_BOOT="+boot)
	output, err := command.CombinedOutput()
	require.NoError(t, err, string(output))

	config := read(t, root, "mnt/config.txt")
	for _, off := range []string{"dtparam=spi=off", "dtoverlay=spi2-2cs-pi5,", "dtoverlay=sc-mcp2518-can0-spi2,",
		"dtoverlay=spi3-1cs,", "dtoverlay=sc-mcp2518-can2-spi3,", "dtoverlay=spi1-2cs,",
		"dtoverlay=sc-mcp2518-can4-spi1-beta,", "dtoverlay=i2c1,pins_10_11"} {
		assert.Contains(t, config, "\n#galaxia# "+off, off)
	}
	for _, kept := range []string{"kernel=Image", "dtparam=audio=off", "enable_uart=1",
		"dtoverlay=dwc2,dr_mode=peripheral"} {
		assert.Contains(t, config, "\n"+kept+"\n", kept)
	}
	assert.Contains(t, config, "\ndtparam=spi=on\ndtoverlay=mcp2515-can0,oscillator=16000000,interrupt=23\n"+
		"dtoverlay=mcp2515-can1,oscillator=16000000,interrupt=25\n")
	assert.Equal(t, systemcoreConfig, read(t, root, "mnt/config.txt.before-galaxia"))
	assert.Contains(t, read(t, root, "etc/galaxia-systemcore.hat"), "dtoverlay=mcp2515-can0")

	units := filepath.Join(root, "etc/systemd/system")
	assert.NoFileExists(t, filepath.Join(units, "default.target.wants/limelight_canbusprocess.service"))
	assert.NoFileExists(t, filepath.Join(units, "default.target.wants/limelight_canbuswatchdog.service"))
	assert.FileExists(t, filepath.Join(units, "default.target.wants/limelight_hwmon.service"))
	assert.FileExists(t, filepath.Join(units, "limelight_canbusprocess.service"))
	assert.Equal(t, "limelight_canbusprocess.service\nlimelight_canbuswatchdog.service\n",
		read(t, root, "etc/galaxia-systemcore.disabled"))
	assert.Contains(t, read(t, root, "etc/systemd/system/robot.service.d/galaxia.conf"), "ExecStartPre=\n")

	// Again: nothing is switched off twice, and the file as it was is kept.
	again := exec.Command("bash", "install.sh")
	again.Env = command.Env
	output, err = again.CombinedOutput()
	require.NoError(t, err, string(output))
	assert.Equal(t, config, read(t, root, "mnt/config.txt"))
	assert.Equal(t, systemcoreConfig, read(t, root, "mnt/config.txt.before-galaxia"))
}

func TestInstallOnTheSystemcoreImageWithoutAHatLeavesItsCanLinesAlone(t *testing.T) {
	root, boot := newSystemcoreRoot(t)
	command := exec.Command("bash", "install.sh", "--team", "5987", "--no-hat")
	command.Env = append(os.Environ(), "GALAXIA_SC_ROOT="+root, "GALAXIA_SC_BOOT="+boot)
	output, err := command.CombinedOutput()
	require.NoError(t, err, string(output))
	assert.Equal(t, systemcoreConfig, read(t, root, "mnt/config.txt"))
	assert.NoFileExists(t, filepath.Join(root, "etc/galaxia-systemcore.hat"))
	// The image's CAN service would still fail on the virtual buses.
	assert.NoFileExists(t,
		filepath.Join(root, "etc/systemd/system/default.target.wants/limelight_canbusprocess.service"))
}

func TestInstallingAgainPutsRightTheSwappedInterruptPinsItWrote(t *testing.T) {
	root, boot := newSystemcoreRoot(t)
	old := systemcoreConfig + "\n[all]\n# Galaxia mock SystemCore: the two MCP2515 controllers of the CAN HAT.\n" +
		"dtparam=spi=on\ndtoverlay=mcp2515-can0,oscillator=16000000,interrupt=25\n" +
		"dtoverlay=mcp2515-can1,oscillator=16000000,interrupt=23\n"
	require.NoError(t, os.WriteFile(filepath.Join(boot, "config.txt"), []byte(old), 0o644))
	command := exec.Command("bash", "install.sh", "--team", "5987")
	command.Env = append(os.Environ(), "GALAXIA_SC_ROOT="+root, "GALAXIA_SC_BOOT="+boot)
	output, err := command.CombinedOutput()
	require.NoError(t, err, string(output))

	config := read(t, root, "mnt/config.txt")
	assert.Contains(t, config, "dtoverlay=mcp2515-can0,oscillator=16000000,interrupt=23\n"+
		"dtoverlay=mcp2515-can1,oscillator=16000000,interrupt=25\n")
	assert.Equal(t, old, read(t, root, "mnt/config.txt.before-irq-swap"))
	assert.Contains(t, read(t, root, "etc/galaxia-systemcore.hat"), "mcp2515-can1,oscillator=16000000,interrupt=25")
}

func TestInstallingAgainLeavesHandWrittenHatLinesAlone(t *testing.T) {
	root, boot := newSystemcoreRoot(t)
	own := "dtparam=spi=on\ndtoverlay=mcp2515-can0,oscillator=16000000,interrupt=25\n" +
		"dtoverlay=mcp2515-can1,oscillator=16000000,interrupt=23\n"
	require.NoError(t, os.WriteFile(filepath.Join(boot, "config.txt"), []byte(own), 0o644))
	command := exec.Command("bash", "install.sh", "--team", "5987")
	command.Env = append(os.Environ(), "GALAXIA_SC_ROOT="+root, "GALAXIA_SC_BOOT="+boot)
	output, err := command.CombinedOutput()
	require.NoError(t, err, string(output))
	assert.Equal(t, own, read(t, root, "mnt/config.txt"))
}

// canivoreFiles packs what CTRE's canivore-usb package holds.
func canivoreFiles(t *testing.T) []byte {
	var packed bytes.Buffer
	compressor := gzip.NewWriter(&packed)
	archive := tar.NewWriter(compressor)
	for name, content := range map[string]string{
		"./usr/bin/caniv":                             "caniv",
		"./usr/bin/canivore_setup":                    "setup",
		"./usr/bin/canivore_shutdown":                 "shutdown",
		"./usr/src/canivore-usb-1.18/canivore-usb.ko": "module",
	} {
		require.NoError(t, archive.WriteHeader(&tar.Header{Name: name, Mode: 0o644, Size: int64(len(content))}))
		_, err := archive.Write([]byte(content))
		require.NoError(t, err)
	}
	require.NoError(t, archive.Close())
	require.NoError(t, compressor.Close())
	return packed.Bytes()
}

func TestFirstStartInstallsTheCanivoreDriverForItsKernel(t *testing.T) {
	for _, kernel := range []string{"6.12.112-v8-16k", "6.12.121-v8-16k"} {
		root := newRoot(t)
		t.Setenv("GALAXIA_SC_KERNEL", kernel)
		card := filepath.Join(root, "boot/firmware")
		require.NoError(t, os.MkdirAll(filepath.Join(card, "galaxia"), 0o755))
		require.NoError(t, os.WriteFile(filepath.Join(card, "galaxia/canivore.tgz"), canivoreFiles(t), 0o644))
		_, err := firstStart(t, root, "TEAM=5987\nHAT=no\nCANIVORE_KERNEL=6.12.112-v8-16k\n")
		log := read(t, root, "boot/firmware/galaxia/setup.log")
		require.NoError(t, err, log)
		module := filepath.Join(root, "usr/lib/modules", kernel, "updates/canivore-usb/canivore-usb.ko")
		if kernel == "6.12.112-v8-16k" {
			assert.Equal(t, "module", read(t, root, "usr/lib/modules/"+kernel+"/updates/canivore-usb/canivore-usb.ko"))
			assert.Equal(t, "caniv", read(t, root, "usr/bin/caniv"))
			assert.Contains(t, log, "CANivore driver installed for kernel "+kernel)
		} else {
			assert.NoFileExists(t, module)
			assert.Contains(t, log, "CANivore driver NOT installed: it is built for kernel 6.12.112-v8-16k")
		}
		assert.Contains(t, log, "DONE")
	}
}
