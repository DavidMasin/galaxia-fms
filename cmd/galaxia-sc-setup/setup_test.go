package main

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"fmt"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/ulikunitz/xz"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const stockCmdline = "console=serial0,115200 console=tty1 root=PARTUUID=abcd-02 rootfstype=ext4 rootwait\n"

// formatFat writes an empty FAT volume of the given kind at offset in a file: the boot sector, the tables and,
// for FAT32, the root folder's first cluster.
func formatFat(t *testing.T, file *os.File, offset int64, bits int, clusters int) {
	const sector, perCluster, reserved = 512, 4, 32
	width := bits / 8
	fatSectors := ((clusters+2)*width + sector - 1) / sector
	rootEntries := 0
	if bits == 16 {
		rootEntries = 512
	}
	rootSectors := rootEntries * 32 / sector
	total := reserved + 2*fatSectors + rootSectors + clusters*perCluster

	boot := make([]byte, sector)
	copy(boot, []byte{0xeb, 0x58, 0x90})
	copy(boot[3:], "MSWIN4.1")
	le.PutUint16(boot[11:], sector)
	boot[13] = perCluster
	le.PutUint16(boot[14:], reserved)
	boot[16] = 2
	le.PutUint16(boot[17:], uint16(rootEntries))
	boot[21] = 0xf8
	le.PutUint32(boot[32:], uint32(total))
	table := make([]byte, fatSectors*sector)
	if bits == 16 {
		le.PutUint16(boot[22:], uint16(fatSectors))
		boot[38] = 0x29
		copy(boot[43:], "NO NAME    FAT16   ")
		le.PutUint16(table[0:], 0xfff8)
		le.PutUint16(table[2:], 0xffff)
	} else {
		le.PutUint32(boot[36:], uint32(fatSectors))
		le.PutUint32(boot[44:], 2)
		le.PutUint16(boot[48:], 1)
		le.PutUint16(boot[50:], 6)
		boot[66] = 0x29
		copy(boot[71:], "NO NAME    FAT32   ")
		le.PutUint32(table[0:], 0x0ffffff8)
		le.PutUint32(table[4:], 0x0fffffff)
		le.PutUint32(table[8:], 0x0fffffff)
		info := make([]byte, sector)
		le.PutUint32(info[0:], 0x41615252)
		le.PutUint32(info[484:], 0x61417272)
		le.PutUint32(info[488:], uint32(clusters-1))
		le.PutUint32(info[492:], 3)
		info[510], info[511] = 0x55, 0xaa
		_, err := file.WriteAt(info, offset+sector)
		require.NoError(t, err)
	}
	boot[510], boot[511] = 0x55, 0xaa
	_, err := file.WriteAt(boot, offset)
	require.NoError(t, err)
	if bits == 32 {
		_, err = file.WriteAt(boot, offset+6*sector)
		require.NoError(t, err)
	}
	for copyIndex := 0; copyIndex < 2; copyIndex++ {
		_, err = file.WriteAt(table, offset+int64(reserved+copyIndex*fatSectors)*sector)
		require.NoError(t, err)
	}
	require.NoError(t, file.Truncate(offset+int64(total)*sector))
}

// newVolume makes a FAT volume in a file of its own with the two files every Raspberry Pi boot partition has.
func newVolume(t *testing.T, bits int, clusters int) (*fatVolume, *os.File) {
	file, err := os.Create(filepath.Join(t.TempDir(), "boot.fat"))
	require.NoError(t, err)
	t.Cleanup(func() { file.Close() })
	formatFat(t, file, 0, bits, clusters)
	volume, err := openFat(file, 0)
	require.NoError(t, err)
	require.Equal(t, bits, volume.bits)
	require.NoError(t, volume.write(volume.root(), "cmdline.txt", []byte(stockCmdline)))
	require.NoError(t, volume.write(volume.root(), "config.txt", []byte("arm_64bit=1\n")))
	require.NoError(t, volume.flush())
	return volume, file
}

