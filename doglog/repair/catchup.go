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

// end is when nothing is left to send, or when going on makes no sense. Then what was asked for is given up too, and the
// problem or the reason says so.
func (service *Service) end(ctx context.Context, why, problem string) time.Duration {
	service.mutex.Lock()
	defer service.mutex.Unlock()
	if ctx.Err() == nil {
		service.stopped(why, problem)
	}
	return -1
}

// endIfDone ends it, unless somebody asked for one more recording since the last comparison.
func (service *Service) endIfDone(ctx context.Context, problem string) bool {
	service.mutex.Lock()
	defer service.mutex.Unlock()
	if ctx.Err() != nil {
		return true
	}
	if len(service.asked) > 0 {
		return false
	}
	why := ""
	if problem == "" {
		why = "Everything that should be in DogLog is there."
	}
	service.stopped(why, problem)
	return true
}

// stopped writes down that it does not go on. The caller holds the mutex.
func (service *Service) stopped(why, problem string) {
	push := &service.state.Push
	push.On, push.Now, push.Why, push.Problem = false, "", why, problem
	clear(service.asked)
	if err := service.keep(); err != nil {
		push.Problem = sentence(err)
	}
}

// sendRound sends everything that is missing now, the newest first, and says when to try again; below zero for never.
func (service *Service) sendRound(ctx context.Context) time.Duration {
	refused, inARow := []string{}, 0
	tried := map[string]bool{}
	for ctx.Err() == nil {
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
		rows := service.toSend(report, tried)
		service.push(ctx, func(push *CatchUp) { push.Now, push.Waiting = "", len(rows)+len(refused) })
		if len(rows) == 0 {
			if service.endIfDone(ctx, strings.Join(refused, " ")) {
				return -1
			}
			continue
		}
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
				return service.end(ctx, fmt.Sprintf("The room chosen for the storage is full. %d recordings are not sent.",
					len(rows)-i), strings.Join(refused, " "))
			}
			service.push(ctx, func(push *CatchUp) { push.Now, push.Why = row.Name, "" })
			problem, ok := service.sendOne(ctx, row.Recording)
			if !ok {
				return -1
			}
			tried[row.Recording] = true
			more := service.answered(ctx, row.Recording, rows[i+1:])
			if problem == "" {
				inARow = 0
				service.push(ctx, func(push *CatchUp) { push.Sent++ })
			} else {
				refused = append(refused, row.Name+": "+problem)
				if inARow++; inARow == mostRefusals {
					return service.end(ctx, "", fmt.Sprintf("It stopped after %d recordings in a row could not be sent. %s",
						inARow, refused[len(refused)-1]))
				}
			}
			if more {
				break // Somebody who presses for one recording does not wait for all the old ones.
			}
		}
	}
	return -1
}

// answered takes a recording off what somebody asked for, as it was sent or refused. It says whether something was asked
// for that is not among those that come next.
func (service *Service) answered(ctx context.Context, id string, next []Row) bool {
	service.mutex.Lock()
	defer service.mutex.Unlock()
	if ctx.Err() != nil {
		return false
	}
	if service.asked[id] {
		delete(service.asked, id)
		if err := service.keep(); err != nil {
			service.state.Problem = sentence(err)
		}
	}
	for asked := range service.asked {
		if !slices.ContainsFunc(next, func(row Row) bool { return row.Recording == asked }) {
			return true
		}
	}
	return false
}

func (service *Service) keepIfRunning(ctx context.Context, report Report, err error) {
	if ctx.Err() == nil {
		service.keepReport(report, err)
	}
}

// toSend are the recordings of a report that are to be sent: first those that somebody asked for, then the newest. What was
// tried in this round comes again only when somebody asks for it again.
func (service *Service) toSend(report Report, tried map[string]bool) []Row {
	service.mutex.Lock()
	defer service.mutex.Unlock()
	push := service.state.Push
	asked, others := []Row{}, []Row{}
	for _, row := range report.Rows {
		old := push.Days > 0 && time.Since(row.Started) > time.Duration(push.Days)*24*time.Hour
		if service.asked[row.Recording] && row.lacks {
			asked = append(asked, row)
		} else if row.unsent && push.On && !old && !tried[row.Recording] {
			others = append(others, row)
		}
	}
	// What was asked for and lacks nothing now is there already, or was deleted.
	clear(service.asked)
	for _, row := range asked {
		service.asked[row.Recording] = true
	}
	return append(asked, others...)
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
