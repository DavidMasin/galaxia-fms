package notices

import (
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

type clock struct{ at time.Time }

func (clock *clock) pass(length time.Duration) { clock.at = clock.at.Add(length) }

func testFeed(t *testing.T) (*Feed, *clock) {
	clock := &clock{time.Now()}
	feed := New(filepath.Join(t.TempDir(), "notices.json"))
	feed.now = func() time.Time { return clock.at }
	return feed, clock
}

func low(text string) Notice {
	return Notice{Key: "battery", Kind: Battery, Level: Warning, Title: "Low", Text: text}
}

func TestANoticeIsToldOnce(t *testing.T) {
	feed, clock := testFeed(t)
	changes, stop := feed.Watch()
	defer stop()
	feed.Raise(low("11.7 V"))
	<-changes
	first := feed.List()[0]
	clock.pass(time.Minute)
	feed.Raise(low("11.7 V"))
	assert.Empty(t, changes, "nothing is new")
	feed.Raise(low("11.6 V"))
	<-changes
	require.Len(t, feed.List(), 1)
	now := feed.List()[0]
	assert.Equal(t, first.Id, now.Id)
	assert.Equal(t, first.At, now.At)
	assert.Equal(t, "11.6 V", now.Text)

	// Worse is news.
	worse := low("10 V")
	worse.Level = Problem
	feed.Raise(worse)
	require.Len(t, feed.List(), 1)
	assert.Greater(t, feed.List()[0].Id, first.Id)
	// So is what the source says is.
	second := feed.List()[0].Id
	worse.Again = true
	feed.Raise(worse)
	require.Len(t, feed.List(), 1)
	assert.Greater(t, feed.List()[0].Id, second)
}

func TestWhatComesAndGoesIsNotToldEachTime(t *testing.T) {
	feed, clock := testFeed(t)
	feed.Raise(low("a"))
	id := feed.List()[0].Id
	for range 5 {
		clock.pass(time.Minute)
		feed.Clear("battery")
		assert.NotNil(t, feed.List()[0].OverAt)
		clock.pass(time.Minute)
		feed.Raise(low("a"))
	}
	require.Len(t, feed.List(), 1)
	assert.Equal(t, id, feed.List()[0].Id)
	assert.Equal(t, 6, feed.List()[0].Count)
	assert.Nil(t, feed.List()[0].OverAt)

	feed.Clear("battery")
	feed.Clear("battery")
	feed.Clear("unknown")
	clock.pass(sameNews)
	feed.Raise(low("a"))
	require.Len(t, feed.List(), 2)
	assert.Greater(t, feed.List()[0].Id, id)
}

func TestTheFeedIsKept(t *testing.T) {
	feed, clock := testFeed(t)
	require.NoError(t, feed.Save())
	assert.NoFileExists(t, feed.path)
	feed.Raise(low("a"))
	id := feed.List()[0].Id
	feed.SetSeen("dana", id+1000)
	feed.SetSeen("", id)
	require.NoError(t, feed.Save())

	again := New(feed.path)
	again.now = feed.now
	require.Len(t, again.List(), 1)
	assert.NotNil(t, again.List()[0].OverAt, "nobody knows whether it is still so")
	assert.Equal(t, id, again.Seen("dana"), "nobody has seen what is to come")
	assert.Zero(t, again.Seen("tal"))
	again.SetSeen("dana", 1)
	assert.Equal(t, id, again.Seen("dana"))
	// The computer's clock may have been put back.
	clock.pass(-time.Hour)
	other := low("b")
	other.Key = "other"
	again.Raise(other)
	assert.Greater(t, again.List()[0].Id, id)
}

func TestTheFeedStaysSmall(t *testing.T) {
	feed, clock := testFeed(t)
	feed.Raise(low("still so"))
	for i := range mostNotices * 2 {
		notice := low("a")
		notice.Key = strconv.Itoa(i)
		feed.Raise(notice)
		feed.Clear(notice.Key)
	}
	list := feed.List()
	assert.Len(t, list, mostNotices)
	assert.Equal(t, "battery", list[len(list)-1].Key)
	clock.pass(keptFor + time.Second)
	assert.Len(t, feed.List(), 1)
}

func TestWordsFromOutside(t *testing.T) {
	feed, _ := testFeed(t)
	notice := low("Bob\u202e's\n\n  laptop\x00 " + strings.Repeat("é", 1000))
	notice.Page, notice.Level = "//elsewhere.example", "loud"
	feed.Raise(notice)
	got := feed.List()[0]
	assert.True(t, strings.HasPrefix(got.Text, "Bob's laptop é"), got.Text)
	assert.Len(t, []rune(got.Text), mostText)
	assert.Empty(t, got.Page)
	assert.Equal(t, Warning, got.Level)
}