// fsck has the system's own checker look at the volume, where there is one.
func fsck(t *testing.T, file *os.File) {
	checker, err := exec.LookPath("fsck.fat")
	if err != nil {
		t.Log("fsck.fat is not installed: the volume is only read back with this program's own code")
		return
	}
	require.NoError(t, file.Sync())
	output, err := exec.Command(checker, "-n", file.Name()).CombinedOutput()
	assert.NoError(t, err, string(output))
}

func pattern(size int, seed byte) []byte {
	content := make([]byte, size)
	for i := range content {
		content[i] = byte(i)*7 + seed
	}
	return content
}

func TestFatFilesAreWrittenReplacedAndReadBack(t *testing.T) {
	for _, bits := range []int{16, 32} {
		t.Run(fmt.Sprint("FAT", bits), func(t *testing.T) {
			clusters := 6000
			if bits == 32 {
				clusters = 70000
			}
			volume, file := newVolume(t, bits, clusters)
			folder, err := volume.makeFolder("galaxia")
			require.NoError(t, err)
			big := pattern(3_000_000, 1)
			require.NoError(t, volume.write(folder, "kit.tgz", big))
			require.NoError(t, volume.write(folder, "setup.sh", []byte("echo hello\n")))
			require.NoError(t, volume.write(folder, "empty.txt", nil))
			// Shorter, longer and the same again.
			require.NoError(t, volume.write(volume.root(), "cmdline.txt", []byte("short\n")))
			longer := pattern(5000, 2)
			require.NoError(t, volume.write(volume.root(), "CMDLINE.TXT", longer))
			require.NoError(t, volume.write(folder, "kit.tgz", pattern(1_000_000, 3)))
			require.NoError(t, volume.write(folder, "kit.tgz", big))
			require.NoError(t, volume.flush())

			// Everything is read from the disk again.
			volume, err = openFat(file, 0)
			require.NoError(t, err)
			folder, err = volume.makeFolder("GALAXIA")
			require.NoError(t, err)
			read, err := volume.read(folder, "kit.tgz")
			require.NoError(t, err)
			assert.True(t, bytes.Equal(big, read))
			read, err = volume.read(folder, "setup.sh")
			require.NoError(t, err)
			assert.Equal(t, "echo hello\n", string(read))
			read, err = volume.read(folder, "empty.txt")
			require.NoError(t, err)
			assert.Empty(t, read)
			read, err = volume.read(volume.root(), "cmdline.txt")
			require.NoError(t, err)
			assert.True(t, bytes.Equal(longer, read))
			read, err = volume.read(volume.root(), "config.txt")
			require.NoError(t, err)
			assert.Equal(t, "arm_64bit=1\n", string(read))
			_, err = volume.read(volume.root(), "missing.txt")
			assert.Error(t, err)

			entries, err := volume.list(volume.root())
			require.NoError(t, err)
			var names []string
			for _, entry := range entries {
				names = append(names, entry.name)
			}
			assert.Equal(t, []string{"cmdline.txt", "config.txt", "galaxia"}, names)
			fsck(t, file)
		})
	}
}

func TestFatFolderGrowsAndAFullVolumeSaysSo(t *testing.T) {
	volume, file := newVolume(t, 32, 70000)
	folder, err := volume.makeFolder("galaxia")
	require.NoError(t, err)
	// A cluster of 2048 bytes holds 64 records, so this needs several.
	for i := 0; i < 300; i++ {
		require.NoError(t, volume.write(folder, fmt.Sprintf("f%d.txt", i), []byte(fmt.Sprint(i))))
	}
	require.NoError(t, volume.flush())
	entries, err := volume.list(folder)
	require.NoError(t, err)
	assert.Len(t, entries, 302) // With "." and "..".
	read, err := volume.read(folder, "f299.txt")
	require.NoError(t, err)
	assert.Equal(t, "299", string(read))
	fsck(t, file)

	assert.ErrorContains(t, volume.write(folder, "huge.bin", make([]byte, 70000*2048)), "full")
	assert.Error(t, volume.write(folder, "a long name.txt", nil))
	assert.Error(t, volume.write(folder, "Upper.txt", nil))
}

