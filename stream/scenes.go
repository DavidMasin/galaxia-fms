// What this program makes in OBS: a scene collection and a profile of its own, so that scenes and settings made by
// hand are never touched, with a scene for every camera.

package stream

import (
	"context"
	"errors"
	"fmt"
	"github.com/DavidMasin/galaxia-fms/obs"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"
)

// The names in OBS. A camera's scene and source end with the camera's name.
const (
	collectionName = "Galaxia"
	profileName    = "Galaxia"

	cameraScene   = "Camera "
	allScene      = "All cameras"
	insetScene    = "Camera with insets"
	titleScene    = "Title"
	readyScene    = "Cameras kept ready"
	replayScene   = "Replay"
	cameraSource  = "Picture "
	overlayInput  = "Overlay"
	computerSound = "Computer sound"
	microphone    = "Microphone"
	delayFilter   = "As late as the cameras"
	replayInput   = "Last replay"
)

const (
	canvasWidth, canvasHeight = 1920, 1080
	// Cameras send 1280 pixels; drawing them larger in the browser would only cost.
	viewWidth, viewHeight = 1280, 720
	// OBS keeps this much of the programme to play again.
	replayBufferSec = 30
	maxInsets       = 4
	// Where the overlay draws the robot's values, with a margin on both sides. See #robot in overlay.css.
	valuesWidth, valuesTop = 380, 32
	// Where the overlay's score strip ends, with the match's name below it.
	stripBottom = 160
)

// caller sends OBS a request. Director.Call is one.
type caller func(ctx context.Context, requestType string, data any, into any) error

type object = map[string]any

// box is a place on the canvas.
type box struct{ x, y, width, height float64 }

// grid gives equal boxes of the canvas's shape for count cameras, and leaves this much of the left side free.
// Beside that free side they also stay clear of the match: the strip at the top, or the FMS's display at the bottom.
func grid(count int, free float64, strip bool) []box {
	if count == 0 {
		return nil
	}
	columns := int(math.Ceil(math.Sqrt(float64(count))))
	rows := (count + columns - 1) / columns
	width := (canvasWidth - free) / float64(columns)
	height := width * canvasHeight / canvasWidth
	start, end := 0.0, float64(canvasHeight)
	if free > 0 {
		// The room of the largest grid, below the strip or above the FMS's display.
		start = valuesTop
		if strip {
			start = stripBottom
		}
		end = start + (canvasWidth-free)*canvasHeight/canvasWidth
	}
	top := start + (end-start-height*float64(rows))/2
	boxes := []box{}
	for i := range count {
		row, column := i/columns, i%columns
		left := free
		if row == rows-1 {
			// The last row may be short; it stands in the middle.
			left += (canvasWidth - free - width*float64(count-row*columns)) / 2
		}
		boxes = append(boxes, box{left + width*float64(column), top + height*float64(row), width, height})
	}
	return boxes
}

// insets gives the small boxes down the right side.
func insets(count int) []box {
	const width, height, margin = 352, 198, 24
	boxes := []box{}
	for i := range min(count, maxInsets) {
		boxes = append(boxes, box{canvasWidth - width - margin, 200 + float64(i)*(height+margin/2), width, height})
	}
	return boxes
}

func (box box) transform() object {
	return object{
		"positionX": box.x, "positionY": box.y, "alignment": 5, // From the top left corner.
		"boundsType": "OBS_BOUNDS_SCALE_INNER", "boundsAlignment": 0, "boundsWidth": box.width,
		"boundsHeight": box.height, "rotation": 0,
	}
}

func browserSettings(address string, width, height int, sound bool) object {
	return object{
		"url": address, "width": width, "height": height, "fps_custom": false, "shutdown": false,
		"restart_when_active": false, "css": "", "reroute_audio": sound,
	}
}

func isCode(err error, codes ...int) bool {
	var refused *obs.RequestError
	if !errors.As(err, &refused) {
		return false
	}
	for _, code := range codes {
		if refused.Code == code {
			return true
		}
	}
	return false
}

