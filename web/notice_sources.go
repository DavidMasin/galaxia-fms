// What the field notices by itself and tells in the feed (package notices): a computer that waits, the robot, the field's
// devices, access that ends, the disk and the field app. It only looks, every few seconds, at what others know anyway.
// Another part of Galaxia that knows something better raises it itself, with arena.Notices.Raise.

package web

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/DavidMasin/galaxia-fms/device"
	"github.com/DavidMasin/galaxia-fms/fieldctl"
	"github.com/DavidMasin/galaxia-fms/model"
	"github.com/DavidMasin/galaxia-fms/notices"
	"github.com/DavidMasin/galaxia-fms/robotdata"
	"log"
	"slices"
	"strings"
	"time"
)

const (
	noticeLookEvery = 3 * time.Second

	// A battery that is not driving and is under this has little left; over the second it was changed or charged.
	restingLowVolts  = 11.9
	restingGoodVolts = 12.3
	// While it drives, the voltage goes down with every start. This low for some seconds is near where the robot turns its
	// motors off.
	drivingLowVolts = 8.5
	// Less is no battery that is measured, such as a controller on a USB cable.
	noBatteryVolts = 6

	batteryLowFor  = 30 * time.Second
	drivingLowFor  = 5 * time.Second
	robotLostFor   = 20 * time.Second
	deviceQuietFor = 20 * time.Second
	fieldAppOffFor = 20 * time.Second
	accessEndsIn   = 10 * time.Minute
	// One more of the same kind is not told sooner than this after the last.
	groupPause     = 30 * time.Second
	longGroupPause = 15 * time.Minute
	// After this long without one more, the pause is short again.
	groupCalmFor = 5 * time.Minute
)

var (
	forRobot    = []model.Permission{model.PermRobot}
	forDevices  = []model.Permission{model.PermDevices, model.PermRunMatches}
	forComputer = []model.Permission{model.PermSettings, model.PermFieldMode, model.PermRunMatches}
)

// noticeGroup is several of the same kind in one notice: a Wi-Fi that fails takes ten devices with it.
type noticeGroup struct {
	told map[string]bool
	at   time.Time
	// One that is new again and again, as a computer that keeps changing its key, is told more and more seldom.
	pause  time.Duration
	moreAt time.Time
}

// noticeSources remembers what was so at the looks before. Only watchForNotices uses it.
type noticeSources struct {
	feed   *notices.Feed
	since  map[string]time.Time
	groups map[string]*noticeGroup

	// The robot that was heard, whether it was enabled then, and whether it has been heard at all.
	robotTeam    int
	robotHeard   bool
	robotEnabled bool
	// Somebody who knows the robot's batteries tells about them.
	batteryAdvised bool

	devicesHeard  map[string]bool
	fieldAppHeard bool
	ending        map[string]bool
	films         filmNotices // See camera_light.go.
}

func newNoticeSources(feed *notices.Feed) *noticeSources {
	return &noticeSources{
		feed: feed, since: map[string]time.Time{}, groups: map[string]*noticeGroup{}, devicesHeard: map[string]bool{},
		ending: map[string]bool{},
	}
}

// watchForNotices looks until the context ends. It runs without the arena's lock.
func (web *Web) watchForNotices(ctx context.Context) {
	sources := newNoticeSources(web.arena.Notices)
	events := web.arena.Bus.Subscribe([]string{"robot.battery_advice"}, 16)
	defer events.Close()
	ticker := time.NewTicker(noticeLookEvery)
	defer ticker.Stop()
	failing := false
	for {
		select {
		case <-ctx.Done():
			return
		case event := <-events.C:
			sources.batteryAdvice(event.Data)
		case <-ticker.C:
			var computers fieldctl.RobotComputers
			asking, cancel := context.WithTimeout(ctx, noticeLookEvery)
			err := askFieldApp(asking, "GET", "/api/robot-computers", nil, &computers)
			cancel()
			now := time.Now()
			sources.fieldApp(errors.Is(err, errFieldAppOff), now)
			if err == nil {
				sources.computers(computers, now)
			}
			robot := web.arena.Robot.Status()
			sources.robotStatus(robot, now)
			sources.films.look(sources, web.cameras.view(""), robot.Connected && robot.Enabled != nil && *robot.Enabled, now)
			sources.devices(web.arena.Devices.Devices(), now)
			var disk string
			web.arena.Do(func() { disk = web.arena.DiskWarning })
			sources.disk(disk)
		}
		err := web.arena.Notices.Save()
		if err != nil && !failing {
			log.Print(err)
		}
		failing = err != nil
	}
}

