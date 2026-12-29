package main

import (
	"errors"
	"fmt"
	"github.com/DavidMasin/galaxia-fms/disk"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"
)

const (
	soakTeam    = 5987
	stepsAnHour = 60
	hours       = 4
)

// mountSmallDisk puts the data on a disk of its own, a little over what the recorder wants free, so that the week's
// recordings and a file that grows fill it up.
func mountSmallDisk(folder string) (func(), error) {
	if output, err := exec.Command("mount", "-t", "tmpfs", "-o", "size=1450m", "tmpfs", folder).CombinedOutput(); err != nil {
		return nil, fmt.Errorf("%v: %s", err, output)
	}
	return func() { _ = exec.Command("umount", "-l", folder).Run() }, nil
}

func freeMegabytes(folder string) uint64 {
	free, _ := disk.Free(folder)
	return free >> 20
}

// fill writes a file of others' data on the small disk, so that little is left.
func (s *soak) fill(megabytes int) {
	path := filepath.Join(s.data, "somebody-elses-videos.bin")
	file, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return
	}
	defer file.Close()
	block := make([]byte, 1<<20)
	for i := range block {
		block[i] = byte(s.random.IntN(256)) // A disk that only holds zeros is not full.
	}
	for range megabytes {
		if _, err = file.Write(block); err != nil {
			return
		}
	}
}

func (s *soak) playEvening(smallDisk bool) error {
	if err := s.start(); err != nil {
		s.check("the FMS starts", err)
		return err
	}
	if smallDisk {
		fmt.Printf("  %d MB are free on the disk\n", freeMegabytes(s.data))
	}
	if s.evening == 1 {
		_, err := s.send("PATCH", "/api/v1/robot/settings", object{"team": soakTeam, "address": s.robot.address()})
		s.check("the robot's address can be set", err)
		_, err = s.post("/setup/field/driver_station_control", object{"enabled": true})
		s.check("the driver stations are put in control, as in normal mode", err)
	}
	s.lookAround()

	// The robot's program runs beside what people do.
	stop, stopped := make(chan struct{}), sync.WaitGroup{}
	stopped.Add(1)
	go func() {
		defer stopped.Done()
		ticker := time.NewTicker(s.quick / 10)
		defer ticker.Stop()
		for step := 0; ; step++ {
			select {
			case <-stop:
				return
			case <-ticker.C:
				s.robot.say(s.robotRandom(), step)
			}
		}
	}()
	s.robot.on()

	firstRss, firstFiles, mostRss, mostFiles := 0, 0, 0, 0
	for step := range hours * stepsAnHour {
		time.Sleep(s.quick)
		s.act()
		if step%20 == 19 {
			rss, files, err := s.fms.running()
			if err != nil {
				s.check("the FMS keeps running", err)
				close(stop)
				stopped.Wait()
				s.end(endPowerCut)
				return nil
			}
			if step == 59 {
				firstRss, firstFiles = rss, files
			}
			mostRss, mostFiles = max(mostRss, rss), max(mostFiles, files)
		}
		if smallDisk && step%30 == 29 {
			// Somebody else's files grow all week. From the fifth evening on nothing at all is left, and on the last
			// evening somebody has tidied up.
			switch {
			case s.evening == 5 && step > 100, s.evening == 6:
				s.fill(1 << 20)
			case s.evening == 7:
				_ = os.Remove(filepath.Join(s.data, "somebody-elses-videos.bin"))
			default:
				s.fill(15)
			}
		}
	}
	if firstRss > 0 {
		fmt.Printf("  memory %d MB after the first hour, at most %d MB; open files %d, at most %d\n",
			firstRss/1024, mostRss/1024, firstFiles, mostFiles)
		s.check("the FMS's memory does not grow through an evening",
			tooMuch(mostRss > 3*firstRss+200_000, fmt.Sprintf("%d MB, then %d MB", firstRss/1024, mostRss/1024)))
		s.check("the FMS's open files do not grow through an evening",
			tooMuch(mostFiles > firstFiles+40, fmt.Sprintf("%d, then %d", firstFiles, mostFiles)))
	}

	// How the evening ends. Most end with the robot enabled, which is the worst moment.
	how := []string{endKindly, endPowerCut, endLostTail}[s.evening%3]
	going := ""
	if how != endKindly {
		s.robot.on()
		s.check("the robot that was switched on is found within 10 s", s.within(10*time.Second, func() bool {
			status, _ := s.get("/api/v1/robot")
			connected, _ := status["connected"].(bool)
			return connected
		}))
		s.robot.enable("teleop")
		_ = s.within(5*time.Second, func() bool {
			status, _ := s.get("/api/v1/robot")
			recording, _ := status["recording"].(object)
			going, _ = recording["id"].(string)
			return going != ""
		})
		time.Sleep(2 * time.Second)
		_, _ = s.post("/api/v1/robot/marks", object{"text": "just before the power cut"})
		// The notes of a recording that goes on are written every two seconds; what is newer than that is lost.
		time.Sleep(3500 * time.Millisecond)
		s.check("a recording goes on while the robot is enabled", tooMuch(going == "" && !smallDisk, "none"))
	}
	fmt.Printf("  %s\n", how)
	s.end(how)
	close(stop)
	stopped.Wait()
	s.robot.off()
	if how == endLostTail && going != "" {
		s.loseTail(going)
	}
	if going != "" {
		s.interrupted = append(s.interrupted, going)
	}
	return nil
}

