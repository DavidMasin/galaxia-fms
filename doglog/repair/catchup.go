package repair

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode"
)

// catchUp sends recordings one after the other while somebody wants that, until the context ends.
func (service *Service) catchUp(ctx context.Context) {
	for {
		service.mutex.Lock()
		wanted := service.state.Push.On || len(service.asked) > 0
		round, stop := context.WithCancel(ctx)
		service.stopNow = stop
		service.mutex.Unlock()
		pause := time.Duration(-1)
		if wanted {
			pause = service.sendRound(round)
		}
		stop()
		var timer <-chan time.Time
		if pause >= 0 {
			timer = time.After(pause)
		}
		select {
		case <-ctx.Done():
			return
		case <-service.wake:
		case <-timer:
		}
	}
}

// push changes what is told of catching up, unless it was stopped meanwhile.
func (service *Service) push(ctx context.Context, change func(*CatchUp)) {
	service.mutex.Lock()
	defer service.mutex.Unlock()
	if ctx.Err() == nil {
		change(&service.state.Push)
	}
}

// end is when nothing is left to send, or when going on makes no sense.
func (service *Service) end(ctx context.Context, why, problem string) time.Duration {
	service.mutex.Lock()
	defer service.mutex.Unlock()
	if ctx.Err() != nil {
		return -1
	}
	push := &service.state.Push
	push.On, push.Now, push.Why, push.Problem = false, "", why, problem
	clear(service.asked)
	if err := service.keep(); err != nil {
		push.Problem = sentence(err)
	}
	return -1
}

// sendRound sends everything that is missing now, the newest first, and says when to try again; below zero for never.
func (service *Service) sendRound(ctx context.Context) time.Duration {
	report, err := service.compareNow(ctx)
	service.keepIfRunning(ctx, report, err)
	if err != nil {
		// Without internet, for one. It goes on by itself.
		service.push(ctx, func(push *CatchUp) { push.Now, push.Why = "", sentence(err)+" It tries again by itself." })
		return service.again
	}
	if report.Problem != "" {
		return service.end(ctx, "", report.Problem)
	}
	rows := service.toSend(report)
	refused, sent := []string{}, 0
	inARow := 0
	for i, row := range rows {
		service.push(ctx, func(push *CatchUp) { push.Now, push.Waiting = "", len(rows)-i })
		if !service.waitForLimits(ctx) {
			return -1
		}
		// Not to push another recording out of the storage: that would send for ever.
		room, err := service.limits.Room(ctx)
		if err != nil {
			service.push(ctx, func(push *CatchUp) { push.Why = sentence(err) + " It tries again by itself." })
			return service.again
		}
		if room >= 0 && room < row.missing {
			return service.end(ctx, fmt.Sprintf("The room chosen for the storage is full. %d older recordings stay on this "+
				"computer only.", len(rows)-i), strings.Join(refused, " "))
		}
		service.push(ctx, func(push *CatchUp) { push.Now, push.Why = row.Name, "" })
		problem, ok := service.sendOne(ctx, row.Recording)
		if !ok {
			return -1
		}
		if problem == "" {
			sent, inARow = sent+1, 0
			service.push(ctx, func(push *CatchUp) { push.Sent++ })
			continue
		}
		refused = append(refused, row.Name+": "+problem)
		if inARow++; inARow == mostRefusals {
			return service.end(ctx, "", fmt.Sprintf("It stopped after %d recordings in a row could not be sent. %s",
				inARow, refused[len(refused)-1]))
		}
	}
	if sent > 0 {
		report, err = service.compareNow(ctx)
		service.keepIfRunning(ctx, report, err)
	}
	service.push(ctx, func(push *CatchUp) { push.Waiting = len(refused) })
	why := "Everything that should be in DogLog is there."
	if len(refused) > 0 {
		why = ""
	}
	return service.end(ctx, why, strings.Join(refused, " "))
}

func (service *Service) keepIfRunning(ctx context.Context, report Report, err error) {
	if ctx.Err() == nil {
		service.keepReport(report, err)
	}
}

// toSend are the recordings of a report that are to be sent, the newest first.
func (service *Service) toSend(report Report) []Row {
	service.mutex.Lock()
	defer service.mutex.Unlock()
	push := service.state.Push
	return slices.DeleteFunc(slices.Clone(report.Rows), func(row Row) bool {
		if service.asked[row.Recording] {
			return !row.lacks
		}
		return !row.unsent || !push.On || push.Days > 0 && time.Since(row.Started) > time.Duration(push.Days)*24*time.Hour
	})
}

// waitForLimits waits until the network and the disk are free, and says no when it was stopped.
func (service *Service) waitForLimits(ctx context.Context) bool {
	for ctx.Err() == nil {
		may, why := service.limits.MayCopy()
		if may {
			return true
		}
		service.push(ctx, func(push *CatchUp) { push.Why = why })
		pause(ctx, service.askLimit)
	}
	return false
}

// sendOne waits until a recording has arrived, however long that takes, and gives its problem if it has one.
func (service *Service) sendOne(ctx context.Context, id string) (string, bool) {
	if err := service.field.Send(ctx, id); err != nil {
		return sentence(err), ctx.Err() == nil
	}
	for {
		pause(ctx, service.look)
		if ctx.Err() != nil {
			return "", false
		}
		recordings, err := service.field.Recordings(ctx)
		if err != nil {
			return sentence(err), ctx.Err() == nil
		}
		i := slices.IndexFunc(recordings, func(recording Recording) bool { return recording.ID == id })
		if i < 0 {
			return "it was deleted meanwhile.", true
		}
		if !recordings[i].Busy {
			return recordings[i].Problem, true
		}
	}
}

func pause(ctx context.Context, long time.Duration) {
	select {
	case <-ctx.Done():
	case <-time.After(long):
	}
}

// sentence makes a line for people of an error.
func sentence(err error) string {
	text := []rune(strings.TrimSpace(err.Error()))
	if len(text) == 0 {
		return "It failed."
	}
	text[0] = unicode.ToUpper(text[0])
	if !strings.ContainsRune(".!?", text[len(text)-1]) {
		text = append(text, '.')
	}
	return string(text)
}