// lasting reports whether something has been so for some time. It is asked at each look.
func (sources *noticeSources) lasting(what string, so bool, now time.Time, length time.Duration) bool {
	if !so {
		delete(sources.since, what)
		return false
	}
	since, known := sources.since[what]
	if !known {
		sources.since[what] = now
		return length <= 0
	}
	return now.Sub(since) >= length
}

// group raises one notice for all that are in it now, and tells it anew when there is one more, but not at once again.
func (sources *noticeSources) group(notice notices.Notice, members []string, now time.Time) {
	group := sources.groups[notice.Key]
	if len(members) == 0 {
		// Who was told of stays: a bad connection takes the same ones out again and again.
		sources.feed.Clear(notice.Key)
		return
	}
	if group == nil {
		group = &noticeGroup{told: map[string]bool{}}
		sources.groups[notice.Key] = group
	}
	more := slices.ContainsFunc(members, func(member string) bool { return !group.told[member] })
	if more {
		if now.Sub(group.moreAt) >= groupCalmFor {
			group.pause = 0
		}
		group.moreAt = now
	}
	if more && now.Sub(group.at) >= group.pause {
		notice.Again, group.at, group.pause = true, now, min(max(2*group.pause, groupPause), longGroupPause)
		for _, member := range members {
			group.told[member] = true
		}
	}
	for member := range group.told {
		if !slices.Contains(members, member) {
			delete(group.told, member)
		}
	}
	sources.feed.Raise(notice)
}

func (sources *noticeSources) fieldApp(off bool, now time.Time) {
	sources.fieldAppHeard = sources.fieldAppHeard || !off
	if sources.lasting("field_app", off && sources.fieldAppHeard, now, fieldAppOffFor) {
		sources.feed.Raise(notices.Notice{
			Key: "field_app", Kind: notices.FieldApp, Level: notices.Problem, Title: "Galaxia Field has stopped",
			Text: "Open it again on the field's computer. Until then the field's mode cannot be changed and no computer " +
				"can be let in.",
			For: forComputer,
		})
		// Whether a computer still waits is not known then, and nobody could answer it.
		sources.feed.Clear("computers.waiting")
	} else if !off {
		sources.feed.Clear("field_app")
	}
}

func (sources *noticeSources) computers(computers fieldctl.RobotComputers, now time.Time) {
	var keys []string
	for _, waiting := range computers.Waiting {
		keys = append(keys, waiting.Key)
	}
	title := "A computer asks to be let in"
	if len(keys) > 1 {
		title = fmt.Sprintf("%d computers ask to be let in", len(keys))
	}
	sources.group(notices.Notice{
		Key: "computers.waiting", Kind: notices.Computer, Level: notices.Warning, Title: title,
		// Without its name, which it gives itself and which could look like a code or like somebody known.
		Text: "Compare the code with the one on the computer's own screen before you say yes.",
		Page: "/setup/access",
	}, keys, now)

	ending := map[string]bool{}
	for _, computer := range computers.Computers {
		if computer.Until == nil || !computer.Here {
			continue // Nobody has to know that a computer that is not here cannot come back.
		}
		until, err := time.Parse(time.RFC3339, *computer.Until)
		if err != nil || !now.Before(until) || until.Sub(now) > accessEndsIn {
			continue
		}
		key := "access.ends." + computer.Key
		ending[key] = true
		sources.feed.Raise(notices.Notice{
			Key: key, Kind: notices.Access, Level: notices.Warning, Title: "Access to the robot ends soon",
			Text: fmt.Sprintf("%s reaches the robot until %s. If it is driving, that ends too.", computer.Name,
				until.Local().Format("15:04")),
			Page: "/setup/access", For: []model.Permission{model.PermLetIn},
		})
	}
	for key := range sources.ending {
		if !ending[key] {
			sources.feed.Clear(key)
		}
	}
	sources.ending = ending
}