// within waits until a thing is so.
func (s *soak) within(limit time.Duration, is func() bool) error {
	for deadline := time.Now().Add(limit); time.Now().Before(deadline); time.Sleep(50 * time.Millisecond) {
		if is() {
			return nil
		}
	}
	return fmt.Errorf("not after %v", limit)
}

func tooMuch(bad bool, what string) error {
	if bad {
		return errors.New(what)
	}
	return nil
}

// loseTail does to the files of the recording that went on what a power cut does on a disk that had not written them yet:
// the log ends earlier, in the middle of a value, and the file with the notes, written last, is there but empty.
func (s *soak) loseTail(id string) {
	folder := filepath.Join(s.data, "robot", "recordings", id)
	files, _ := os.ReadDir(folder)
	defer func() {
		left := []string{}
		for _, file := range files {
			if info, err := os.Stat(filepath.Join(folder, file.Name())); err == nil {
				left = append(left, fmt.Sprintf("%s %d bytes", file.Name(), info.Size()))
			}
		}
		fmt.Printf("  of %s is left: %s\n", id, strings.Join(left, ", "))
	}()
	for _, file := range files {
		path := filepath.Join(folder, file.Name())
		info, err := file.Info()
		if err != nil {
			continue
		}
		switch {
		case strings.HasSuffix(file.Name(), ".wpilog"):
			_ = os.Truncate(path, info.Size()*int64(30+s.random.IntN(60))/100)
		case s.random.IntN(2) == 0:
			_ = os.Truncate(path, 0)
			s.emptied = append(s.emptied, id)
		}
	}
}

