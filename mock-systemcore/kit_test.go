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
	"time"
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
	for _, program := range []string{"galaxia-sc", "galaxia-sc-can", "galaxia-sc-net", "galaxia-sc-internet"} {
		info, err := os.Stat(filepath.Join(root, "usr/local/sbin", program))
		require.NoError(t, err)
		assert.NotZero(t, info.Mode()&0o100, "%s must be executable", program)
	}
	for _, unit := range []string{"can-bringup.service", "galaxia-sc-net.service", "galaxia-sc-internet.service",
		"galaxia-sc-voltage.service", "galaxia-sc-access.service", "galaxia-sc-rsl.service"} {
		assert.FileExists(t, filepath.Join(root, "etc/systemd/system", unit))
	}
	command, err := os.Readlink(filepath.Join(root, "usr/bin/galaxia-sc"))
	require.NoError(t, err)
	assert.Equal(t, "/usr/local/sbin/galaxia-sc", command)
	assert.Contains(t, read(t, root, "usr/local/share/galaxia-ca-certificates.crt"), "BEGIN CERTIFICATE")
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

// Since 2027.1 the image keeps robot.service in /usr/lib, has it start limelight_canbusprocess, and has a third CAN
// service.
func TestInstallOnTheSystemcoreImageKeepsItsCanServicesOff(t *testing.T) {
	root, boot := newSystemcoreRoot(t)
	require.NoError(t, os.MkdirAll(filepath.Join(root, "usr/lib/systemd/system"), 0o755))
	require.NoError(t, os.Rename(filepath.Join(root, "etc/systemd/system/robot.service"),
		filepath.Join(root, "usr/lib/systemd/system/robot.service")))
	run := func(arguments ...string) {
		command := exec.Command("bash", append([]string{"install.sh"}, arguments...)...)
		command.Env = append(os.Environ(), "GALAXIA_SC_ROOT="+root, "GALAXIA_SC_BOOT="+boot)
		output, err := command.CombinedOutput()
		require.NoError(t, err, string(output))
	}
	run("--team", "5987")
	assert.Contains(t, read(t, root, "etc/systemd/system/robot.service.d/galaxia.conf"), "ExecStartPre=\n")
	services := []string{"limelight_canbusprocess", "limelight_canbuswatchdog", "limelight_canbusconfig"}
	for _, service := range services {
		assert.Equal(t, "[Unit]\nConditionPathExists=!/usr/local/sbin/galaxia-sc-can\n",
			read(t, root, "etc/systemd/system/"+service+".service.d/galaxia.conf"))
	}
	run("--uninstall")
	for _, service := range services {
		assert.NoDirExists(t, filepath.Join(root, "etc/systemd/system", service+".service.d"))
	}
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

// Runs the internet service in a network namespace that stands for the Pi, wired to another that stands for the
// field: the router is there (normal mode), then gone (FMS mode). Needs root.
func TestInternetComesAndGoesWithTheRouter(t *testing.T) {
	if runtime.GOOS != "linux" || os.Getuid() != 0 {
		t.Skip("needs root on Linux")
	}
	for _, tool := range []string{"ip", "ping"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skip(tool + " is not installed")
		}
	}
	try := func(arguments ...string) (string, error) {
		output, err := exec.Command("ip", arguments...).CombinedOutput()
		return string(output), err
	}
	if output, err := try("netns", "add", "gsc-pi"); err != nil {
		t.Skip("no network namespaces here: " + output)
	}
	t.Cleanup(func() { _, _ = try("netns", "del", "gsc-pi") })
	run := func(command string) string {
		output, err := try(strings.Fields(command)...)
		require.NoError(t, err, "ip %s: %s", command, output)
		return output
	}
	run("netns add gsc-field")
	t.Cleanup(func() { _, _ = try("netns", "del", "gsc-field") })
	run("link add gsc-a type veth peer name gsc-b")
	run("link set gsc-a netns gsc-pi name eth0")
	run("link set gsc-b netns gsc-field name eth0")
	run("-n gsc-pi addr add 10.59.87.2/24 dev eth0")
	run("-n gsc-pi link set eth0 up")
	run("-n gsc-pi route add default via 10.59.87.4 dev eth0 metric 202")
	run("-n gsc-field addr add 10.0.100.9/24 dev eth0")
	run("-n gsc-field link set eth0 up")
	routesBefore, addressesBefore := run("-n gsc-pi route"), run("-n gsc-pi -4 -o addr show dev eth0")

	folder := t.TempDir()
	settings, names := filepath.Join(folder, "conf"), filepath.Join(folder, "resolv.conf")
	const imageNames = "# Generated by dhcpcd\nnameserver 10.59.87.1\n"
	require.NoError(t, os.WriteFile(settings, []byte("TEAM=5987\n"), 0o644))
	require.NoError(t, os.WriteFile(names, []byte(imageNames), 0o644))
	environment := append(os.Environ(), "GALAXIA_SC_CONF="+settings, "GALAXIA_SC_RESOLV="+names,
		"GALAXIA_SC_RUN="+folder, "GALAXIA_SC_POLL=0.2")
	service := exec.Command("ip", "netns", "exec", "gsc-pi", "bash", "sbin/galaxia-sc-internet")
	service.Env = environment
	require.NoError(t, service.Start())
	stop := func() { _ = service.Process.Kill(); _ = service.Wait() }
	defer stop()

	// 5987 leaves 2 when divided by 19.
	online := "default via 10.0.100.9 dev eth0 src 10.0.100.82 metric 5"
	namesRead := func() string { content, _ := os.ReadFile(names); return string(content) }
	isOnline := func() bool {
		return strings.Contains(run("-n gsc-pi route"), online) && strings.Contains(namesRead(), "\nnameserver 10.0.100.5\n")
	}
	require.Eventually(t, isOnline, 10*time.Second, 100*time.Millisecond)
	assert.True(t, strings.HasSuffix(namesRead(), imageNames), namesRead())

	// dhcpcd writes the file again.
	require.NoError(t, os.WriteFile(names, []byte(imageNames), 0o644))
	require.Eventually(t, isOnline, 10*time.Second, 100*time.Millisecond)

	// The field goes to FMS mode: only the address and the way to ask for the router stay.
	run("-n gsc-field addr del 10.0.100.9/24 dev eth0")
	require.Eventually(t, func() bool { return namesRead() == imageNames }, 15*time.Second, 100*time.Millisecond)
	routes := run("-n gsc-pi route")
	assert.NotContains(t, routes, "default via 10.0.100.9")
	assert.NotContains(t, routes, "10.0.100.5")
	assert.Contains(t, routes, "default via 10.59.87.4 dev eth0 metric 202")

	// And back.
	run("-n gsc-field addr add 10.0.100.9/24 dev eth0")
	require.Eventually(t, isOnline, 10*time.Second, 100*time.Millisecond)

	// Stopping takes everything off, also when the team has changed meanwhile.
	stop()
	require.NoError(t, os.WriteFile(settings, []byte("TEAM=254\n"), 0o644))
	remove := exec.Command("ip", "netns", "exec", "gsc-pi", "bash", "sbin/galaxia-sc-internet", "--remove")
	remove.Env = environment
	output, err := remove.CombinedOutput()
	require.NoError(t, err, string(output))
	assert.Equal(t, routesBefore, run("-n gsc-pi route"))
	assert.Equal(t, addressesBefore, run("-n gsc-pi -4 -o addr show dev eth0"))
	assert.Equal(t, imageNames, namesRead())
}