func (sources *noticeSources) robotStatus(status robotdata.Status, now time.Time) {
	about := func(key string, kind notices.Kind, level notices.Level, title, text string) notices.Notice {
		return notices.Notice{Key: key, Kind: kind, Level: level, Title: title, Text: text, Page: "/robot", For: forRobot,
			Team: status.Team}
	}
	if status.Resting || status.Team != sources.robotTeam {
		// It is left alone, or another one is read: nothing was lost.
		sources.robotTeam, sources.robotHeard, sources.robotEnabled = status.Team, false, false
		sources.feed.Clear("robot.lost")
	}
	if status.Connected {
		sources.robotHeard = true
		if status.Enabled != nil {
			sources.robotEnabled = *status.Enabled
		}
		sources.feed.Clear("robot.lost")
	}
	if sources.lasting("robot.lost", sources.robotHeard && !status.Connected, now, robotLostFor) {
		// Most often somebody switched it off, which is no news. That it was enabled is.
		notice := about("robot.lost", notices.Robot, notices.Info, "The robot is not heard any more",
			"It was disabled when it was last heard. It may have been switched off, or its radio lost the field.")
		if sources.robotEnabled {
			notice.Level = notices.Problem
			notice.Text = "It was enabled when it was last heard, and may still be. Look at it, not at a screen."
		}
		sources.feed.Raise(notice)
	}
	if !status.Connected {
		// What it said before is not known any more. Its battery is as low as it was.
		for _, what := range []string{"battery.resting", "battery.driving", "battery.good"} {
			sources.lasting(what, false, now, 0)
		}
		sources.feed.Clear("robot.errors")
		sources.feed.Clear("robot.limits")
		return
	}

	if !sources.batteryAdvised {
		sources.battery(status, about, now)
	}
	var errors, limits []string
	for _, alert := range status.Alerts {
		if alert.Level == "error" && !slices.Contains(errors, alert.Text) {
			errors = append(errors, alert.Text)
		}
	}
	for _, limit := range status.Limits {
		if limit.Over {
			limits = append(limits, limit.Name)
		}
	}
	sources.group(about("robot.errors", notices.Code, notices.Warning, "The robot's program reports an error",
		someNames(errors)), errors, now)
	sources.group(about("robot.limits", notices.Code, notices.Warning, "A value of the robot is past its limit",
		someNames(limits)), limits, now)
}

func (sources *noticeSources) battery(
	status robotdata.Status, about func(string, notices.Kind, notices.Level, string, string) notices.Notice, now time.Time,
) {
	known := status.Battery != nil && *status.Battery >= noBatteryVolts && status.Enabled != nil
	volts, enabled := 0.0, false
	if known {
		volts, enabled = *status.Battery, *status.Enabled
	}
	resting := sources.lasting("battery.resting", known && !enabled && volts < restingLowVolts, now, batteryLowFor)
	driving := sources.lasting("battery.driving", known && enabled && volts < drivingLowVolts, now, drivingLowFor)
	switch {
	case driving:
		sources.feed.Raise(about("robot.battery", notices.Battery, notices.Warning, "The robot's battery is low",
			"It stays under "+voltsText(drivingLowVolts)+" while it drives. Change it soon."))
	case resting:
		sources.feed.Raise(about("robot.battery", notices.Battery, notices.Warning, "The robot's battery is low",
			"It is under "+voltsText(restingLowVolts)+" while the robot is disabled. Change it."))
	case sources.lasting("battery.good", known && !enabled && volts > restingGoodVolts, now, 2*noticeLookEvery):
		sources.feed.Clear("robot.battery")
	}
}

