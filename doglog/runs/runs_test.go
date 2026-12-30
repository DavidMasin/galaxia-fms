package runs

import (
	"encoding/json"
	"github.com/DavidMasin/galaxia-fms/doglog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"regexp"
	"strings"
	"testing"
	"time"
)

func at(t *testing.T, text string) time.Time {
	moment, err := time.Parse(time.RFC3339Nano, text)
	require.NoError(t, err)
	return moment
}

func enable(t *testing.T) doglog.Recording {
	return doglog.Recording{
		ID: "2026-12-29 22-16-05 Robot enabled", Kind: "enable", Title: "Robot enabled",
		Started: at(t, "2026-12-29T22:16:05.1234567+02:00"), Seconds: 41.234,
		Films: []doglog.Film{
			{Name: "field-pc", Camera: "field-pc"}, {Name: "pi-red", Camera: "pi-red"},
			{Name: "field-pc_2", Camera: "field-pc"},
		},
		Robots: []doglog.Robot{{Team: 5987, Modes: []doglog.Mode{{Mode: "auto"}, {Mode: "disabled", At: 15}}}},
		Logs:   []doglog.LogFile{{Name: "field"}, {Name: "own", Own: true}},
	}
}

func TestEnable(t *testing.T) {
	recording := enable(t)
	run := For(recording, Options{Start: recording.Started.Add(-3 * time.Second).UTC()})
	assert.Regexp(t, `^galaxia-20261229-221605-enable-[0-9a-f]{6}$`, run.Key)
	assert.Regexp(t, `^galaxia/2026-12-29/22-16-05-enable-[0-9a-f]{6}/$`, run.Folder)
	assert.Equal(t, "2026-12-29T22:16:02+02:00", run.Details.Start)
	assert.Equal(t, 44.2, run.Details.Duration)
	assert.Equal(t, EventEnable, run.Details.Event)
	assert.Empty(t, run.Details.Match) // So the list shows its time.
	assert.Equal(t, 5987, run.Details.Team)
	assert.True(t, *run.Details.Auto)
	assert.False(t, *run.Details.Teleop)

	// Films of one camera are one camera in Studio.
	assert.Equal(t, []string{"Field pc", "Pi red", "Field pc"},
		[]string{run.Films[0].Camera, run.Films[1].Camera, run.Films[2].Camera})
	assert.Equal(t, run.Folder+"field-pc.mp4", run.Films[0].Path)
	assert.Equal(t, run.Folder+"field-pc_2.mp4", run.Films[2].Path)
	assert.Equal(t, run.Folder+"field-pc.mp4.jpg", run.Films[0].Poster)
	assert.Equal(t, "field-pc_2", run.Films[2].Name)

	assert.Regexp(t, `/20261229-221605-[0-9a-f]{6}-sent\.wpilog$`, run.Logs[0].Path)
	assert.Regexp(t, `/20261229-221605-[0-9a-f]{6}-robot\.wpilog$`, run.Logs[1].Path)

	// It is the same run when it is read from the disk again, with more known about it.
	data, err := json.Marshal(recording.Started)
	require.NoError(t, err)
	require.NoError(t, json.Unmarshal(data, &recording.Started))
	recording.Seconds, recording.Kept, recording.Robots = 50, true, nil
	again := For(recording, Options{})
	assert.Equal(t, run.Key, again.Key)
	assert.Equal(t, run.Films, again.Films)
	assert.Nil(t, again.Details.Auto) // Nobody knows, which is not the same as no.
}

func TestStartHasTheOffsetOfItsDay(t *testing.T) {
	israel, err := time.LoadLocation("Asia/Jerusalem")
	require.NoError(t, err)
	for _, one := range []struct{ utc, want string }{
		{"2026-12-29T20:16:05Z", "2026-12-29T22:16:05+02:00"},
		{"2027-07-01T20:16:05Z", "2027-07-01T23:16:05+03:00"},
	} {
		run := For(doglog.Recording{Kind: "enable", Started: at(t, one.utc).In(israel), Seconds: 1}, Options{})
		assert.Equal(t, one.want, run.Details.Start)
	}
}

