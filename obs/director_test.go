package obs

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/DavidMasin/galaxia-fms/bus"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"strings"
	"testing"
	"time"
)

func TestWebsocketUrl(t *testing.T) {
	for _, testCase := range []struct{ address, want string }{
		{"", "ws://localhost:4455"},
		{"localhost", "ws://localhost:4455"},
		{"10.0.100.5:4456", "ws://10.0.100.5:4456"},
		{" ws://obs-pc:4455 ", "ws://obs-pc:4455"},
		{"wss://obs.example.org", "wss://obs.example.org:4455"},
	} {
		got, err := WebsocketUrl(testCase.address)
		require.NoError(t, err, testCase.address)
		assert.Equal(t, testCase.want, got, testCase.address)
	}
	_, err := WebsocketUrl("http://localhost:4455")
	assert.Error(t, err)
}

func TestFileNameFormat(t *testing.T) {
	assert.Equal(t, "Galaxia Scrimmage Q12 %CCYY-%MM-%DD %hh-%mm-%ss", FileNameFormat("Galaxia Scrimmage", "Q12"))
	assert.Equal(t, "Test match %CCYY-%MM-%DD %hh-%mm-%ss", FileNameFormat("", "T"))
	assert.Equal(t, "A-B- 100- Day-1 F1 %CCYY-%MM-%DD %hh-%mm-%ss", FileNameFormat("A/B: 100% Day?1", "F1"))
}

func TestDialWithPassword(t *testing.T) {
	fake := newFakeObs(t, "s3cret")
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	client, err := Dial(ctx, fake.address(), "s3cret")
	require.NoError(t, err)
	_, err = client.Request(ctx, "GetVersion", nil)
	assert.NoError(t, err)
	_, err = client.Request(ctx, "NoSuchRequest", nil)
	var requestError *RequestError
	assert.True(t, errors.As(err, &requestError))
	client.Close()

	_, err = Dial(ctx, fake.address(), "wrong")
	assert.ErrorIs(t, err, ErrAuthentication)
	_, err = Dial(ctx, fake.address(), "")
	assert.ErrorIs(t, err, ErrAuthentication)
}

type directorFixture struct {
	t        *testing.T
	bus      *bus.Bus
	fake     *fakeObs
	director *Director
}

func newDirectorFixture(t *testing.T, settings Settings) *directorFixture {
	fixture := &directorFixture{t: t, bus: bus.New(100), fake: newFakeObs(t, "pw")}
	settings.Enabled, settings.Address, settings.Password = true, fixture.fake.address(), "pw"
	fixture.director = NewDirector(fixture.bus)
	fixture.director.Configure(settings)
	fixture.director.Start()
	t.Cleanup(fixture.director.Stop)
	// Connected shows a moment before the first read of OBS's version and scenes has come back.
	fixture.waitFor("connected", func(status Status) bool { return status.Connected && status.ObsVersion != "" })
	return fixture
}

func (fixture *directorFixture) publish(eventType, match string) {
	fixture.bus.SetContext(func() (string, string) { return match, "" })
	fixture.bus.Publish(eventType, nil)
}

