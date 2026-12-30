package camera

import (
	"cmp"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"time"
)

// A part of a recording, saved as a clip of its own: the same pictures, not encoded again, with the marks and the robot's
// values of that time.

const (
	longestCut = 10 * time.Minute
	// The table of a finished film of three hours, at 60 pictures a second, is well below this.
	maxTableBytes = 64 << 20
)

// readFinished lists the pictures of a film that finishVideo wrote.
func readFinished(file *os.File) (moov []byte, samples []sample, err error) {
	info, err := file.Stat()
	if err != nil {
		return nil, nil, err
	}
	for at := int64(0); at+8 <= info.Size() && moov == nil; {
		var header [8]byte
		if _, err := file.ReadAt(header[:], at); err != nil {
			return nil, nil, err
		}
		size := int64(binary.BigEndian.Uint32(header[:4]))
		if size < 8 || at+size > info.Size() {
			return nil, nil, errNotVideo
		}
		if string(header[4:]) == "moov" {
			if size > maxTableBytes {
				return nil, nil, errNotVideo
			}
			moov = make([]byte, size-8)
			if _, err := file.ReadAt(moov, at+8); err != nil {
				return nil, nil, err
			}
		}
		at += size
	}
	table := boxAt(moov, "trak", "mdia", "minf", "stbl")
	sizes, offsets, whole := fields{data: boxAt(table, "stsz")}, fields{data: boxAt(table, "co64")},
		fields{data: boxAt(table, "stss")}
	sizes.skip(8)
	count := sizes.uint32()
	offsets.skip(4)
	pieces := offsets.uint32()
	offset := int64(offsets.uint32())<<32 | int64(offsets.uint32())
	// Everything is in one piece, as sampleTable has it. That is not so in films from elsewhere.
	if sizes.short || offsets.short || pieces != 1 || int64(count)*4 != int64(len(sizes.data)) {
		return nil, nil, errNotVideo
	}
	samples = make([]sample, count)
	for i := range samples {
		samples[i].offset, samples[i].size = offset, sizes.uint32()
		offset += int64(samples[i].size)
	}
	if offset > info.Size() {
		return nil, nil, errNotVideo
	}
	whole.skip(4)
	for range whole.uint32() {
		number := whole.uint32()
		if whole.short || number < 1 || number > count {
			return nil, nil, errNotVideo
		}
		samples[number-1].sync = true
	}
	for kind, take := range map[string]func(*sample, uint32){
		"stts": func(picture *sample, value uint32) { picture.duration = value },
		"ctts": func(picture *sample, value uint32) { picture.shift = int32(value) },
	} {
		runs := fields{data: boxAt(table, kind)}
		if runs.data == nil && kind == "ctts" {
			continue
		}
		runs.skip(4)
		at := uint32(0)
		for range runs.uint32() {
			many, value := runs.uint32(), runs.uint32()
			if runs.short || many > count-at {
				return nil, nil, errNotVideo
			}
			for range many {
				take(&samples[at], value)
				at++
			}
		}
		if at != count {
			return nil, nil, errNotVideo
		}
	}
	return moov, samples, nil
}

// cutVideo writes what a finished film shows between two moments, in seconds since its start. It can only begin at a
// whole picture, so it begins a little earlier; began says where.
func cutVideo(from, to string, start, end float64) (saved savedVideo, began float64, err error) {
	source, err := os.Open(from)
	if err != nil {
		return saved, 0, err
	}
	defer source.Close()
	moov, samples, err := readFinished(source)
	if err != nil {
		return saved, 0, err
	}
	scale := float64(timescale(boxAt(moov, "trak", "mdia", "mdhd")))
	if scale == 0 {
		return saved, 0, errNotVideo
	}
	first, last, at := -1, 0, 0.0
	for i, picture := range samples {
		if picture.sync && (at <= start || first < 0) {
			first, began = i, at
		}
		if at < end {
			last = i + 1
		}
		at += float64(picture.duration) / scale
	}
	if first < 0 || last <= first || start >= at {
		return saved, 0, errors.New("there are no pictures of that time")
	}
	saved, err = writeVideo(source, moov, samples[first:last], to)
	return saved, began, err
}

// Cut saves a part of a finished recording, in seconds since its start, as a clip. The clip is in the list at once, and
// its films are written in the background. With no cameras named it has the films of all.
func (recorder *Recorder) Cut(id string, from, to float64, name string, cameras ...string) (Recording, error) {
	clip, _, err := recorder.cut(id, from, to, name, cameras, "")
	return clip, err
}

// cut is Cut, with a channel that is closed when the films are written. instead is the file to
// take in place of the only film, as when others may see just a blurred one; it has the same pictures at the same times.
func (recorder *Recorder) cut(id string, from, to float64, name string, cameras []string, instead string) (
	Recording, chan struct{}, error) {
	recorder.mutex.Lock()
	defer recorder.mutex.Unlock()
	source, films, err := recorder.part(id, &from, &to, cameras)
	if err != nil {
		return Recording{}, nil, err
	}
	if name == "" {
		name = "Clip of " + source.Match
	}
	clip, err := recorder.newClip(source, from, to, name)
	if err != nil {
		return Recording{}, nil, err
	}
	for _, film := range films {
		camera := &RecordedCamera{Name: film.Name, Problem: "It is still being saved", Late: film.Late, Checked: film.Checked}
		clip.Cameras = append(clip.Cameras, camera)
		camera.base = recordedName(clip, camera)
	}
	recorder.save(clip)
	recorder.finishing.Add(1)
	done := make(chan struct{})
	go func() {
		defer close(done)
		recorder.writeCut(clip, source, films, instead, from, to)
	}()
	return clip.clone(), done, nil
}