func TestFat16RootFolderIsFixed(t *testing.T) {
	volume, file := newVolume(t, 16, 6000)
	for i := 0; i < 510; i++ {
		require.NoError(t, volume.write(volume.root(), fmt.Sprintf("f%d.txt", i), nil))
	}
	assert.ErrorContains(t, volume.write(volume.root(), "more.txt", nil), "full")
	require.NoError(t, volume.flush())
	fsck(t, file)
}

// newImage makes a disk image with a partition table and a boot partition at sector 8192, as an SD card has.
func newImage(t *testing.T, gpt bool) string {
	path := filepath.Join(t.TempDir(), "systemcore.img")
	file, err := os.Create(path)
	require.NoError(t, err)
	defer file.Close()
	const start = 8192 * 512
	formatFat(t, file, start, 32, 70000)
	table := make([]byte, 512)
	table[510], table[511] = 0x55, 0xaa
	if gpt {
		table[446+4] = 0xee
		le.PutUint32(table[446+8:], 1)
		header := make([]byte, 512)
		copy(header, "EFI PART")
		le.PutUint64(header[72:], 2)
		le.PutUint32(header[80:], 4)
		le.PutUint32(header[84:], 128)
		_, err = file.WriteAt(header, 512)
		require.NoError(t, err)
		entry := make([]byte, 128)
		entry[0] = 1
		le.PutUint64(entry[32:], 8192)
		_, err = file.WriteAt(entry, 2*512)
		require.NoError(t, err)
	} else {
		table[446+4] = 0x0c
		le.PutUint32(table[446+8:], 8192)
		// A second partition that is no FAT volume, like the root file system.
		table[462+4] = 0x83
		le.PutUint32(table[462+8:], 4096)
	}
	_, err = file.WriteAt(table, 0)
	require.NoError(t, err)
	volume, err := openFat(file, start)
	require.NoError(t, err)
	require.NoError(t, volume.write(volume.root(), "cmdline.txt", []byte(stockCmdline)))
	require.NoError(t, volume.write(volume.root(), "config.txt", []byte("arm_64bit=1\n")))
	require.NoError(t, volume.flush())
	return path
}

var testAnswers = answers{team: 5987, hat: true, oscillator: 8000000, voltage: "auto"}

func TestAnImageIsPreparedInACopy(t *testing.T) {
	for _, gpt := range []bool{false, true} {
		image := newImage(t, gpt)
		before, err := os.ReadFile(image)
		require.NoError(t, err)
		out := filepath.Join(t.TempDir(), "out.img")
		require.NoError(t, copyImage(image, out))
		v, err := openImage(out)
		require.NoError(t, err)
		remarks, err := prepare(v, testAnswers, []byte("the kit"), []byte("the script"), nil)
		require.NoError(t, err)
		assert.Empty(t, remarks)
		require.NoError(t, v.Close())

		after, err := os.ReadFile(image)
		require.NoError(t, err)
		assert.True(t, bytes.Equal(before, after), "the original image must not change")
		v, err = openImage(out)
		require.NoError(t, err)
		cmdline, err := v.ReadFile("cmdline.txt")
		require.NoError(t, err)
		assert.Equal(t, strings.TrimSpace(stockCmdline)+" "+firstRunWords(stockCmdline, 1)+"\n", string(cmdline))
		kit, err := v.ReadFile("galaxia/kit.tgz")
		require.NoError(t, err)
		assert.Equal(t, "the kit", string(kit))
		script, err := v.ReadFile("galaxia/setup.sh")
		require.NoError(t, err)
		assert.Equal(t, "the script", string(script))
		answersText, err := v.ReadFile("galaxia/setup.txt")
		require.NoError(t, err)
		assert.Contains(t, string(answersText), "\nTEAM=5987\n")
		assert.Contains(t, string(answersText), "\nHAT=yes\nHAT_OSCILLATOR=8000000\n")
		require.NoError(t, v.Close())
	}
}

