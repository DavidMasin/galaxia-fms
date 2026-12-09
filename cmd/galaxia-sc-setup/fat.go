package main

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"
	"unicode/utf16"
)

// The little of the FAT file system that preparing a card image needs: find and read a file, replace one, and
// add files with short lower-case names to the root folder or to a folder made here. FAT16 and FAT32, which is
// what a Raspberry Pi's boot partition is.

type disk interface {
	io.ReaderAt
	io.WriterAt
}

type fatVolume struct {
	disk        disk
	base        int64 // Where the partition starts on the disk.
	clusterSize int64
	fatStart    int64 // The offsets below are from base.
	fatBytes    int64
	fatCount    int
	rootStart   int64 // FAT16: the root folder's fixed place.
	rootBytes   int64
	rootCluster uint32 // FAT32: the root folder's first cluster.
	dataStart   int64  // Where cluster 2 starts.
	clusters    uint32
	bits        int
	infoSector  int64 // FAT32: the sector that caches the free space, 0 if none.
	sectorSize  int64
	table       []uint32
}

// A folder is the root of a FAT16 volume (a fixed area) or a chain of clusters.
type fatFolder struct {
	fixedRoot bool
	first     uint32
}

type fatEntry struct {
	name      string // The long name when there is one, else the short name.
	short     string
	directory bool
	first     uint32
	size      uint32
	position  int64 // Of its 32-byte record within the folder.
}

const (
	fatRecord         = 32
	fatAttrDirectory  = 0x10
	fatAttrArchive    = 0x20
	fatAttrVolume     = 0x08
	fatAttrLongName   = 0x0f
	fatLowerCaseFlags = 0x18 // Base and extension are shown in lower case.
)

var le = binary.LittleEndian

func openFat(d disk, base int64) (*fatVolume, error) {
	boot := make([]byte, 512)
	if _, err := d.ReadAt(boot, base); err != nil {
		return nil, err
	}
	if boot[510] != 0x55 || boot[511] != 0xaa {
		return nil, errors.New("not a FAT volume: no boot signature")
	}
	sectorSize := int64(le.Uint16(boot[11:]))
	perCluster := int64(boot[13])
	reserved := int64(le.Uint16(boot[14:]))
	fatCount := int(boot[16])
	rootEntries := int64(le.Uint16(boot[17:]))
	total := int64(le.Uint16(boot[19:]))
	if total == 0 {
		total = int64(le.Uint32(boot[32:]))
	}
	fatSectors := int64(le.Uint16(boot[22:]))
	if fatSectors == 0 {
		fatSectors = int64(le.Uint32(boot[36:]))
	}
	switch sectorSize {
	case 512, 1024, 2048, 4096:
	default:
		return nil, errors.New("not a FAT volume: odd sector size")
	}
	if perCluster == 0 || perCluster&(perCluster-1) != 0 || fatCount < 1 || fatCount > 2 || reserved == 0 ||
		fatSectors == 0 {
		return nil, errors.New("not a FAT volume")
	}
	rootSectors := (rootEntries*fatRecord + sectorSize - 1) / sectorSize
	dataSectors := total - reserved - int64(fatCount)*fatSectors - rootSectors
	if dataSectors <= 0 {
		return nil, errors.New("not a FAT volume: no room for files")
	}
	volume := &fatVolume{
		disk:        d,
		base:        base,
		sectorSize:  sectorSize,
		clusterSize: perCluster * sectorSize,
		fatStart:    reserved * sectorSize,
		fatBytes:    fatSectors * sectorSize,
		fatCount:    fatCount,
		rootStart:   (reserved + int64(fatCount)*fatSectors) * sectorSize,
		rootBytes:   rootSectors * sectorSize,
		clusters:    uint32(dataSectors / perCluster),
	}
	volume.dataStart = volume.rootStart + volume.rootBytes
	switch {
	case volume.clusters < 4085:
		return nil, errors.New("a FAT12 volume, which is too small to be a Raspberry Pi's boot partition")
	case volume.clusters < 65525:
		volume.bits = 16
	default:
		volume.bits = 32
		volume.rootCluster = le.Uint32(boot[44:])
		volume.infoSector = int64(le.Uint16(boot[48:]))
	}

	width := int64(volume.bits / 8)
	if (int64(volume.clusters)+2)*width > volume.fatBytes {
		return nil, errors.New("not a FAT volume: its table is too short")
	}
	raw := make([]byte, volume.fatBytes)
	if _, err := d.ReadAt(raw, base+volume.fatStart); err != nil {
		return nil, err
	}
	volume.table = make([]uint32, volume.clusters+2)
	for i := range volume.table {
		if volume.bits == 16 {
			volume.table[i] = uint32(le.Uint16(raw[int64(i)*2:]))
		} else {
			volume.table[i] = le.Uint32(raw[int64(i)*4:])
		}
	}
	return volume, nil
}

