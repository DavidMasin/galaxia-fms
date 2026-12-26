// Playing the last seconds again.

package stream

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/DavidMasin/galaxia-fms/obs"
	"time"
)

// keepReplayBuffer runs OBS's replay buffer while OBS streams or records. The buffer then costs next to nothing, as it
// holds the same encoded picture.
func (studio *Studio) keepReplayBuffer(ctx context.Context, status obs.Status) {
	var buffer struct {
		Active bool `json:"outputActive"`
	}
	if studio.director.Call(ctx, "GetReplayBufferStatus", nil, &buffer) != nil {
		buffer.Active = false
	}
	wanted := status.Streaming || status.Recording
	if wanted && !buffer.Active {
		_ = studio.director.Call(ctx, "StartReplayBuffer", nil, nil)
	} else if !wanted && buffer.Active {
		studio.lock.Lock()
		replaying := studio.replaying
		studio.lock.Unlock()
		if !replaying {
			_ = studio.director.Call(ctx, "StopReplayBuffer", nil, nil)
		}
	}
	studio.lock.Lock()
	studio.replayReady = buffer.Active
	studio.lock.Unlock()
}

// Replay plays the last seconds of the programme once more, slowly, and goes back to what was on air.
func (studio *Studio) Replay() error {
	studio.lock.Lock()
	config := studio.config.Replay
	if studio.replaying {
		studio.lock.Unlock()
		return errors.New("a replay is running")
	}
	if !studio.replayReady {
		studio.lock.Unlock()
		return errors.New("replays need a stream or a recording that is running")
	}
	studio.replaying = true
	studio.lock.Unlock()
	defer func() {
		studio.lock.Lock()
		studio.replaying = false
		studio.lock.Unlock()
	}()

	before := studio.director.Status().Scene
	if before == replayScene {
		before = allScene
	}
	studio.forgetEvents()
	err := studio.act(func(ctx context.Context) error {
		return studio.director.Call(ctx, "SaveReplayBuffer", nil, nil)
	})
	if err != nil {
		return err
	}
	var saved struct {
		Path string `json:"savedReplayPath"`
	}
	if !studio.await("ReplayBufferSaved", 10*time.Second, &saved) || saved.Path == "" {
		return errors.New("OBS did not save the replay")
	}
	studio.lock.Lock()
	studio.replayFile = saved.Path
	studio.own(saved.Path)
	studio.lock.Unlock()
	call := studio.director.Call
	err = studio.act(func(ctx context.Context) error {
		err := call(ctx, "SetInputSettings", object{"inputName": replayInput, "overlay": true, "inputSettings": object{
			"is_local_file": true, "local_file": saved.Path, "looping": false, "speed_percent": config.Speed,
			"restart_on_activate": true, "close_when_inactive": true}}, nil)
		if err != nil {
			return err
		}
		// Slow sound is only noise.
		_ = call(ctx, "SetInputMute", object{"inputName": replayInput, "inputMuted": true}, nil)
		return studio.show(ctx, replayScene)
	})
	if err != nil {
		return err
	}
	longest := time.Duration(replayBufferSec) * time.Second
	if length := studio.skipTo(config); length > 0 {
		longest = length
	}
	studio.await("MediaInputPlaybackEnded", longest+2*time.Second, nil)
	if studio.director.Status().Scene != replayScene {
		return nil // A person has put something else on air meanwhile.
	}
	return studio.act(func(ctx context.Context) error {
		return studio.show(ctx, before)
	})
}

// skipTo starts the replay so that only the last seconds of the file are played, and says how long that takes.
func (studio *Studio) skipTo(config ReplayConfig) time.Duration {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	for ctx.Err() == nil {
		var media struct {
			State    string   `json:"mediaState"`
			Duration *float64 `json:"mediaDuration"`
		}
		name := object{"inputName": replayInput}
		err := studio.director.Call(ctx, "GetMediaInputStatus", name, &media)
		if err == nil && media.State == "OBS_MEDIA_STATE_PLAYING" && media.Duration != nil && *media.Duration > 0 {
			length := time.Duration(*media.Duration) * time.Millisecond
			if wanted := time.Duration(config.Seconds) * time.Second; length > wanted {
				_ = studio.director.Call(ctx, "SetMediaInputCursor", object{"inputName": replayInput,
					"mediaCursor": (length - wanted).Milliseconds()}, nil)
				length = wanted
			}
			return length * 100 / time.Duration(config.Speed)
		}
		time.Sleep(50 * time.Millisecond)
	}
	return 0
}

func (studio *Studio) forgetEvents() {
	for {
		select {
		case <-studio.events:
		default:
			return
		}
	}
}

// await waits for an event from OBS and reads what it says.
func (studio *Studio) await(kind string, longest time.Duration, into any) bool {
	timeout := time.After(longest)
	for {
		select {
		case event := <-studio.events:
			if event.Type != kind {
				continue
			}
			return into == nil || json.Unmarshal(event.Data, into) == nil
		case <-timeout:
			return false
		}
	}
}