// builder makes what is missing in OBS and leaves the rest as it is, so it can be run any number of times.
type builder struct {
	call    caller
	ctx     context.Context
	scenes  map[string]bool
	inputs  map[string]bool
	overlay string // The addresses of this program and of the camera receiver.
	cameras string
	delayMs int
	// What stays free of cameras at the left when all are shown.
	free  float64
	strip bool // The match is shown as the strip at the top.
}

func (builder *builder) look() error {
	var scenes struct {
		Scenes []struct {
			SceneName string `json:"sceneName"`
		} `json:"scenes"`
	}
	if err := builder.call(builder.ctx, "GetSceneList", nil, &scenes); err != nil {
		return err
	}
	builder.scenes = map[string]bool{}
	for _, scene := range scenes.Scenes {
		builder.scenes[scene.SceneName] = true
	}
	var inputs struct {
		Inputs []struct {
			InputName string `json:"inputName"`
		} `json:"inputs"`
	}
	if err := builder.call(builder.ctx, "GetInputList", nil, &inputs); err != nil {
		return err
	}
	builder.inputs = map[string]bool{}
	for _, input := range inputs.Inputs {
		builder.inputs[input.InputName] = true
	}
	return nil
}

func (builder *builder) scene(name string) error {
	if builder.scenes[name] {
		return nil
	}
	err := builder.call(builder.ctx, "CreateScene", object{"sceneName": name}, nil)
	if err == nil {
		builder.scenes[name] = true
	}
	return err
}

// place puts a source in a scene, making the source if there is none yet, and gives its number there. With box nil a
// source that is there already stays where a person may have moved it.
func (builder *builder) place(scene, input, kind string, settings object, at *box) (int, error) {
	var item struct {
		SceneItemID int `json:"sceneItemId"`
	}
	created := false
	if !builder.inputs[input] {
		err := builder.call(builder.ctx, "CreateInput", object{
			"sceneName": scene, "inputName": input, "inputKind": kind, "inputSettings": settings,
		}, &item)
		const unknownKind = 605
		var refused *obs.RequestError
		if kind == "browser_source" && errors.As(err, &refused) && refused.Code == unknownKind {
			return 0, errors.New("this OBS cannot show web pages, which the cameras' pictures are. Install the OBS " +
				"from obsproject.com")
		}
		if err != nil {
			return 0, fmt.Errorf("could not make %q: %w", input, err)
		}
		builder.inputs[input], created = true, true
	} else {
		err := builder.call(builder.ctx, "GetSceneItemId", object{"sceneName": scene, "sourceName": input}, &item)
		if isCode(err, 600) {
			created = true
			err = builder.call(builder.ctx, "CreateSceneItem", object{"sceneName": scene, "sourceName": input}, &item)
		}
		if err != nil {
			return 0, fmt.Errorf("could not put %q in %q: %w", input, scene, err)
		}
	}
	if at == nil && !created {
		return item.SceneItemID, nil
	}
	if at == nil {
		at = &box{0, 0, canvasWidth, canvasHeight}
	}
	return item.SceneItemID, builder.call(builder.ctx, "SetSceneItemTransform", object{
		"sceneName": scene, "sceneItemId": item.SceneItemID, "sceneItemTransform": at.transform(),
	}, nil)
}

func (builder *builder) camera(scene string, camera camera, at *box) (int, error) {
	return builder.place(scene, cameraSource+camera.Name, "browser_source",
		browserSettings(builder.cameras+camera.View, viewWidth, viewHeight, false), at)
}

// top puts the overlay in a scene, above everything else.
func (builder *builder) top(scene string) error {
	id, err := builder.place(scene, overlayInput, "browser_source",
		browserSettings(builder.overlay+"/overlay", canvasWidth, canvasHeight, true), nil)
	if err != nil {
		return err
	}
	return builder.raise(scene, id)
}

// raise puts an item above the others in its scene.
func (builder *builder) raise(scene string, id int) error {
	var items struct {
		SceneItems []struct{} `json:"sceneItems"`
	}
	if err := builder.call(builder.ctx, "GetSceneItemList", object{"sceneName": scene}, &items); err != nil {
		return err
	}
	return builder.call(builder.ctx, "SetSceneItemIndex", object{
		"sceneName": scene, "sceneItemId": id, "sceneItemIndex": len(items.SceneItems) - 1,
	}, nil)
}