func (volume *fatVolume) root() fatFolder {
	if volume.bits == 32 {
		return fatFolder{first: volume.rootCluster}
	}
	return fatFolder{fixedRoot: true}
}

// next returns the cluster after c in its chain, and false at the end.
func (volume *fatVolume) next(c uint32) (uint32, bool) {
	value := volume.table[c]
	if volume.bits == 32 {
		value &= 0x0fffffff
		return value, value >= 2 && value < 0x0ffffff7
	}
	return value, value >= 2 && value < 0xfff7
}

func (volume *fatVolume) setNext(c uint32, value uint32) {
	if volume.bits == 32 {
		// The top four bits are not part of the number and are kept as they are.
		volume.table[c] = volume.table[c]&0xf0000000 | value&0x0fffffff
	} else {
		volume.table[c] = value & 0xffff
	}
}

func (volume *fatVolume) chain(first uint32) ([]uint32, error) {
	var list []uint32
	for c, ok := first, first >= 2; ok; c, ok = volume.next(c) {
		if c >= volume.clusters+2 || uint32(len(list)) > volume.clusters {
			return nil, errors.New("the FAT volume is damaged: a file's clusters lead nowhere")
		}
		list = append(list, c)
	}
	return list, nil
}

func (volume *fatVolume) clusterOffset(c uint32) int64 {
	return volume.base + volume.dataStart + int64(c-2)*volume.clusterSize
}

// allocate links count free clusters into a chain and returns the first.
func (volume *fatVolume) allocate(count int) (uint32, error) {
	var picked []uint32
	for c := uint32(2); c < volume.clusters+2 && len(picked) < count; c++ {
		value := volume.table[c]
		if volume.bits == 32 {
			value &= 0x0fffffff
		}
		if value == 0 {
			picked = append(picked, c)
		}
	}
	if len(picked) < count {
		return 0, errors.New("the boot partition is full")
	}
	for i, c := range picked {
		if i+1 < len(picked) {
			volume.setNext(c, picked[i+1])
		} else {
			volume.setNext(c, 0x0fffffff)
		}
	}
	return picked[0], nil
}

func (volume *fatVolume) release(first uint32) error {
	list, err := volume.chain(first)
	if err != nil {
		return err
	}
	for _, c := range list {
		volume.setNext(c, 0)
	}
	return nil
}

func (volume *fatVolume) readChain(first uint32) ([]byte, []uint32, error) {
	list, err := volume.chain(first)
	if err != nil {
		return nil, nil, err
	}
	data := make([]byte, int64(len(list))*volume.clusterSize)
	for i, c := range list {
		part := data[int64(i)*volume.clusterSize : int64(i+1)*volume.clusterSize]
		if _, err := volume.disk.ReadAt(part, volume.clusterOffset(c)); err != nil {
			return nil, nil, err
		}
	}
	return data, list, nil
}

