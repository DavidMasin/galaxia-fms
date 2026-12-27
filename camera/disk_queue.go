package camera

import (
	"sync"
	"time"
)

const (
	// So much video waits in memory for a slow disk, about a minute of three cameras.
	mostWaiting = 96 << 20
	// A disk that needs this long for one thing is in trouble.
	diskStuckAfter = 3 * time.Second
	diskStuck      = "The disk of the recordings does not answer"
	diskTooSlow    = "The disk is too slow: a part is missing"
)

// diskQueue does everything a recorder writes, one after the other in the order it was asked for. Nobody has to wait
// for the disk: not the live video, not the page, not somebody who stops a recording.
type diskQueue struct {
	mutex   sync.Mutex
	more    *sync.Cond
	jobs    []diskJob
	waiting int
	since   time.Time // When the job that is being done now began; zero when there is none.
}

type diskJob struct {
	do    func()
	bytes int
}

func newDiskQueue() *diskQueue {
	queue := &diskQueue{}
	queue.more = sync.NewCond(&queue.mutex)
	go queue.work()
	return queue
}

func (queue *diskQueue) work() {
	for {
		queue.mutex.Lock()
		queue.since = time.Time{}
		for len(queue.jobs) == 0 {
			queue.more.Wait()
		}
		job := queue.jobs[0]
		queue.jobs[0] = diskJob{}
		queue.jobs = queue.jobs[1:]
		queue.since = time.Now()
		queue.mutex.Unlock()
		job.do()
		queue.mutex.Lock()
		queue.waiting -= job.bytes
		queue.mutex.Unlock()
	}
}

// add asks for something small, which always finds room.
func (queue *diskQueue) add(do func()) {
	queue.addBytes(0, do)
}

// addBytes asks for something with video in it, and says whether there was room for that to wait.
func (queue *diskQueue) addBytes(bytes int, do func()) bool {
	queue.mutex.Lock()
	defer queue.mutex.Unlock()
	if bytes > 0 && queue.waiting+bytes > mostWaiting {
		return false
	}
	queue.waiting += bytes
	queue.jobs = append(queue.jobs, diskJob{do, bytes})
	queue.more.Signal()
	return true
}

// flush waits until everything that was asked for until now is done.
func (queue *diskQueue) flush() {
	done := make(chan struct{})
	queue.add(func() { close(done) })
	<-done
}

func (queue *diskQueue) empty() bool {
	queue.mutex.Lock()
	defer queue.mutex.Unlock()
	return queue.waiting == 0
}

func (queue *diskQueue) stuck() bool {
	queue.mutex.Lock()
	defer queue.mutex.Unlock()
	return !queue.since.IsZero() && time.Since(queue.since) > diskStuckAfter
}
