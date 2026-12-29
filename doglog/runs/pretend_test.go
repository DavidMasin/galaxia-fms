package runs

import (
	"context"
	"github.com/DavidMasin/galaxia-fms/doglog"
	"github.com/DavidMasin/galaxia-fms/tools/pretend-doglog/pretend"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"net/http/httptest"
	"testing"
)

// The life of a run through the real client, against the pretend Cloud: after every step Cloud says what it should, and asking
// again changes nothing.
func TestLifeInThePretendCloud(t *testing.T) {
	cloud := pretend.New()
	server := httptest.NewServer(cloud)
	defer server.Close()
	client, err := doglog.New(server.URL, func(context.Context) (string, error) { return cloud.Key(), nil })
	require.NoError(t, err)
	ctx := context.Background()
	list := func() *Listing {
		listing, err := client.Runs(ctx)
		require.NoError(t, err)
		return listing
	}

	// Studio was first with one file.
	require.NoError(t, client.Apply(ctx, []Change{
		Add{Kind: Video, Path: "galaxia/a/field-pc.mp4", Size: 1000, Run: &RunRef{Key: "video:x"}}}))
	recording := enable(t)
	run := For(recording, Options{})
	real := &Record{Key: run.Key, Details: run.Details}
	for i, film := range run.Films {
		real.Files = append(real.Files, Stored{Video, film.Path, int64(1000 + i), film.Camera, number(-0.1)})
	}
	first := record()
	var was *Record
	id := ""
	for _, step := range []struct {
		name string
		want func() *Record
	}{
		{"first", func() *Record { return first }},
		{"later log", func() *Record {
			want := first.copy()
			want.Files = append(want.Files, Stored{Kind: Log, Path: "galaxia/a/x-robot.wpilog", Size: 5000})
			return want
		}},
		{"smaller, offset, name, details", func() *Record {
			want := was.copy()
			want.Files[0].Size, want.Files[0].Offset, want.Files[1].Camera = 10, number(0.5), "Stands"
			want.Details.Event, want.Details.Match = EventPractice, "RUN3"
			return want
		}},
		{"one film gone, another in", func() *Record {
			want := was.copy()
			want.Files[0] = Stored{Video, "galaxia/a/new.mp4", 5, "New", number(0)}
			return want
		}},
	} {
		want := step.want()
		plan := Changes(Round{Was: was, Want: want, Have: list()})
		require.NotEmpty(t, plan.Changes, step.name)
		require.NoError(t, client.Apply(ctx, plan.Changes), step.name)
		listing := list()
		for _, change := range plan.Changes {
			assert.True(t, listing.Has(change), "%s: %v", step.name, change)
		}
		found := listing.Run(RunRef{Key: want.Key})
		require.NotNil(t, found, step.name)
		assert.Equal(t, want.Details, found.Details, step.name)
		assert.Len(t, found.Files, len(want.Files), step.name)
		for _, file := range want.Files {
			there := listing.File(FileRef{Path: file.Path})
			require.NotNil(t, there, step.name)
			assert.Equal(t, file, Stored{there.Kind, there.Path, there.Size, there.Camera, there.Offset}, step.name)
		}
		if id != "" {
			assert.Equal(t, id, found.ID, step.name) // Links to it still work.
		}
		id = found.ID
		assert.Empty(t, Changes(Round{Was: want, Want: want, Have: listing}).Changes, step.name)
		assert.Empty(t, Changes(Round{Want: want, Have: listing}).Changes, step.name)
		was = want
	}

	// A person puts all of it into a run of their own, and later takes that away.
	var move []Change
	for _, file := range was.Files {
		move = append(move, Assign{File: FileRef{Path: file.Path}, Run: RunRef{Key: "2026/CAPH/Q18#x"}})
	}
	require.NoError(t, client.Apply(ctx, move))
	assert.Empty(t, Changes(Round{Was: was, Want: was, Have: list()}).Changes)
	want := was.copy()
	want.Files = append(want.Files, Stored{Kind: Log, Path: "galaxia/a/y.wpilog", Size: 7})
	require.NoError(t, client.Apply(ctx, Changes(Round{Was: was, Want: want, Have: list()}).Changes))
	require.Len(t, list().Runs, 1)
	assert.Len(t, list().Runs[0].Files, len(want.Files))
	require.NoError(t, client.Apply(ctx, []Change{doglog.RemoveRun{ID: list().Runs[0].ID}}))
	assert.Empty(t, Changes(Round{Was: want, Want: want, Have: list()}).Changes)
	require.NoError(t, client.Apply(ctx, Changes(Round{Was: want, Want: want, Have: list(), Again: true}).Changes))
	was = want

	require.NoError(t, client.Apply(ctx, Changes(Round{Want: real, Have: list()}).Changes))
	require.Len(t, list().Runs, 2)
	require.NoError(t, client.Apply(ctx, Changes(Round{Was: was, Have: list()}).Changes))
	require.NoError(t, client.Apply(ctx, Changes(Round{Was: real}).Changes))
	assert.Empty(t, list().Runs)
	assert.Empty(t, list().Loose)
}
