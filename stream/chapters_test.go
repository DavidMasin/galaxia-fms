package stream

import (
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"testing"
	"time"
)

func TestChapters(t *testing.T) {
	chapters := addChapter(nil, 95, "P1")
	assert.Empty(t, chapterText(chapters), "YouTube wants three")
	chapters = addChapter(chapters, 400, "P2")
	chapters = addChapter(chapters, 700, "P2")
	chapters = addChapter(chapters, 706, "P3") // Called off and another one started at once.
	assert.Equal(t, "0:00 Before the matches\n1:30 P1\n6:35 P2\n11:35 P3", chapterText(chapters))
	chapters = addChapter(chapters, 4005, "P1")
	assert.Equal(t, "0:00:00 Before the matches\n0:01:30 P1\n0:06:35 P2\n0:11:35 P3\n1:06:40 P1 (2)",
		chapterText(chapters))
	assert.Equal(t, []chapter{{0, "Test match"}}, addChapter(nil, 8, "T"), "the stream began with a match")
}

func TestChaptersOutliveTheProgram(t *testing.T) {
	studio := newTestStudio(t)
	assert.Empty(t, studio.chapters.List)
	began := time.Now().Add(-time.Hour)
	streamChapters{Began: began, List: []chapter{{0, "P1"}}}.save(studio.path)
	again, err := NewStudio(studio.path)
	require.NoError(t, err)
	assert.Equal(t, []chapter{{0, "P1"}}, again.chapters.List)
	assert.True(t, again.chapters.ofStream(began.Add(3*time.Second)))
	assert.False(t, again.chapters.ofStream(began.Add(20*time.Minute)), "another stream")
}