func TestAnImageWithoutABootPartitionIsRefused(t *testing.T) {
	path := filepath.Join(t.TempDir(), "other.img")
	require.NoError(t, os.WriteFile(path, make([]byte, 1<<20), 0o644))
	_, err := openImage(path)
	assert.ErrorContains(t, err, "no Raspberry Pi boot partition")
}

func TestPackedImagesAreUnpacked(t *testing.T) {
	content := pattern(100_000, 9)
	folder := t.TempDir()
	var packed bytes.Buffer
	gz := gzip.NewWriter(&packed)
	gz.Write(content)
	require.NoError(t, gz.Close())
	require.NoError(t, os.WriteFile(filepath.Join(folder, "a.img.gz"), packed.Bytes(), 0o644))
	packed.Reset()
	xzWriter, err := xz.NewWriter(&packed)
	require.NoError(t, err)
	xzWriter.Write(content)
	require.NoError(t, xzWriter.Close())
	require.NoError(t, os.WriteFile(filepath.Join(folder, "a.img.xz"), packed.Bytes(), 0o644))
	packed.Reset()
	archive := zip.NewWriter(&packed)
	note, _ := archive.Create("readme.txt")
	note.Write([]byte("small"))
	inside, _ := archive.Create("a.img")
	inside.Write(content)
	require.NoError(t, archive.Close())
	require.NoError(t, os.WriteFile(filepath.Join(folder, "a.zip"), packed.Bytes(), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(folder, "a.img"), content, 0o644))

	for _, name := range []string{"a.img", "a.img.gz", "a.img.xz", "a.zip"} {
		out := filepath.Join(folder, "out.img")
		require.NoError(t, copyImage(filepath.Join(folder, name), out), name)
		unpacked, err := os.ReadFile(out)
		require.NoError(t, err)
		assert.True(t, bytes.Equal(content, unpacked), name)
	}
	assert.Equal(t, filepath.Join("x", "systemcore.team254.img"),
		defaultOutput(filepath.Join("x", "systemcore.img.xz"), 254))
	assert.Equal(t, "SC.team5987.img", defaultOutput("SC.zip", 5987))
}

func TestACardIsPreparedOnceHoweverOftenItIsRun(t *testing.T) {
	card := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(card, "cmdline.txt"), []byte(stockCmdline), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(card, "config.txt"), nil, 0o644))
	assert.True(t, isBootPartition(card))
	assert.False(t, isBootPartition(t.TempDir()))

	v := folderVolume{root: card}
	for _, team := range []int{254, 5987} {
		a := testAnswers
		a.team, a.hat = team, team != 254
		_, err := prepare(v, a, []byte("kit"), []byte("script"), nil)
		require.NoError(t, err)
	}
	cmdline, err := os.ReadFile(filepath.Join(card, "cmdline.txt"))
	require.NoError(t, err)
	assert.Equal(t, strings.TrimSpace(stockCmdline)+" "+firstRunWords(stockCmdline, 0)+"\n", string(cmdline))
	answersText, err := os.ReadFile(filepath.Join(card, "galaxia", "setup.txt"))
	require.NoError(t, err)
	assert.Contains(t, string(answersText), "\nTEAM=5987\n")
	assert.Contains(t, string(answersText), "\nHAT=yes\n")
}