// store writes data into a new chain, the rest of the last cluster zeroed, and returns its first cluster (0 for
// no data).
func (volume *fatVolume) store(data []byte) (uint32, error) {
	if len(data) == 0 {
		return 0, nil
	}
	count := (int64(len(data)) + volume.clusterSize - 1) / volume.clusterSize
	first, err := volume.allocate(int(count))
	if err != nil {
		return 0, err
	}
	padded := make([]byte, count*volume.clusterSize)
	copy(padded, data)
	list, _ := volume.chain(first)
	for i, c := range list {
		part := padded[int64(i)*volume.clusterSize : int64(i+1)*volume.clusterSize]
		if _, err := volume.disk.WriteAt(part, volume.clusterOffset(c)); err != nil {
			return 0, err
		}
	}
	return first, nil
}

// readFolder returns the folder's records and, for each cluster-sized (or whole, for the fixed root) piece,
// where it is on the disk.
func (volume *fatVolume) readFolder(folder fatFolder) ([]byte, func(position int64) int64, error) {
	if folder.fixedRoot {
		data := make([]byte, volume.rootBytes)
		_, err := volume.disk.ReadAt(data, volume.base+volume.rootStart)
		return data, func(position int64) int64 { return volume.base + volume.rootStart + position }, err
	}
	data, list, err := volume.readChain(folder.first)
	locate := func(position int64) int64 {
		return volume.clusterOffset(list[position/volume.clusterSize]) + position%volume.clusterSize
	}
	return data, locate, err
}

func (volume *fatVolume) list(folder fatFolder) ([]fatEntry, error) {
	data, _, err := volume.readFolder(folder)
	if err != nil {
		return nil, err
	}
	var entries []fatEntry
	var long []uint16
	for position := int64(0); position+fatRecord <= int64(len(data)); position += fatRecord {
		record := data[position : position+fatRecord]
		if record[0] == 0 {
			break
		}
		attributes := record[11]
		switch {
		case record[0] == 0xe5:
			long = nil
		case attributes&0x3f == fatAttrLongName:
			// A long name comes in pieces of 13 characters before its record, the last piece first.
			var piece []uint16
			for _, at := range []int{1, 3, 5, 7, 9, 14, 16, 18, 20, 22, 24, 28, 30} {
				piece = append(piece, le.Uint16(record[at:]))
			}
			long = append(piece, long...)
		case attributes&fatAttrVolume != 0:
			long = nil
		default:
			entry := fatEntry{
				short:     shortName(record),
				directory: attributes&fatAttrDirectory != 0,
				first:     uint32(le.Uint16(record[20:]))<<16 | uint32(le.Uint16(record[26:])),
				size:      le.Uint32(record[28:]),
				position:  position,
			}
			if volume.bits == 16 {
				entry.first &= 0xffff
			}
			entry.name = entry.short
			for i, unit := range long {
				if unit == 0 || unit == 0xffff {
					long = long[:i]
					break
				}
			}
			if len(long) > 0 {
				entry.name = string(utf16.Decode(long))
			}
			long = nil
			entries = append(entries, entry)
		}
	}
	return entries, nil
}

func shortName(record []byte) string {
	base := strings.TrimRight(string(record[0:8]), " ")
	extension := strings.TrimRight(string(record[8:11]), " ")
	if record[12]&0x08 != 0 {
		base = strings.ToLower(base)
	}
	if record[12]&0x10 != 0 {
		extension = strings.ToLower(extension)
	}
	if extension == "" {
		return base
	}
	return base + "." + extension
}

func (volume *fatVolume) find(folder fatFolder, name string) (*fatEntry, error) {
	entries, err := volume.list(folder)
	if err != nil {
		return nil, err
	}
	for _, entry := range entries {
		if strings.EqualFold(entry.name, name) || strings.EqualFold(entry.short, name) {
			return &entry, nil
		}
	}
	return nil, nil
}