// part finds the films of a time in a finished recording, and keeps that time within it. The caller holds the mutex.
func (recorder *Recorder) part(id string, from, to *float64, cameras []string) (Recording, []*RecordedCamera, error) {
	found := recorder.find(id)
	if found == nil {
		return Recording{}, nil, os.ErrNotExist
	}
	if found.GoingOn {
		return Recording{}, nil, errors.New("this recording is still going on")
	}
	*from, *to = max(*from, 0), min(*to, found.Seconds)
	length := *to - *from
	if !(length >= 1) || length > longestCut.Seconds() { // Written so that it also refuses what is no number.
		return Recording{}, nil, fmt.Errorf("a clip is 1 second to %d minutes long", int(longestCut.Minutes()))
	}
	source := found.clone()
	films := slices.DeleteFunc(slices.Clone(source.Cameras), func(camera *RecordedCamera) bool {
		return camera.File == "" || camera.StartsAt >= *to || camera.StartsAt+camera.Seconds <= *from ||
			len(cameras) > 0 && !slices.Contains(cameras, camera.Name)
	})
	if len(films) == 0 {
		return Recording{}, nil, errors.New("no camera has a film of that time")
	}
	return source, films, nil
}

// newClip begins a clip of a part of a recording, with its marks and still without films. The caller holds the mutex.
func (recorder *Recorder) newClip(source Recording, from, to float64, name string) (*Recording, error) {
	cutting, err := recorder.start(KindClip, name, recorder.now())
	if err != nil {
		return nil, err
	}
	// Nothing live goes into it.
	recorder.sessions = slices.DeleteFunc(recorder.sessions, func(other *session) bool { return other == cutting })
	clip := cutting.Recording
	clip.Started, clip.Seconds = source.Started.Add(time.Duration(from*float64(time.Second))), to-from
	clip.ClockAhead, clip.Alliances, clip.Run = source.ClockAhead, source.Alliances, source.Run
	clip.ClockWithinMs = source.ClockWithinMs
	if clip.Run != nil {
		clip.Run.StartsAt -= from
	}
	for _, mark := range source.Marks {
		if mark.At >= from && mark.At <= to {
			mark.At -= from
			clip.Marks = append(clip.Marks, mark)
		}
	}
	return clip, nil
}

func (recorder *Recorder) writeCut(clip *Recording, source Recording, films []*RecordedCamera,
	instead string, from, to float64) {
	defer recorder.finishing.Done()
	at := func(recording, file string) string { return filepath.Join(recorder.folder, recording, file) }
	for i, film := range films {
		recorder.mutex.Lock()
		camera := clip.Cameras[i]
		target := at(clip.Id, camera.base+".mp4")
		recorder.mutex.Unlock()
		saved, began, err := cutVideo(cmp.Or(instead, at(source.Id, film.base+".mp4")), target, from-film.StartsAt, to-film.StartsAt)
		recorder.mutex.Lock()
		if err == nil {
			camera.File = "/recordings/" + url.PathEscape(clip.Id) + "/" + camera.base + ".mp4"
			camera.Bytes, camera.Seconds, camera.Problem = saved.bytes, saved.seconds, ""
			camera.StartsAt = film.StartsAt + began - from
			recorder.blurAsIn(camera, film)
		} else {
			log.Printf("%s, %s: %v", clip.Id, camera.Name, err)
			camera.Problem = "It could not be saved: " + plainDisk(err)
		}
		recorder.mutex.Unlock()
	}
	recorder.endClip(clip, source, from)
}

// endClip gives a clip whose films are there the robots' data of its time, and notes that it is whole.
func (recorder *Recorder) endClip(clip *Recording, source Recording, from float64) {
	at := func(recording, file string) string { return filepath.Join(recorder.folder, recording, file) }
	hasLog := source.RobotLog && copyShifted(at(source.Id, robotLogFile), at(clip.Id, robotLogFile), "robots", from)
	recorder.values.Lock() // Somebody may be adding to it.
	hasData := source.RobotData &&
		copyShifted(at(source.Id, robotValuesFile), at(clip.Id, robotValuesFile), "recordings", from)
	recorder.values.Unlock()
	recorder.mutex.Lock()
	recorder.lookForBlur()
	clip.RobotLog, clip.RobotData, clip.GoingOn, clip.Asked = hasLog, hasData, false, source.Asked
	if hasData {
		clip.Robots = source.Robots
	}
	recorder.save(clip)
	recorder.mutex.Unlock()
	recorder.disk.flush()
	recorder.checkDisk()
	log.Printf("Saved the clip %q", clip.Id)
}

// copyShifted copies a file of the robots' data whose list has the entries' starts, for a clip that begins later.
func copyShifted(from, to, list string, later float64) bool {
	data, err := os.ReadFile(from)
	whole, entries := map[string]json.RawMessage{}, []map[string]json.RawMessage{}
	if err == nil {
		err = json.Unmarshal(data, &whole)
	}
	if err == nil {
		err = json.Unmarshal(whole[list], &entries)
	}
	for _, entry := range entries {
		var starts float64
		if err == nil {
			err = json.Unmarshal(entry["starts_at"], &starts)
		}
		entry["starts_at"], _ = json.Marshal(starts - later)
	}
	if err == nil {
		whole[list], _ = json.Marshal(entries)
		data, _ = json.Marshal(whole)
		err = replaceFile(to, data)
	}
	if err != nil {
		log.Printf("The robots' data did not go into the clip: %v", err)
	}
	return err == nil
}