// act is one thing that happens on an evening.
func (s *soak) act() {
	random := s.random
	failed := func(what string, err error) {
		if err = serverError(err); err != nil {
			s.check(what, err)
		}
	}
	switch chance := random.IntN(100); {
	case chance < 22:
		if s.robot.enabled {
			s.robot.enable("disabled")
		} else {
			s.robot.enable([]string{"auto", "teleop"}[random.IntN(2)])
		}
	case chance < 26:
		s.robot.blink()
	case chance < 29:
		s.robot.off()
	case chance < 36:
		if !s.robot.isOn() || random.IntN(3) == 0 {
			s.robot.on()
		}
	case chance < 46:
		_, err := s.post("/api/v1/robot/marks", object{"text": fmt.Sprintf("mark %d", random.IntN(1000)), "ago": random.Float64() * 5})
		failed("a mark is taken", err)
	case chance < 50:
		_, err := s.post("/api/v1/robot/holder", object{"name": []string{"Noa", "", "Itai"}[random.IntN(3)], "note": "arm"})
		failed("somebody says who has the robot", err)
	case chance < 54:
		_, err := s.post("/api/v1/robot/record", object{"on": random.IntN(2) == 0})
		failed("a recording is started or ended by hand", err)
	case chance < 60:
		part := []string{"whole", "free", "auto", "teleop"}[random.IntN(4)]
		_, err := s.post("/api/v1/practice/setup", object{"teams": object{"B1": soakTeam}, "part": part, "driver": "Noa", "freeMinutes": 1})
		failed("practice is set up", err)
		_, err = s.post("/api/v1/practice/start", nil)
		failed("practice starts", err)
	case chance < 65:
		_, err := s.post("/api/v1/practice/stop", nil)
		failed("practice stops", err)
		_, err = s.post("/api/v1/practice/mark", object{})
		failed("a moment of practice is marked", err)
	case chance < 70:
		limits := []object{{"topic": "/Robot/Arm/MotorTemp", "kind": "above", "value": 40 + random.Float64()*20, "name": "Arm"},
			{"topic": "/Robot/Arm/AtGoal", "kind": "on", "name": "At goal"}}
		pins := []string{"/Robot/Arm/Angle", "/Robot/Drive/ModuleCurrents/3", "/Robot/Odd/Raw", "/Robot/LoopMs"}
		_, err := s.send("PATCH", "/api/v1/robot/settings", object{"limits": limits[:random.IntN(3)], "pins": pins[:random.IntN(5)]})
		failed("limits and pins are chosen", err)
	case chance < 80:
		for _, path := range []string{
			"/api/v1/robot", "/api/v1/robot/values", "/api/v1/robot/values?search=Arm",
			"/api/v1/robot/history?name=" + url.QueryEscape("/Robot/Arm/Angle"), "/api/v1/robot/history?name=nothing",
			"/api/v1/practice", "/api/v1/practice/runs?limit=5", "/api/v1/bench", "/api/v1/robot/recordings?limit=3",
			"/api/v1/robot/recordings?search=mark&starred=1", "/api/v1/field-use",
		} {
			_, err := s.raw("GET", path, nil)
			failed("GET "+path, err)
		}
	case chance < 90:
		s.changeARecording()
	case chance < 94:
		_, err := s.post("/api/v1/bench/stopwatches", object{"name": "Cycle", "start": object{"kind": "robot", "event": "enabled"},
			"stop": object{"kind": "robot", "event": "disabled"}})
		failed("a stopwatch is made", err)
		_, err = s.post("/api/v1/bench/zero", object{})
		failed("the counters are set to zero", err)
	default:
		s.lookAtARecording()
	}
}

func (s *soak) recordings() ([]object, error) {
	answer, err := s.get("/api/v1/robot/recordings?limit=500")
	if err != nil {
		return nil, err
	}
	list := []object{}
	items, _ := answer["recordings"].([]any)
	for _, item := range items {
		if recording, ok := item.(object); ok {
			list = append(list, recording)
		}
	}
	return list, nil
}

func (s *soak) changeARecording() {
	list, err := s.recordings()
	if err != nil || len(list) == 0 {
		return
	}
	recording := list[s.random.IntN(len(list))]
	id, _ := recording["id"].(string)
	switch s.random.IntN(6) {
	case 0:
		if _, err = s.send("DELETE", "/api/v1/robot/recordings/"+id, nil); err == nil {
			s.deleted = append(s.deleted, id)
		}
	case 1, 2:
		if _, err = s.send("PATCH", "/api/v1/robot/recordings/"+id, object{"starred": true, "title": "Keep " + id}); err == nil &&
			!slices.Contains(s.starred, id) {
			s.starred = append(s.starred, id)
		}
	default:
		_, err = s.send("PATCH", "/api/v1/robot/recordings/"+id, object{"note": "looked at", "result": "good"})
	}
	if err = serverError(err); err != nil {
		s.check("a recording is changed or deleted", err)
	}
}

func (s *soak) lookAtARecording() {
	if list, err := s.recordings(); err == nil && len(list) > 0 {
		id, _ := list[s.random.IntN(len(list))]["id"].(string)
		s.lookAt(id, false)
	}
}