func TestACardThatStartsSomethingElseIsRefused(t *testing.T) {
	card := t.TempDir()
	v := folderVolume{root: card}
	_, err := prepare(v, testAnswers, nil, nil, nil)
	assert.ErrorContains(t, err, "not a Raspberry Pi boot partition")

	other := "console=tty1 systemd.unit=rescue.target\n"
	require.NoError(t, os.WriteFile(filepath.Join(card, "cmdline.txt"), []byte(other), 0o644))
	_, err = prepare(v, testAnswers, nil, nil, nil)
	assert.ErrorContains(t, err, "already tells the system")
	unchanged, _ := os.ReadFile(filepath.Join(card, "cmdline.txt"))
	assert.Equal(t, other, string(unchanged))
	assert.NoFileExists(t, filepath.Join(card, "galaxia", "kit.tgz"))
}

func TestTheVoltageProgramMustBeForThePi(t *testing.T) {
	folder := t.TempDir()
	wrong := filepath.Join(folder, "wrong")
	require.NoError(t, os.WriteFile(wrong, []byte("MZ this is a Windows program"), 0o644))
	_, err := findAgent(wrong)
	assert.ErrorContains(t, err, "linux/arm64")

	right := filepath.Join(folder, "right")
	elf := make([]byte, 64)
	copy(elf, "\x7fELF")
	le.PutUint16(elf[18:], 183)
	require.NoError(t, os.WriteFile(right, elf, 0o644))
	agent, err := findAgent(right)
	require.NoError(t, err)
	assert.Len(t, agent, 64)
}

func TestTheFirstRunCommandFindsTheBootPartition(t *testing.T) {
	// The SystemCore image: the boot partition is not mounted, and its number is known from the image.
	systemcore := "root=/dev/mmcblk0p5 rootwait console=tty1"
	assert.Equal(t, "/dev/mmcblk0p", cardDevice(systemcore))
	words := firstRunWords(systemcore, 2)
	assert.Contains(t, words, `systemd.run="/bin/bash -c '. /boot/firmware/galaxia/setup.sh || . /boot/galaxia/setup.sh `+
		`|| mount /dev/mmcblk0p2 /mnt && . /mnt/galaxia/setup.sh'" `)
	assert.NotContains(t, words, "$")
	assert.NotContains(t, words, ";")
	assert.Empty(t, firstRunPattern.ReplaceAllString(" "+words, ""))

	// A card prepared in place: the number is not known, so the first partitions are tried in turn.
	words = firstRunWords(systemcore, 0)
	for _, n := range []int{1, 2, 3} {
		assert.Contains(t, words, fmt.Sprintf("|| mount /dev/mmcblk0p%d /mnt && . /mnt/galaxia/setup.sh", n))
	}

	assert.Equal(t, "/dev/sda", cardDevice("console=tty1 root=/dev/sda2 rootwait"))
	// Raspberry Pi OS names the root partition another way, and mounts the boot partition itself.
	assert.Empty(t, cardDevice(stockCmdline))
	assert.NotContains(t, firstRunWords(stockCmdline, 1), "mount")
}

// makeIpk packs files the way CTRE's canivore-usb package is packed: an ar archive with data.tar.gz in it.
func makeIpk(t *testing.T, files map[string]string) []byte {
	var data bytes.Buffer
	compressor := gzip.NewWriter(&data)
	archive := tar.NewWriter(compressor)
	for name, content := range files {
		require.NoError(t, archive.WriteHeader(&tar.Header{Name: name, Mode: 0o644, Size: int64(len(content))}))
		_, err := archive.Write([]byte(content))
		require.NoError(t, err)
	}
	require.NoError(t, archive.Close())
	require.NoError(t, compressor.Close())
	ipk := bytes.NewBufferString("!<arch>\n")
	for _, member := range []struct {
		name    string
		content []byte
	}{{"debian-binary", []byte("2.0\n")}, {"control.tar.gz", []byte("odd")}, {"data.tar.gz", data.Bytes()}} {
		fmt.Fprintf(ipk, "%-16s%-12s%-6s%-6s%-8s%-10d`\n", member.name, "0", "0", "0", "100644", len(member.content))
		ipk.Write(member.content)
		if len(member.content)%2 == 1 {
			ipk.WriteByte('\n')
		}
	}
	return ipk.Bytes()
}