func (volume *fatVolume) read(folder fatFolder, name string) ([]byte, error) {
	entry, err := volume.find(folder, name)
	if err != nil {
		return nil, err
	}
	if entry == nil || entry.directory {
		return nil, fmt.Errorf("%s is not on the boot partition", name)
	}
	data, _, err := volume.readChain(entry.first)
	if err != nil {
		return nil, err
	}
	if int64(entry.size) > int64(len(data)) {
		return nil, fmt.Errorf("the FAT volume is damaged: %s is longer than its clusters", name)
	}
	return data[:entry.size], nil
}

// encodeShortName turns a name such as "setup.txt" into the 11 bytes of a record. Only names that need no long
// name are taken: lower-case letters, digits, "-" and "_", at most 8 before the dot and 3 after.
func encodeShortName(name string) ([11]byte, error) {
	var encoded [11]byte
	copy(encoded[:], "           ")
	base, extension, _ := strings.Cut(name, ".")
	if base == "" || len(base) > 8 || len(extension) > 3 {
		return encoded, fmt.Errorf("%s is not a short file name", name)
	}
	for _, c := range base + extension {
		if !(c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '-' || c == '_') {
			return encoded, fmt.Errorf("%s is not a short file name", name)
		}
	}
	copy(encoded[0:8], strings.ToUpper(base))
	copy(encoded[8:11], strings.ToUpper(extension))
	return encoded, nil
}

func fatTime(t time.Time) (uint16, uint16) {
	year := t.Year()
	if year < 1980 {
		year = 1980
	}
	date := uint16((year-1980)<<9 | int(t.Month())<<5 | t.Day())
	clock := uint16(t.Hour()<<11 | t.Minute()<<5 | t.Second()/2)
	return date, clock
}

// put writes the record of name into folder, replacing the one it has or taking a free place.
func (volume *fatVolume) put(folder fatFolder, name string, attributes byte, first uint32, size uint32) error {
	data, locate, err := volume.readFolder(folder)
	if err != nil {
		return err
	}
	existing, err := volume.find(folder, name)
	if err != nil {
		return err
	}
	date, clock := fatTime(time.Now())
	stamp := func(record []byte) {
		le.PutUint16(record[20:], uint16(first>>16))
		le.PutUint16(record[26:], uint16(first))
		le.PutUint32(record[28:], size)
		le.PutUint16(record[22:], clock)
		le.PutUint16(record[24:], date)
		le.PutUint16(record[18:], date)
	}
	if existing != nil {
		record := data[existing.position : existing.position+fatRecord]
		stamp(record)
		_, err := volume.disk.WriteAt(record, locate(existing.position))
		return err
	}

	encoded, err := encodeShortName(name)
	if err != nil {
		return err
	}
	position := int64(-1)
	for at := int64(0); at+fatRecord <= int64(len(data)); at += fatRecord {
		if data[at] == 0 || data[at] == 0xe5 {
			position = at
			break
		}
	}
	if position < 0 {
		if folder.fixedRoot {
			return errors.New("the boot partition's root folder is full")
		}
		// Every place is taken: give the folder one more cluster.
		added, err := volume.allocate(1)
		if err != nil {
			return err
		}
		if _, err := volume.disk.WriteAt(make([]byte, volume.clusterSize), volume.clusterOffset(added)); err != nil {
			return err
		}
		list, err := volume.chain(folder.first)
		if err != nil {
			return err
		}
		volume.setNext(list[len(list)-1], added)
		position = int64(len(data))
		data = append(data, make([]byte, volume.clusterSize)...)
		list = append(list, added)
		locate = func(position int64) int64 {
			return volume.clusterOffset(list[position/volume.clusterSize]) + position%volume.clusterSize
		}
	}
	// A record that starts with 0 ends the list, so the one after a taken end must say so itself.
	if data[position] == 0 && position+2*fatRecord <= int64(len(data)) && data[position+fatRecord] != 0 {
		if _, err := volume.disk.WriteAt([]byte{0}, locate(position+fatRecord)); err != nil {
			return err
		}
	}
	record := make([]byte, fatRecord)
	copy(record, encoded[:])
	record[11] = attributes
	record[12] = fatLowerCaseFlags
	le.PutUint16(record[14:], clock)
	le.PutUint16(record[16:], date)
	stamp(record)
	_, err = volume.disk.WriteAt(record, locate(position))
	return err
}