// Runs the drive-from-home script with stand-ins for systemd, ip and Tailscale, which write down what they are asked.
func TestDrivingFromHome(t *testing.T) {
	root := newRoot(t)
	output, err := install(t, root, "--team", "5987", "--no-hat")
	require.NoError(t, err, output)
	assert.FileExists(t, filepath.Join(root, "etc/systemd/system/galaxia-sc-remote.service"))
	assert.NotContains(t, output, "galaxia-sc-remote", "only a person switches it on")

	stand := func(path, script string) {
		require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
		require.NoError(t, os.WriteFile(path, []byte("#!/bin/bash\n"+script), 0o755))
	}
	programs, tools, log := filepath.Join(root, "programs"), filepath.Join(root, "tools"), filepath.Join(root, "log")
	stand(filepath.Join(tools, "systemctl"), `echo "systemctl $*" >>"$LOG"`)
	// Deleting a rule that is not there fails, which is what ends the script's clean-up.
	stand(filepath.Join(tools, "ip"), `echo "ip $*" >>"$LOG"; [ "$1 $2" != "rule del" ]`)
	// Stands in for the question whether Tailscale answers: BLOCKED is "", "direct" or "all".
	stand(filepath.Join(tools, "python3"), `[ -z "$BLOCKED" ] || { [ "$BLOCKED" = direct ] && [ -n "$3" ]; }`)
	blocked := ""
	remote := func(state string, arguments ...string) (string, error) {
		require.NoError(t, os.WriteFile(log, nil, 0o644))
		command := exec.Command("bash", append([]string{"sbin/galaxia-sc-remote"}, arguments...)...)
		command.Env = append(os.Environ(), "PATH="+tools+":"+os.Getenv("PATH"), "LOG="+log, "STATE="+state, "BLOCKED="+blocked,
			"GALAXIA_SC_RUN="+filepath.Join(root, "run"), "GALAXIA_SC_REMOTE_PROGRAMS="+programs,
			"GALAXIA_SC_CONF="+filepath.Join(root, "etc/galaxia-systemcore.conf"))
		output, err := command.CombinedOutput()
		return string(output), err
	}

	output, err = remote("Running", "on")
	assert.Error(t, err)
	assert.Contains(t, output, "not on the robot yet")

	stand(filepath.Join(programs, "tailscaled"), "")
	stand(filepath.Join(programs, "tailscale"), `echo "tailscale $*" >>"$LOG"
case "$*" in
  *" status "*) echo '{"BackendState": "'"$STATE"'"}' ;;
  *" up "*)
    echo "Traffic received on can_d0 won't be forwarded"
    echo "https://login.tailscale.com/a/123" >&2
    [ "$STATE" = Waiting ] && kill -TERM $PPID
    [ "$STATE" != Stuck ] ;;
esac`)
	for _, minutes := range []string{"0", "481", "99999999999", "1h", "-5"} {
		output, err = remote("Running", "on", minutes)
		assert.Error(t, err, minutes)
		assert.Contains(t, output, "up to 480", minutes)
		assert.Empty(t, read(t, root, "log"), "nothing is touched for %s", minutes)
	}

	output, err = remote("Running", "on", "30")
	require.NoError(t, err, output)
	assert.Regexp(t, `ON until \d\d:\d\d `, output)
	assert.Contains(t, output, "https://login.tailscale.com/a/123")
	assert.NotContains(t, output, "can_d0")
	assert.Contains(t, output, "Edit route settings", "the address is not let through yet")
	assert.Contains(t, read(t, root, "run/systemd/system/galaxia-sc-remote.service.d/limit.conf"), "RuntimeMaxSec=1800\n")
	asked := read(t, root, "log")
	assert.Contains(t, asked, "--advertise-routes=10.59.87.2/32 ")
	assert.Contains(t, asked, "ip route replace 100.64.0.0/10 dev tailscale0 src 10.59.87.2 table 5200\n")

	way := filepath.Join(root, "run/systemd/system/galaxia-sc-remote.service.d/way.conf")
	assert.NoFileExists(t, way)

	blocked = "direct"
	output, err = remote("Running", "on")
	require.NoError(t, err, output)
	assert.Contains(t, output, "through the relay")
	content, err := os.ReadFile(way)
	require.NoError(t, err)
	assert.Contains(t, string(content), "HTTPS_PROXY=http://10.0.100.5:8790 ")

	blocked = "all"
	output, err = remote("Running", "on")
	assert.Error(t, err)
	assert.Contains(t, output, "galaxia-relay.exe")
	assert.NotContains(t, read(t, root, "log"), "restart", "it is not started for nothing")

	blocked = ""
	output, err = remote("Running", "on")
	require.NoError(t, err, output)
	assert.NoFileExists(t, way, "the relay is left out again when it is not needed")

	// No internet: it must not stay half on.
	output, err = remote("Stuck", "on")
	assert.Error(t, err)
	assert.Contains(t, output, "off again")
	assert.Contains(t, read(t, root, "log"), "systemctl stop galaxia-sc-remote.service\n")

	// The window is closed, or Ctrl+C pressed, while it waits for somebody to sign in.
	output, err = remote("Waiting", "on")
	assert.Error(t, err)
	assert.Contains(t, output, "it is off again")
	assert.Contains(t, read(t, root, "log"), "systemctl stop galaxia-sc-remote.service\n")

	output, err = remote("Running", "off")
	require.NoError(t, err, output)
	assert.Contains(t, read(t, root, "log"), "systemctl stop galaxia-sc-remote.service\n")
	assert.NoFileExists(t, filepath.Join(root, "run/galaxia-remote-until"))
}