func (fixture *directorFixture) waitFor(what string, condition func(Status) bool) Status {
	deadline := time.Now().Add(3 * time.Second)
	for {
		status := fixture.director.Status()
		if condition(status) {
			return status
		}
		if time.Now().After(deadline) {
			fixture.t.Fatalf("timed out waiting for %s; status %+v", what, status)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// An OBS that is still starting takes the connection and refuses every request.
func TestDirectorWaitsForAnObsThatStarts(t *testing.T) {
	fake := newFakeObs(t, "")
	fake.notReady, fake.recording = 8, true
	director := NewDirector(bus.New(100))
	director.Configure(Settings{Enabled: true, Address: fake.address()})
	director.Start()
	t.Cleanup(director.Stop)
	fixture := &directorFixture{t: t, fake: fake, director: director}
	status := fixture.waitFor("the version", func(status Status) bool { return status.ObsVersion != "" })
	assert.Equal(t, "31.1.2", status.ObsVersion)
	assert.True(t, status.Recording)
	assert.Equal(t, "Idle", status.Scene)
}

func TestDirectorRecordsEachMatch(t *testing.T) {
	fixture := newDirectorFixture(t, Settings{
		RecordMatches: true, PreMatchScene: "Pre-match", MatchScene: "Match", ResultsScene: "Results",
		EventName: "Galaxia Scrimmage",
	})
	status := fixture.director.Status()
	assert.Equal(t, "31.1.2", status.ObsVersion)
	assert.Equal(t, []string{"Idle", "Pre-match", "Match", "Results"}, status.Scenes, "top first, as OBS shows them")
	assert.Equal(t, "Idle", status.Scene)

	fixture.publish("match.loaded", "Q12")
	fixture.waitFor("the pre-match scene", func(status Status) bool { return status.Scene == "Pre-match" })

	fixture.publish("match.countdown", "Q12")
	fixture.publish("match.started", "Q12")
	status = fixture.waitFor("recording", func(status Status) bool { return status.RecordingMatch == "Q12" })
	assert.Equal(t, "Match", status.Scene)
	fixture.publish("match.ended", "Q12")
	fixture.waitFor("the recording to stop", func(status Status) bool { return !status.Recording })

	recording, _, scene, fileFormat, files := fixture.fake.state()
	assert.False(t, recording)
	assert.Equal(t, "Match", scene)
	assert.Equal(t, []string{"Galaxia Scrimmage Q12 %CCYY-%MM-%DD %hh-%mm-%ss"}, files,
		"one recording for the countdown and the start, named after the match")
	assert.Equal(t, "%CCYY-%MM-%DD %hh-%mm-%ss", fileFormat, "the person's own file name format is put back")
	assert.Equal(t, "C:/Videos/recording-1.mkv", fixture.director.Status().LastFile)

	fixture.director.AudienceModeChanged("score")
	fixture.waitFor("the results scene", func(status Status) bool { return status.Scene == "Results" })
	assert.Equal(t, []string{
		"SetCurrentProgramScene", "SetCurrentProgramScene", "SetProfileParameter", "StartRecord",
		"SetProfileParameter", "StopRecord", "SetCurrentProgramScene",
	}, fixture.fake.requestTypes())
}

func TestDirectorKeepsRecordingAfterTheMatch(t *testing.T) {
	fixture := newDirectorFixture(t, Settings{RecordMatches: true, RecordAfterSec: 1})
	fixture.publish("match.countdown", "Q1")
	fixture.waitFor("recording", func(status Status) bool { return status.RecordingMatch == "Q1" })
	fixture.publish("match.ended", "Q1")
	status := fixture.waitFor("a stop time", func(status Status) bool { return status.StopsAt != nil })
	assert.True(t, status.Recording, "still recording the end of the match")
	fixture.waitFor("the recording to stop", func(status Status) bool { return !status.Recording })

	// A match that starts while the last one's end is still recording gets a file of its own.
	fixture.director.Configure(Settings{
		Enabled: true, Address: fixture.fake.address(), Password: "pw", RecordMatches: true, RecordAfterSec: 30,
	})
	fixture.publish("match.countdown", "Q2")
	fixture.waitFor("recording Q2", func(status Status) bool { return status.RecordingMatch == "Q2" })
	fixture.publish("match.aborted", "Q2")
	fixture.waitFor("a stop time", func(status Status) bool { return status.StopsAt != nil })
	fixture.fake.lock.Lock()
	fixture.fake.startErrors = 1 // The last file is still being written when the next one starts.
	fixture.fake.lock.Unlock()
	fixture.publish("match.countdown", "Q3")
	status = fixture.waitFor("recording Q3", func(status Status) bool { return status.RecordingMatch == "Q3" })
	assert.Nil(t, status.StopsAt)
	_, _, _, _, files := fixture.fake.state()
	require.Len(t, files, 3)
	assert.True(t, strings.HasPrefix(files[2], "Q3 "), files[2])
}

func TestDirectorCalledOffStart(t *testing.T) {
	fixture := newDirectorFixture(t, Settings{RecordMatches: true, PreMatchScene: "Pre-match", MatchScene: "Match"})
	fixture.publish("match.countdown", "T")
	fixture.waitFor("recording", func(status Status) bool { return status.RecordingMatch == "T" })
	fixture.publish("match.countdown_cancelled", "T")
	status := fixture.waitFor("the recording to stop", func(status Status) bool {
		return !status.Recording && status.Scene == "Pre-match"
	})
	last := status.Log[len(status.Log)-1].Text
	assert.Contains(t, last, "The start was called off; Saved Test match")
}

func TestDirectorLeavesAnotherRecordingAlone(t *testing.T) {
	fixture := newDirectorFixture(t, Settings{RecordMatches: true})
	fixture.fake.setRecording(true)
	assert.NoError(t, fixture.director.Command(context.Background(), CommandConnect))
	fixture.waitFor("recording", func(status Status) bool { return status.Recording })

	fixture.publish("match.countdown", "Q5")
	fixture.publish("match.ended", "Q5")
	status := fixture.waitFor("a log line", func(status Status) bool {
		return len(status.Log) > 0 && strings.Contains(status.Log[len(status.Log)-1].Text, "already recording")
	})
	assert.True(t, status.Recording)
	assert.Empty(t, status.RecordingMatch)
	assert.NotContains(t, fixture.fake.requestTypes(), "StartRecord")
	assert.NotContains(t, fixture.fake.requestTypes(), "StopRecord")
}

func TestDirectorCommands(t *testing.T) {
	fixture := newDirectorFixture(t, Settings{})
	ctx := context.Background()
	require.NoError(t, fixture.director.Command(ctx, CommandStartStream))
	fixture.waitFor("streaming", func(status Status) bool { return status.Streaming })
	require.NoError(t, fixture.director.Command(ctx, CommandStopStream))
	fixture.waitFor("not streaming", func(status Status) bool { return !status.Streaming })

	require.NoError(t, fixture.director.Command(ctx, CommandStartRecording))
	assert.Error(t, fixture.director.Command(ctx, CommandStartRecording))
	require.NoError(t, fixture.director.Command(ctx, CommandStopRecording))
	assert.Error(t, fixture.director.Command(ctx, "explode"))

	// Matches are not recorded unless the settings say so.
	fixture.publish("match.countdown", "Q1")
	fixture.publish("match.ended", "Q1")
	time.Sleep(50 * time.Millisecond)
	assert.Equal(t, []string{"StartStream", "StopStream", "StartRecord", "StopRecord"}, fixture.fake.requestTypes())
}

func TestDirectorReconnects(t *testing.T) {
	fixture := newDirectorFixture(t, Settings{})
	fixture.fake.dropConnections()
	// The status drops the connection and then gives the reason, in two steps, so wait for both.
	status := fixture.waitFor("the connection to drop", func(status Status) bool {
		return !status.Connected && status.Problem != ""
	})
	assert.Contains(t, status.Problem, "lost")
	fixture.waitFor("reconnected", func(status Status) bool { return status.Connected && status.Problem == "" })

	fixture.director.Configure(Settings{Enabled: false})
	status = fixture.waitFor("off", func(status Status) bool { return !status.Connected && !status.Enabled })
	assert.Empty(t, status.Problem)
	assert.Error(t, fixture.director.Command(context.Background(), CommandConnect))
}

func TestDirectorWrongPassword(t *testing.T) {
	fake := newFakeObs(t, "right")
	director := NewDirector(bus.New(10))
	director.Configure(Settings{Enabled: true, Address: fake.address(), Password: "wrong"})
	director.Start()
	defer director.Stop()
	err := director.Command(context.Background(), CommandConnect)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "WebSocket Server Settings")
	assert.False(t, director.Status().Connected)
}

func TestDirectorNotStarted(t *testing.T) {
	director := NewDirector(bus.New(10))
	director.Configure(Settings{Enabled: true})
	assert.Error(t, director.Command(context.Background(), CommandConnect))
	director.Stop() // Does nothing, and does not hang.
	assert.True(t, director.Status().Enabled)
}

func TestBeginningHeardAfterTheStop(t *testing.T) {
	director := NewDirector(bus.New(1))
	event := func(state string) {
		director.onObsEvent(Event{Type: "RecordStateChanged",
			Data: json.RawMessage(`{"outputState": "OBS_WEBSOCKET_OUTPUT_` + state + `"}`)})
	}
	director.stopping = true
	event("STARTED")
	assert.False(t, director.Status().Recording)
	event("STOPPED")
	event("STARTED") // Somebody starts one in OBS.
	assert.True(t, director.Status().Recording)
}