func TestTheCanivoreDriverIsTakenFromCtresPackage(t *testing.T) {
	ipk := makeIpk(t, map[string]string{
		"./usr/bin/caniv": "program",
		"./usr/src/canivore-usb-1.18/canivore-usb.ko": "\x7fELF...\x00vermagic=6.12.112-v8-16k SMP preempt_rt " +
			"mod_unload\x00name=canivore_usb\x00",
	})
	files, kernel, err := canivoreDriver(ipk)
	require.NoError(t, err)
	assert.Equal(t, "6.12.112-v8-16k", kernel)
	unpacked, err := gzip.NewReader(bytes.NewReader(files))
	require.NoError(t, err)
	_, err = tar.NewReader(unpacked).Next()
	assert.NoError(t, err)

	_, _, err = canivoreDriver(makeIpk(t, map[string]string{"./usr/bin/caniv": "program"}))
	assert.ErrorContains(t, err, "no canivore-usb.ko")
	_, _, err = canivoreDriver([]byte("<html>not found</html>"))
	assert.ErrorContains(t, err, "not an .ipk")
}

func TestTheCanivoreDriverGoesOnTheCardWithItsKernel(t *testing.T) {
	v := folderVolume{root: t.TempDir()}
	require.NoError(t, v.WriteFile(cmdlineFile, []byte(stockCmdline)))
	a := testAnswers
	a.canivoreKernel = "6.12.112-v8-16k"
	_, err := prepare(v, a, []byte("kit"), []byte("script"), []byte("driver"))
	require.NoError(t, err)
	driver, err := v.ReadFile(cardCanivore)
	require.NoError(t, err)
	assert.Equal(t, "driver", string(driver))
	settings, err := v.ReadFile(cardAnswers)
	require.NoError(t, err)
	assert.Contains(t, string(settings), "\nCANIVORE_KERNEL=6.12.112-v8-16k\n")
}

func TestAnImageIsWrittenToTheCardAndCheckedBack(t *testing.T) {
	folder := t.TempDir()
	// Not a whole number of sectors or chunks, with the partition table in its first sector.
	image := make([]byte, flashChunk+flashHead+1234)
	for i := range image {
		image[i] = byte(i * 7)
	}
	image[510], image[511] = 0x55, 0xaa
	imagePath := filepath.Join(folder, "prepared.img")
	require.NoError(t, os.WriteFile(imagePath, image, 0o644))
	card, err := os.Create(filepath.Join(folder, "card"))
	require.NoError(t, err)
	defer card.Close()
	require.NoError(t, card.Truncate(16<<20))

	require.NoError(t, writeImage(card, imagePath))
	written := make([]byte, len(image)+600)
	_, err = card.ReadAt(written, 0)
	require.NoError(t, err)
	assert.True(t, bytes.Equal(image, written[:len(image)]))
	assert.Equal(t, make([]byte, 600), written[len(image):], "the last sector is padded with zeros")
}

func TestTheOsBuildGoesWithTheImage(t *testing.T) {
	for _, test := range []struct{ version, image, want string }{
		{"", "", "2027.1.1"},
		{"2027.0.0-beta17", "", "2027.0.0-beta17"},
		{"", "/cards/limelightsystemcorebetacm5-limelightosr-2027.0.0-beta17.zip", "2027.0.0-beta17"},
		{"", "/2027.0.0-beta17/my.img", "2027.1.1"},
		{"2027.1.1", "limelightosr-2027.0.0-beta17.zip", "2027.1.1"},
	} {
		build, err := chooseBuild(test.version, test.image)
		assert.NoError(t, err)
		assert.Equal(t, test.want, build.version, "%+v", test)
	}
	_, err := chooseBuild("2026", "")
	assert.ErrorContains(t, err, "2027.1.1, 2027.0.0-beta17")
}