// lookAt opens a recording as its page and the app do.
func (s *soak) lookAt(id string, said bool) {
	base := "/api/v1/robot/recordings/" + id
	gone := func(err error) bool {
		// Somebody may have deleted it, or it made room for a newer one, a moment ago.
		var no *refused
		return errors.As(err, &no) && no.status == 404 && !said
	}
	for _, path := range []string{
		"", "/values", "/series?name=" + url.QueryEscape("/Robot/Arm/Angle") + "&name=" + url.QueryEscape("/Robot/Arm/AtGoal"),
		"/series?name=" + url.QueryEscape("/Robot/Odd/Mismatch") + "&points=3&from=NaN&to=-5",
		"/series?name=" + url.QueryEscape("/Robot/Drive/ModuleCurrents/3") + "&from=1e300&to=Inf&points=0",
		"/log.wpilog", "/log.csv?name=" + url.QueryEscape("/Robot/Arm/Angle") + "&name=" + url.QueryEscape("/Robot/Console"),
	} {
		if _, err := s.raw("GET", base+path, nil); err != nil && !gone(err) {
			s.check("a recording can be looked at", fmt.Errorf("GET %s%s: %w", base, path, err))
		}
	}
}

// lookAround opens what people open first, and every recording that was kept.
func (s *soak) lookAround() {
	for _, page := range []string{"/", "/robot", "/practice", "/programming", "/api/v1/health", "/api/v1/robot",
		"/api/v1/practice", "/api/v1/practice/runs", "/api/v1/bench", "/api/v1/journal"} {
		_, err := s.raw("GET", page, nil)
		s.check("after a start, "+page+" opens", err)
	}
	// The FMS reads the recordings from the disk in its first moments, and answers before it has them.
	folders, _ := os.ReadDir(filepath.Join(s.data, "robot", "recordings"))
	var list []object
	var err error
	_ = s.within(10*time.Second, func() bool {
		list, err = s.recordings()
		return err != nil || len(list) >= len(folders)
	})
	if !s.check("after a start, the recordings are listed", err) {
		return
	}
	ids := []string{}
	for _, recording := range list {
		id, _ := recording["id"].(string)
		ids = append(ids, id)
		if going, _ := recording["goingOn"].(bool); going {
			s.check("after a start, no recording of before goes on", errors.New(id+" does"))
		}
		s.lookAt(id, true)
	}
	sort.Strings(ids)
	fmt.Printf("  %d recordings are kept\n", len(ids))
	for _, id := range s.starred {
		if !slices.Contains(s.deleted, id) && !slices.Contains(s.emptied, id) {
			s.check("a recording with a star is kept", tooMuch(!slices.Contains(ids, id), id+" is gone"))
		}
	}
	for _, id := range s.interrupted {
		if slices.Contains(s.deleted, id) || slices.Contains(s.checkedOnce, id) {
			continue
		}
		s.checkedOnce = append(s.checkedOnce, id)
		if !s.check("the recording that went on when the power was cut is kept", tooMuch(!slices.Contains(ids, id), id+" is gone")) {
			continue
		}
		one, err := s.get("/api/v1/robot/recordings/" + id)
		if err != nil {
			continue
		}
		if slices.Contains(s.emptied, id) {
			continue // Its notes were lost with the power; only what the log tells is left.
		}
		recording, _ := one["recording"].(object)
		if recording == nil {
			recording = one
		}
		seconds, _ := recording["seconds"].(float64)
		s.check("the recording of the power cut says how long it is", tooMuch(seconds <= 0, fmt.Sprint(seconds, " s")))
		marks, _ := recording["marks"].([]any)
		s.check("the recording of the power cut has the mark made in it", tooMuch(len(marks) == 0, "no mark"))
		modes, _ := recording["modes"].([]any)
		s.check("the recording of the power cut says when the robot was enabled", tooMuch(len(modes) == 0, "no mode"))
	}
	// What is on the disk and not in the list is never deleted again.
	folders, _ = os.ReadDir(filepath.Join(s.data, "robot", "recordings"))
	for _, folder := range folders {
		if !slices.Contains(ids, folder.Name()) {
			s.check("no recording is on the disk without being in the list", errors.New(folder.Name()))
		}
	}
}
