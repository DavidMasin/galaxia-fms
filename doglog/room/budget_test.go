package room

import (
	"context"
	"errors"
	"fmt"
	"github.com/stretchr/testify/assert"
	"slices"
	"testing"
	"time"
)

// bucket is a storage with recordings of Galaxia and other files in it.
type bucket struct {
	sent  []Sent
	other int64
	logs  int64
	left  []string
	slow  bool  // What was taken out is still there when asked.
	fails error // Taking out does not work.
}

func (bucket *bucket) budget(limit int64) Budget {
	return Budget{
		Limit: limit,
		List: func(context.Context) (objects []Object, err error) {
			for _, sent := range bucket.sent {
				objects = append(objects, Object{"galaxia/" + sent.ID + "/film.mp4", sent.Bytes})
			}
			return append(objects, Object{"somebody's file.zip", bucket.other}, Object{"galaxia/0/robot.wpilog", bucket.logs}), nil
		},
		Sent: func() []Sent { return bucket.sent },
		TakeOut: func(id, why string) error {
			if bucket.fails != nil {
				return bucket.fails
			}
			bucket.left = append(bucket.left, id)
			if !bucket.slow {
				bucket.sent = slices.DeleteFunc(slices.Clone(bucket.sent), func(sent Sent) bool { return sent.ID == id })
			}
			return nil
		},
	}
}

func evening(number int) time.Time {
	return time.Date(2026, 12, number, 20, 0, 0, 0, time.UTC)
}

// days makes a recording of 2 GB for each day. Kept are those whose numbers are given.
func days(count int, kept ...int) (list []Sent) {
	for i := count; i >= 1; i-- { // Not in order.
		list = append(list, Sent{ID: fmt.Sprint(i), Started: evening(i), Bytes: 2 * GB, Kept: slices.Contains(kept, i), OnPC: true})
	}
	return list
}

func TestMakeRoom(t *testing.T) {
	for _, test := range []struct {
		name  string
		sent  []Sent
		other int64
		for_  Sent
		need  int64
		left  []string
		full  bool
	}{
		{name: "there is room", sent: days(3), for_: Sent{ID: "new", Started: evening(20)}, need: 3 * GB},
		{name: "the oldest goes", sent: days(4), for_: Sent{ID: "new", Started: evening(20)}, need: 2 * GB, left: []string{"1"}},
		{name: "as many as it takes", sent: days(4), for_: Sent{ID: "new", Started: evening(20)}, need: 4 * GB,
			left: []string{"1", "2"}},
		{name: "never what is kept", sent: days(4, 1, 2), for_: Sent{ID: "new", Started: evening(20)}, need: 2 * GB,
			left: []string{"3"}},
		{name: "all is kept", sent: days(4, 1, 2, 3, 4), for_: Sent{ID: "new", Started: evening(20)}, need: 2 * GB, full: true},
		{name: "nothing leaves in vain", sent: days(4, 1, 2, 3), for_: Sent{ID: "new", Started: evening(20)}, need: 4 * GB,
			full: true},
		{name: "somebody else's files stay and count", sent: days(1), other: 8 * GB,
			for_: Sent{ID: "new", Started: evening(20)}, need: 2 * GB, full: true},
		{name: "an old one does not push out newer ones", sent: days(4), for_: Sent{ID: "old", Started: evening(2).Add(-time.Hour)},
			need: 4 * GB, full: true},
		{name: "but one that is kept does", sent: days(4), for_: Sent{ID: "old", Started: evening(1).Add(-time.Hour), Kept: true},
			need: 2 * GB, left: []string{"1"}},
		{name: "not its own films", sent: days(4), for_: Sent{ID: "1", Started: evening(1), Kept: true}, need: 2 * GB,
			left: []string{"2"}},
		{name: "larger than all", sent: days(2), for_: Sent{ID: "new", Started: evening(20)}, need: 10 * GB, full: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			bucket := &bucket{sent: test.sent, other: test.other}
			err := bucket.budget(9*GB).MakeRoom(context.Background(), test.for_, test.need)
			assert.Equal(t, test.left, bucket.left)
			var full *Full
			assert.Equal(t, test.full, errors.As(err, &full), "%v", err)
			if !test.full {
				assert.NoError(t, err)
			}
		})
	}
}

func TestMakeRoomWaitsForWhatIsLeaving(t *testing.T) {
	bucket := &bucket{sent: days(4), slow: true}
	budget := bucket.budget(9 * GB)
	recording := Sent{ID: "new", Started: evening(20)}
	assert.ErrorIs(t, budget.MakeRoom(context.Background(), recording, 2*GB), ErrLeaving)
	// Asked again, the same one is asked to leave and not the next.
	assert.ErrorIs(t, budget.MakeRoom(context.Background(), recording, 2*GB), ErrLeaving)
	assert.Equal(t, []string{"1", "1"}, bucket.left)

	bucket.fails = errors.New("no internet")
	assert.EqualError(t, budget.MakeRoom(context.Background(), recording, 2*GB), "no internet")
}

func TestKeepPressedWhileOthersLeave(t *testing.T) {
	bucket := &bucket{sent: days(4)}
	budget := bucket.budget(9 * GB)
	takeOut := budget.TakeOut
	budget.TakeOut = func(id, why string) error {
		err := takeOut(id, why)
		for i := range bucket.sent {
			bucket.sent[i].Kept = bucket.sent[i].Kept || bucket.sent[i].ID == "2"
		}
		return err
	}
	// Two would have to go, and the second was marked in the meantime.
	err := budget.MakeRoom(context.Background(), Sent{ID: "new", Started: evening(20)}, 4*GB)
	assert.ErrorIs(t, err, ErrLeaving)
	assert.Equal(t, []string{"1"}, bucket.left)
}

func TestTrim(t *testing.T) {
	bucket := &bucket{sent: days(4, 1, 2)}
	left, err := bucket.budget(5 * GB).Trim(context.Background())
	assert.NoError(t, err)
	assert.Equal(t, 2, left)
	assert.Equal(t, []string{"3", "4"}, bucket.left)
	// What is kept stays, also when that is too much.
	left, err = bucket.budget(1 * GB).Trim(context.Background())
	assert.NoError(t, err)
	assert.Zero(t, left)
	room, err := bucket.budget(5 * GB).Left(context.Background())
	assert.NoError(t, err)
	assert.Equal(t, int64(1*GB), room)
}

func TestFullSaysWhatToDo(t *testing.T) {
	bucket := &bucket{sent: days(3, 1, 2, 3), other: 19 * GB / 10, logs: GB / 10}
	err := bucket.budget(9*GB).MakeRoom(context.Background(), Sent{ID: "new", Started: evening(20)}, 2*GB)
	assert.EqualError(t, err, "There is no room for its films in the cloud: they need 2.0 GB, and 8.0 GB of 9.0 GB are used. "+
		"This never leaves by itself: 6.0 GB marked Keep, 0.1 GB logs, 1.9 GB not from Galaxia. "+
		"Take Keep off some recordings, or choose more room on the DogLog page.")
}

func TestMonthly(t *testing.T) {
	for bytes, dollars := range map[int64]float64{0: 0, 9 * GB: 0, 10 * GB: 0, 10*GB + 1: 0.0185, 50 * GB: 0.74, 100 * GB: 1.665} {
		assert.InDelta(t, dollars, monthly(bytes), 1e-9, "%d", bytes)
	}
}