// The list of allowed devices, with stand-ins for the firewall and the network that write down what they are asked.
func TestWhoCanReachTheRobot(t *testing.T) {
	if os.Getuid() != 0 {
		t.Skip("the list is only changed by root")
	}
	root := newRoot(t)
	stand := func(name, script string) {
		require.NoError(t, os.WriteFile(filepath.Join(root, name), []byte("#!/bin/bash\n"+script), 0o755))
	}
	// Taking a rule off that is not there fails, which ends the clean-up. REFUSE makes one kind of rule fail.
	firewall := `echo "$(basename "$0") $*" >>"$LOG"
case "$*" in
  *" -D "*) exit 1 ;;
  *" -S "*) [ -n "$APPLIED" ] ;;
  *) [ -z "$REFUSE" ] || [[ "$*" != *"$REFUSE"* ]] ;;
esac`
	stand("iptables", firewall)
	stand("ip6tables", firewall)
	stand("ip", `echo "10.59.87.20 lladdr 02:00:00:00:00:20 REACHABLE"`)
	conf := filepath.Join(root, "conf")
	require.NoError(t, os.WriteFile(conf, []byte("ACCESS=off\n"), 0o644))
	access := func(environment, input string, arguments ...string) (string, error) {
		require.NoError(t, os.WriteFile(filepath.Join(root, "log"), nil, 0o644))
		command := exec.Command("bash", append([]string{"sbin/galaxia-sc-access"}, arguments...)...)
		command.Env = append(os.Environ(), "PATH="+root+":"+os.Getenv("PATH"), "LOG="+filepath.Join(root, "log"),
			"GALAXIA_SC_CONF="+conf, "GALAXIA_SC_ACCESS_LIST="+filepath.Join(root, "list"), "GALAXIA_SC_TRIAL=1", environment)
		command.Stdin = strings.NewReader(input)
		output, err := command.CombinedOutput()
		return string(output), err
	}

	output, err := access("", "KEEP\n", "on")
	assert.Error(t, err)
	assert.Contains(t, output, "The list is empty")
	for _, device := range []string{"00-11-22-33-44", "10.59.87.99", "zz:11:22:33:44:55", "ff:ff:ff:ff:ff:ff"} {
		output, err = access("", "", "add", "laptop", device)
		assert.Error(t, err, "%s: %s", device, output)
	}
	_, err = access("", "", "add", "lap top", "10.59.87.20")
	assert.Error(t, err)
	output, err = access("", "", "add", "laptop", "10.59.87.20")
	require.NoError(t, err, output)
	output, err = access("", "", "add", "tablet", "0A-11-22-33-44-55")
	require.NoError(t, err, output)
	assert.Equal(t, "02:00:00:00:00:20 laptop\n0a:11:22:33:44:55 tablet\n", read(t, root, "list"))
	assert.NotContains(t, read(t, root, "log"), "ACCEPT", "it is off, so nothing changes yet")

	output, err = access("", "", "on")
	assert.Error(t, err)
	assert.Contains(t, output, "off again")
	assert.Equal(t, "ACCESS=off\n", read(t, root, "conf"))

	output, err = access("REFUSE=conntrack", "KEEP\n", "on")
	assert.Error(t, err)
	assert.Contains(t, output, "Nothing is blocked")
	assert.Equal(t, "ACCESS=off\n", read(t, root, "conf"))

	output, err = access("", "KEEP\n", "on")
	require.NoError(t, err, output)
	assert.Equal(t, "ACCESS=on\n", read(t, root, "conf"))
	for _, tool := range []string{"iptables", "ip6tables"} {
		assert.Contains(t, read(t, root, "log"), tool+" -w -A GALAXIA_ACCESS -m mac --mac-source 0a:11:22:33:44:55 -j ACCEPT\n")
		assert.Contains(t, read(t, root, "log"), tool+" -w -I INPUT 1 -i eth0 -j GALAXIA_ACCESS\n")
	}

	output, err = access("APPLIED=1", "", "report", "10.59.87.20")
	require.NoError(t, err, output)
	assert.Equal(t, "access on\napplied yes\nyou 02:00:00:00:00:20\ndevice 02:00:00:00:00:20 laptop\n"+
		"device 0a:11:22:33:44:55 tablet\nnear 02:00:00:00:00:20 10.59.87.20\n", output)
	output, err = access("", "", "report")
	require.NoError(t, err, output)
	assert.Contains(t, output, "applied no\ndevice ", "no address, or one from behind a router: no \"you\"")

	output, err = access("APPLIED=1", "", "remove", "tablet")
	require.NoError(t, err, output)
	assert.NotContains(t, read(t, root, "log"), "0a:11:22:33:44:55")
	output, err = access("APPLIED=1", "", "remove", "laptop")
	assert.Error(t, err)
	assert.Contains(t, output, "last device")

	_, err = access("", "", "--start")
	require.NoError(t, err)
	assert.Contains(t, read(t, root, "log"), "--mac-source 02:00:00:00:00:20", "it holds after a restart")
}