func TestEventAndMatch(t *testing.T) {
	// Studio takes these for matches of a tournament, by the first letter.
	kinds := map[byte]bool{'P': true, 'Q': true, 'E': true}
	for _, one := range []struct {
		name         string
		recording    doglog.Recording
		event, match string
		isMatch      bool
	}{
		{"qualification", matchNamed("Qualification 12"), "Galil", "Q12", true},
		{"practice match", matchNamed("Practice 3"), "Galil", "P3", true},
		{"bracket", matchNamed("Match 5"), "Galil", "E5", true},
		{"final", matchNamed("Final 1"), "Galil", "E14", true},
		{"round", matchNamed("Semifinal 1-2"), "Galil", "E-SF1-2", true},
		{"typed", matchNamed("Noa's test 4"), "Galil", "", false},
		{"practice run", doglog.Recording{Kind: "match", Run: &doglog.PracticeRun{ID: 12, Part: "Noa"},
			Match: &doglog.Match{Name: "Practice"}}, EventPractice, "RUN12", false},
		{"practice timer", doglog.Recording{Kind: "match", Title: "Practice, Some game"}, EventPractice, "", false},
		{"by hand", doglog.Recording{Kind: "hand", Title: "Noa"}, EventHand, "", false},
		{"clip of a run", doglog.Recording{Kind: "clip", Run: &doglog.PracticeRun{ID: 12}}, EventClip, "", false},
	} {
		t.Run(one.name, func(t *testing.T) {
			details := For(one.recording, Options{Event: "Galil"}).Details
			assert.Equal(t, one.event, details.Event)
			assert.Equal(t, one.match, details.Match)
			if details.Match != "" {
				assert.Equal(t, one.isMatch, kinds[details.Match[0]])
				assert.NotContains(t, details.Match, " ") // Studio shows only the last word.
			}
		})
	}
	assert.Equal(t, EventMatch, For(matchNamed("Qualification 1"), Options{}).Details.Event)
}

func matchNamed(name string) doglog.Recording {
	return doglog.Recording{Kind: "match", Match: &doglog.Match{ID: 4, Name: name, Teams: []int{1, 2, 3}}}
}

// Whatever a person typed stays here. The camera's name does go out, unless there is another one for it.
func TestNoPersonsName(t *testing.T) {
	recording := enable(t)
	recording.Kind, recording.TitleTyped = "hand", true
	recording.ID, recording.Title = "2026-12-29 22-16-05 Noas test", "Noas test"
	recording.Match, recording.Run = &doglog.Match{ID: 1, Name: "Noas match"}, &doglog.PracticeRun{ID: 1, Part: "Noas part"}
	recording.Films = []doglog.Film{{Name: "noa-phone_2", Camera: "noa-phone"}, {Name: "phone-1", Camera: "phone-1"}}
	names := map[string]string{"noa-phone": "Stands"}
	for _, kind := range []string{"hand", "clip", "match", "enable", "noa"} {
		recording.Kind = kind
		run := For(recording, Options{CameraNames: names})
		data, err := json.Marshal(run)
		require.NoError(t, err)
		sent := strings.ReplaceAll(string(data), `"Name":"noa-phone_2"`, "") // This one says which film it is, here.
		assert.NotContains(t, strings.ToLower(sent), "noa")
		assert.Equal(t, run.Folder+"stands_2.mp4", run.Films[0].Path)
		assert.Equal(t, "Phone 1", run.Films[1].Camera)
		assert.Equal(t, run.Folder+"phone-1.mp4", run.Films[1].Path)

		// Another name in the same place gives the same key, so that the key says nothing of the name.
		other := recording
		other.ID = "2026-12-29 22-16-05 Dan"
		assert.Equal(t, run.Key, For(other, Options{}).Key)
	}
}

func TestNamesThatWouldMeet(t *testing.T) {
	recording := enable(t)
	names := map[string]string{"field-pc": "Side", "pi-red": "side!"}
	seen := map[string]bool{}
	for _, film := range For(recording, Options{CameraNames: names}).Films {
		assert.False(t, seen[film.Path], film.Path)
		seen[film.Path] = true
	}
	assert.Len(t, seen, 3)

	// Two in the same second, and two parts of one film.
	other := recording
	other.Started = other.Started.Add(time.Millisecond)
	assert.NotEqual(t, For(recording, Options{}).Key, For(other, Options{}).Key)
	recording.Kind, other = "clip", recording
	other.Kind, other.Seconds = "clip", 7
	assert.NotEqual(t, For(recording, Options{}).Key, For(other, Options{}).Key)

	// Every storage and every computer can take the paths.
	good := regexp.MustCompile(`^[a-z0-9][a-z0-9/_.-]*$`)
	recording.Films = []doglog.Film{{Camera: "", Name: ""}, {Camera: "מצלמה", Name: "מצלמה"},
		{Camera: "../x", Name: "../x"}, {Camera: strings.Repeat("a", 300), Name: strings.Repeat("a", 300)}}
	for _, film := range For(recording, Options{}).Films {
		assert.Regexp(t, good, film.Path)
		assert.NotContains(t, film.Path, "..")
		assert.NotEmpty(t, film.Camera)
		assert.True(t, IsOurs(film.Path))
	}
}

func TestStudioLink(t *testing.T) {
	assert.Empty(t, StudioLink(""))
	assert.Equal(t, "https://doglog.studio/runs/k57abc", StudioLink("k57abc"))
	assert.Equal(t, "https://doglog.studio/runs/a%2F..%2Fb%3Fc", StudioLink("a/../b?c"))
}