// batteryAdvice takes what the part of Galaxia that knows each battery says, which is better than a voltage alone.
func (sources *noticeSources) batteryAdvice(data any) {
	var advice struct {
		Team         int    `json:"team"`
		Level, Words string // Without a level there is nothing to do.
	}
	text, err := json.Marshal(data)
	if err != nil || json.Unmarshal(text, &advice) != nil {
		return
	}
	sources.batteryAdvised = true
	if advice.Level == "" || advice.Words == "" {
		sources.feed.Clear("robot.battery")
		return
	}
	sources.feed.Raise(notices.Notice{
		Key: "robot.battery", Kind: notices.Battery, Level: notices.Warning, Title: "The robot's battery is low",
		Text: advice.Words, Page: "/robot", For: forRobot, Team: advice.Team,
	})
}

func (sources *noticeSources) devices(devices []device.Info, now time.Time) {
	var quiet, quietNames, faults, faultNames []string
	there := map[string]bool{}
	for _, info := range devices {
		there[info.ID] = true
		if info.State != model.DeviceApproved {
			delete(sources.devicesHeard, info.ID)
		} else if info.Online {
			sources.devicesHeard[info.ID] = true
		}
		// One with a job, that was there since Galaxia started: the others are not missed.
		missed := !info.BuiltIn && !info.Online && sources.devicesHeard[info.ID] &&
			slices.ContainsFunc(info.Health.Items, func(item device.HealthItem) bool {
				return item.Code == "offline" && item.Level == device.HealthProblem
			})
		if sources.lasting("device."+info.ID, missed, now, deviceQuietFor) {
			quiet, quietNames = append(quiet, info.ID), append(quietNames, info.Name)
		}
		for _, fault := range info.Faults {
			faults = append(faults, info.ID+" "+fault.Binding)
			faultNames = append(faultNames, info.Name+": "+fault.Reason)
		}
	}
	for id := range sources.devicesHeard {
		if !there[id] {
			delete(sources.devicesHeard, id)
			delete(sources.since, "device."+id)
		}
	}
	title := "A field device went quiet"
	if len(quiet) > 1 {
		title = fmt.Sprintf("%d field devices went quiet", len(quiet))
	}
	sources.group(notices.Notice{
		Key: "devices.quiet", Kind: notices.Device, Level: notices.Warning, Title: title,
		Text: someNames(quietNames) + ". Check the power first, then the devices' Wi-Fi.", Page: "/setup/electronics",
		For: forDevices,
	}, quiet, now)
	sources.group(notices.Notice{
		Key: "devices.fault", Kind: notices.Device, Level: notices.Problem, Title: "A stop button of the field has a fault",
		Text: someNames(faultNames), Page: "/setup/electronics", For: forDevices,
	}, faults, now)
}

func (sources *noticeSources) disk(warning string) {
	if warning == "" {
		sources.feed.Clear("disk")
		return
	}
	sources.feed.Raise(notices.Notice{
		Key: "disk", Kind: notices.Disk, Level: notices.Problem, Title: "The disk of the field's computer is nearly full",
		Text: warning, Page: "/setup/settings", For: forComputer,
	})
}

func voltsText(volts float64) string { return fmt.Sprintf("%.1f V", volts) }

// someNames lists the first few.
func someNames(names []string) string {
	const most = 3
	short := make([]string, 0, most)
	for _, name := range names[:min(most, len(names))] {
		name = strings.TrimSpace(name)
		if letters := []rune(name); len(letters) > 100 {
			name = string(letters[:99]) + "…"
		}
		short = append(short, name)
	}
	if len(names) > most {
		return strings.Join(short, ", ") + fmt.Sprintf(" and %d more", len(names)-most)
	}
	return fieldctl.JoinWords(short)
}