// build makes the scenes for these cameras, with the one called large, or the first, large among the insets.
func (builder *builder) build(cameras []camera, large string) error {
	if err := builder.look(); err != nil {
		return err
	}
	for _, scene := range []string{titleScene, replayScene, allScene, insetScene} {
		if err := builder.scene(scene); err != nil {
			return err
		}
	}
	replay := object{"is_local_file": true, "local_file": "", "looping": false, "restart_on_activate": true,
		"close_when_inactive": true, "clear_on_media_end": false}
	if _, err := builder.place(replayScene, replayInput, "ffmpeg_source", replay, nil); err != nil {
		return err
	}
	boxes := grid(len(cameras), builder.free, builder.strip)
	for i, camera := range cameras {
		scene := cameraScene + camera.Name
		if err := builder.scene(scene); err != nil {
			return err
		}
		if _, err := builder.camera(scene, camera, nil); err != nil {
			return err
		}
		// The address can change, when the receiver moves to another port or names its pages in another way.
		err := builder.call(builder.ctx, "SetInputSettings", object{"inputName": cameraSource + camera.Name,
			"inputSettings": object{"url": builder.cameras + camera.View}, "overlay": true}, nil)
		if err != nil {
			return err
		}
		if _, err := builder.camera(allScene, camera, &boxes[i]); err != nil {
			return err
		}
	}
	if err := builder.onlyListed(allScene, cameras, true); err != nil {
		return err
	}
	if err := builder.onlyListed(insetScene, cameras, false); err != nil {
		return err
	}
	if err := builder.keepReady(cameras, boxes); err != nil {
		return err
	}
	if err := builder.sounds(); err != nil {
		return err
	}
	for _, scene := range sortedNames(builder.scenes) {
		if ownScene(scene) && scene != insetScene {
			if err := builder.top(scene); err != nil {
				return err
			}
		}
	}
	err := builder.call(builder.ctx, "SetInputSettings", object{"inputName": overlayInput,
		"inputSettings": object{"url": builder.overlay + "/overlay"}, "overlay": true}, nil)
	if err != nil {
		return err
	}
	if err := builder.delay(); err != nil {
		return err
	}
	if len(cameras) > 0 {
		known := false
		for _, camera := range cameras {
			known = known || camera.Name == large
		}
		if !known {
			large = cameras[0].Name
		}
		return builder.insets(cameras, large)
	}
	return nil
}

// keepReady keeps the pages of all cameras running whatever is on air. OBS puts a page to sleep that no scene on air
// has in it, and each change to another camera would begin with up to a second of black. So all cameras are in one more
// scene, and that one stands beside the canvas in every other, where nobody sees it.
func (builder *builder) keepReady(cameras []camera, boxes []box) error {
	if err := builder.scene(readyScene); err != nil {
		return err
	}
	for i, camera := range cameras {
		if _, err := builder.camera(readyScene, camera, &boxes[i]); err != nil {
			return err
		}
	}
	if err := builder.onlyListed(readyScene, cameras, true); err != nil {
		return err
	}
	builder.inputs[readyScene] = true // A scene is put into another one just like a source.
	for _, scene := range sortedNames(builder.scenes) {
		if !ownScene(scene) {
			continue
		}
		if _, err := builder.place(scene, readyScene, "", nil, &box{canvasWidth + 16, 0, 32, 18}); err != nil {
			return err
		}
	}
	return nil
}

// sounds gives every scene the computer's sound and the microphone, muted when they are new: nobody should be heard on
// a stream without having asked for it. OBS gives a new scene collection no sound of its own.
func (builder *builder) sounds() error {
	var kinds struct {
		Kinds []string `json:"inputKinds"`
	}
	if err := builder.call(builder.ctx, "GetInputKindList", object{"unversioned": true}, &kinds); err != nil {
		return err
	}
	for _, sound := range [][2]string{{computerSound, "_output_capture"}, {microphone, "_input_capture"}} {
		kind := ""
		for _, one := range kinds.Kinds {
			// Windows, Linux and macOS each have their own.
			for _, system := range []string{"wasapi", "pulse", "coreaudio"} {
				if one == system+sound[1] {
					kind = one
				}
			}
		}
		if kind == "" {
			continue
		}
		for _, scene := range sortedNames(builder.scenes) {
			if !ownScene(scene) {
				continue
			}
			isNew := !builder.inputs[sound[0]]
			_, err := builder.place(scene, sound[0], kind, object{"device_id": "default"}, nil)
			if err == nil && isNew {
				err = builder.call(builder.ctx, "SetInputMute", object{"inputName": sound[0], "inputMuted": true}, nil)
			}
			if err != nil {
				return err
			}
		}
	}
	return nil
}