// write stores a file in folder, replacing one of the same name.
func (volume *fatVolume) write(folder fatFolder, name string, content []byte) error {
	existing, err := volume.find(folder, name)
	if err != nil {
		return err
	}
	if existing != nil {
		if existing.directory {
			return fmt.Errorf("%s is a folder on the boot partition", name)
		}
		if err := volume.release(existing.first); err != nil {
			return err
		}
		// The record keeps the name the file already has there, long or short.
		name = existing.name
	}
	first, err := volume.store(content)
	if err != nil {
		return err
	}
	return volume.put(folder, name, fatAttrArchive, first, uint32(len(content)))
}

// makeFolder returns the folder called name in the root, making it when it is not there.
func (volume *fatVolume) makeFolder(name string) (fatFolder, error) {
	existing, err := volume.find(volume.root(), name)
	if err != nil {
		return fatFolder{}, err
	}
	if existing != nil {
		if !existing.directory {
			return fatFolder{}, fmt.Errorf("%s on the boot partition is a file, not a folder", name)
		}
		return fatFolder{first: existing.first}, nil
	}
	first, err := volume.allocate(1)
	if err != nil {
		return fatFolder{}, err
	}
	// A folder starts with records for itself and for its parent; the root as a parent is written as 0.
	content := make([]byte, volume.clusterSize)
	date, clock := fatTime(time.Now())
	for i, dots := range []string{".", ".."} {
		record := content[i*fatRecord : (i+1)*fatRecord]
		copy(record, "           ")
		copy(record, dots)
		record[11] = fatAttrDirectory
		le.PutUint16(record[22:], clock)
		le.PutUint16(record[24:], date)
		if i == 0 {
			le.PutUint16(record[20:], uint16(first>>16))
			le.PutUint16(record[26:], uint16(first))
		}
	}
	if _, err := volume.disk.WriteAt(content, volume.clusterOffset(first)); err != nil {
		return fatFolder{}, err
	}
	if err := volume.put(volume.root(), name, fatAttrDirectory, first, 0); err != nil {
		return fatFolder{}, err
	}
	return fatFolder{first: first}, nil
}

// flush writes the table of clusters back, to each of its copies, and the free space FAT32 keeps a note of.
func (volume *fatVolume) flush() error {
	raw := make([]byte, volume.fatBytes)
	if _, err := volume.disk.ReadAt(raw, volume.base+volume.fatStart); err != nil {
		return err
	}
	free := uint32(0)
	for i, value := range volume.table {
		if volume.bits == 16 {
			le.PutUint16(raw[i*2:], uint16(value))
		} else {
			le.PutUint32(raw[i*4:], value)
			value &= 0x0fffffff
		}
		if i >= 2 && value == 0 {
			free++
		}
	}
	for copyIndex := 0; copyIndex < volume.fatCount; copyIndex++ {
		offset := volume.base + volume.fatStart + int64(copyIndex)*volume.fatBytes
		if _, err := volume.disk.WriteAt(raw, offset); err != nil {
			return err
		}
	}
	if volume.infoSector == 0 {
		return nil
	}
	info := make([]byte, 512)
	offset := volume.base + volume.infoSector*volume.sectorSize
	if _, err := volume.disk.ReadAt(info, offset); err != nil {
		return err
	}
	if le.Uint32(info[0:]) != 0x41615252 || le.Uint32(info[484:]) != 0x61417272 {
		return nil
	}
	le.PutUint32(info[488:], free)
	le.PutUint32(info[492:], 0xffffffff) // No hint of where the next free cluster is.
	_, err := volume.disk.WriteAt(info, offset)
	return err
}