// ownScene tells this program's scenes from ones that a person has added to them.
func ownScene(name string) bool {
	switch name {
	case titleScene, replayScene, allScene, insetScene:
		return true
	}
	return strings.HasPrefix(name, cameraScene)
}

func sortedNames(set map[string]bool) []string {
	names := []string{}
	for name := range set {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// onlyListed hides the cameras in a scene that the receiver no longer lists, and with show brings the listed ones back.
// They are hidden and not removed: a camera that comes back finds its place.
func (builder *builder) onlyListed(scene string, cameras []camera, show bool) error {
	listed := map[string]bool{}
	for _, camera := range cameras {
		listed[cameraSource+camera.Name] = true
	}
	var items struct {
		SceneItems []struct {
			ID      int    `json:"sceneItemId"`
			Source  string `json:"sourceName"`
			Enabled bool   `json:"sceneItemEnabled"`
		} `json:"sceneItems"`
	}
	if err := builder.call(builder.ctx, "GetSceneItemList", object{"sceneName": scene}, &items); err != nil {
		return err
	}
	for _, item := range items.SceneItems {
		if !strings.HasPrefix(item.Source, cameraSource) || item.Enabled == listed[item.Source] ||
			(!item.Enabled && !show) {
			continue
		}
		err := builder.call(builder.ctx, "SetSceneItemEnabled", object{"sceneName": scene, "sceneItemId": item.ID,
			"sceneItemEnabled": listed[item.Source]}, nil)
		if err != nil {
			return err
		}
	}
	return nil
}

// delay holds the overlay's picture and sound back by the time that a camera's picture needs.
func (builder *builder) delay() error {
	settings := object{"delay_ms": builder.delayMs}
	err := builder.call(builder.ctx, "SetSourceFilterSettings", object{
		"sourceName": overlayInput, "filterName": delayFilter, "filterSettings": settings}, nil)
	if isCode(err, 600) {
		err = builder.call(builder.ctx, "CreateSourceFilter", object{"sourceName": overlayInput,
			"filterName": delayFilter, "filterKind": "gpu_delay", "filterSettings": settings}, nil)
	}
	if err != nil {
		return fmt.Errorf("could not delay the overlay: %w", err)
	}
	return builder.call(builder.ctx, "SetInputAudioSyncOffset",
		object{"inputName": overlayInput, "inputAudioSyncOffset": builder.delayMs}, nil)
}

// insets arranges the scene with one large camera and the others small.
func (builder *builder) insets(cameras []camera, large string) error {
	small := insets(len(cameras) - 1)
	place := func(camera camera, at *box, show bool) error {
		if at == nil {
			at = &box{0, 0, canvasWidth, canvasHeight}
		}
		id, err := builder.camera(insetScene, camera, at)
		if err != nil {
			return err
		}
		if err := builder.raise(insetScene, id); err != nil {
			return err
		}
		return builder.call(builder.ctx, "SetSceneItemEnabled",
			object{"sceneName": insetScene, "sceneItemId": id, "sceneItemEnabled": show}, nil)
	}
	for _, camera := range cameras {
		if camera.Name == large {
			if err := place(camera, nil, true); err != nil {
				return err
			}
		}
	}
	next := 0
	for _, camera := range cameras {
		if camera.Name == large {
			continue
		}
		show := camera.Live && next < len(small)
		at := &box{0, 0, 1, 1}
		if show {
			at = &small[next]
			next++
		}
		if err := place(camera, at, show); err != nil {
			return err
		}
	}
	return builder.top(insetScene)
}

// Which of OBS's lists says what is open now.
var (
	openProfile    = [2]string{"GetProfileList", "currentProfileName"}
	openScenes     = [2]string{"GetSceneCollectionList", "currentSceneCollectionName"}
	longestOpening = 10 * time.Second
)

// settle waits until OBS really has this profile or scene collection open. It answers the request for it before that,
// and whatever is written meanwhile lands in somebody's own.
func settle(ctx context.Context, call caller, list [2]string, name string) error {
	ctx, cancel := context.WithTimeout(ctx, longestOpening)
	defer cancel()
	for {
		var now map[string]any
		err := call(ctx, list[0], nil, &now)
		if err == nil && now[list[1]] == name {
			// In the middle of a change OBS refuses everything else.
			err = call(ctx, "GetSceneList", nil, nil)
			if err == nil {
				return nil
			}
		}
		if err != nil && !isCode(err, 207) {
			return err
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("OBS did not open %q", name)
		case <-time.After(20 * time.Millisecond):
		}
	}
}

var errBusy = errors.New("OBS is streaming or recording; stop that first")

// openCollection changes to this program's own scene collection and profile, making them the first time.
func openCollection(ctx context.Context, call caller, quality quality) error {
	// It may be somebody's own stream, with scenes of their own.
	for _, request := range []string{"GetStreamStatus", "GetRecordStatus"} {
		var output struct {
			Active bool `json:"outputActive"`
		}
		if err := call(ctx, request, nil, &output); err != nil {
			return err
		}
		if output.Active {
			return errBusy
		}
	}
	// OBS cannot change profiles while the buffer for replays runs.
	_ = call(ctx, "StopReplayBuffer", nil, nil)
	var collections struct {
		Current     string   `json:"currentSceneCollectionName"`
		Collections []string `json:"sceneCollections"`
	}
	if err := call(ctx, "GetSceneCollectionList", nil, &collections); err != nil {
		return err
	}
	var profiles struct {
		Current  string   `json:"currentProfileName"`
		Profiles []string `json:"profiles"`
	}
	if err := call(ctx, "GetProfileList", nil, &profiles); err != nil {
		return err
	}
	has := func(names []string, wanted string) bool {
		for _, name := range names {
			if name == wanted {
				return true
			}
		}
		return false
	}
	var err error
	if !has(profiles.Profiles, profileName) {
		err = call(ctx, "CreateProfile", object{"profileName": profileName}, nil)
	} else if profiles.Current != profileName {
		err = call(ctx, "SetCurrentProfile", object{"profileName": profileName}, nil)
	}
	if err != nil {
		return fmt.Errorf("could not open the profile: %w", err)
	}
	if err := settle(ctx, call, openProfile, profileName); err != nil {
		return err
	}
	if err := setQuality(ctx, call, quality); err != nil {
		return err
	}
	if !has(collections.Collections, collectionName) {
		if err := call(ctx, "CreateSceneCollection", object{"sceneCollectionName": collectionName}, nil); err != nil {
			return fmt.Errorf("could not make the scene collection: %w", err)
		}
		if err := settle(ctx, call, openScenes, collectionName); err != nil {
			return err
		}
		// Some versions of OBS let a new collection listen to the computer and its microphone from the start.
		return muteAll(ctx, call)
	}
	if collections.Current != collectionName {
		err := call(ctx, "SetCurrentSceneCollection", object{"sceneCollectionName": collectionName}, nil)
		if err != nil {
			return fmt.Errorf("could not open the scene collection: %w", err)
		}
		return settle(ctx, call, openScenes, collectionName)
	}
	return nil
}

// soundInput is one of the computer's sounds that OBS listens to.
type soundInput struct {
	Name  string `json:"name"`
	Muted bool   `json:"muted"`
}

func soundInputs(ctx context.Context, call caller) ([]soundInput, error) {
	var special map[string]*string
	if err := call(ctx, "GetSpecialInputs", nil, &special); err != nil {
		return nil, err
	}
	inputs := []soundInput{}
	for _, slot := range []string{"desktop1", "desktop2", "mic1", "mic2", "mic3", "mic4"} {
		if special[slot] == nil || *special[slot] == "" {
			continue
		}
		var state struct {
			InputMuted bool `json:"inputMuted"`
		}
		if err := call(ctx, "GetInputMute", object{"inputName": *special[slot]}, &state); err != nil {
			return nil, err
		}
		inputs = append(inputs, soundInput{*special[slot], state.InputMuted})
	}
	for _, name := range []string{computerSound, microphone} {
		var state struct {
			InputMuted bool `json:"inputMuted"`
		}
		err := call(ctx, "GetInputMute", object{"inputName": name}, &state)
		if err == nil {
			inputs = append(inputs, soundInput{name, state.InputMuted})
		} else if !isCode(err, 600) {
			return nil, err
		}
	}
	return inputs, nil
}

func muteAll(ctx context.Context, call caller) error {
	inputs, err := soundInputs(ctx, call)
	if err != nil {
		return err
	}
	for _, input := range inputs {
		if err := call(ctx, "SetInputMute", object{"inputName": input.Name, "inputMuted": true}, nil); err != nil {
			return err
		}
	}
	return nil
}

// setQuality sets the picture's size and the bitrate, and turns on the buffer that replays come from, in the open
// profile. It writes them as settings of the profile and has OBS open the profile again. The request that is meant for
// this, SetVideoSettings, can stop OBS 32.2 for good: it resets the picture on another thread than OBS itself does,
// and the two wait for each other.
func setQuality(ctx context.Context, call caller, quality quality) error {
	var profiles struct {
		Current  string   `json:"currentProfileName"`
		Profiles []string `json:"profiles"`
	}
	if err := call(ctx, "GetProfileList", nil, &profiles); err != nil {
		return err
	}
	if profiles.Current != profileName {
		return fmt.Errorf("OBS has the profile %q open, which is not this program's; press Set up OBS", profiles.Current)
	}
	settings := [][3]string{
		{"Video", "BaseCX", strconv.Itoa(canvasWidth)},
		{"Video", "BaseCY", strconv.Itoa(canvasHeight)},
		{"Video", "OutputCX", strconv.Itoa(quality.Width)},
		{"Video", "OutputCY", strconv.Itoa(quality.Height)},
		{"Video", "FPSType", "0"},
		{"Video", "FPSCommon", "30"},
		{"Output", "Mode", "Simple"},
		{"SimpleOutput", "VBitrate", strconv.Itoa(quality.Bitrate)},
		{"SimpleOutput", "ABitrate", "160"},
		{"SimpleOutput", "RecQuality", "Stream"}, // The same picture, encoded once.
		// A whole picture every two seconds. A recording that begins during a stream shares the stream's encoder and
		// can only start at one; left alone, that is up to eight seconds late.
		{"SimpleOutput", "UseAdvanced", "true"},
		{"SimpleOutput", "x264Settings", "keyint=60"},
		{"SimpleOutput", "RecRB", "true"},
		{"SimpleOutput", "RecRBTime", strconv.Itoa(replayBufferSec)},
	}
	changed := false
	for _, setting := range settings {
		name := object{"parameterCategory": setting[0], "parameterName": setting[1]}
		var now struct {
			Value *string `json:"parameterValue"`
		}
		if err := call(ctx, "GetProfileParameter", name, &now); err != nil {
			return fmt.Errorf("could not read the quality: %w", err)
		}
		if now.Value != nil && *now.Value == setting[2] {
			continue
		}
		changed = true
		name["parameterValue"] = setting[2]
		if err := call(ctx, "SetProfileParameter", name, nil); err != nil {
			return fmt.Errorf("could not set the quality: %w", err)
		}
	}
	if !changed {
		return nil
	}
	for _, other := range profiles.Profiles {
		if other == profiles.Current {
			continue
		}
		for _, name := range []string{other, profiles.Current} {
			if err := call(ctx, "SetCurrentProfile", object{"profileName": name}, nil); err != nil {
				return fmt.Errorf("could not open the profile again: %w", err)
			}
			if err := settle(ctx, call, openProfile, name); err != nil {
				return err
			}
		}
		return nil
	}
	return errors.New("the quality is set; close OBS and open it again to use it")
}

// cameraOf names the camera whose scene this is.
func cameraOf(scene string) (string, bool) {
	return strings.CutPrefix(scene, cameraScene)
}
