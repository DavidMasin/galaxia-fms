// A stand-in for OBS that keeps profiles, scene collections, scenes and inputs, as far as this package uses them.

package stream

import (
	"context"
	"encoding/json"
	"github.com/DavidMasin/galaxia-fms/obs"
	"sync"
)

type fakeItem struct {
	id        int
	source    string
	enabled   bool
	transform object
}

func (item *fakeItem) MarshalJSON() ([]byte, error) {
	return json.Marshal(object{"sceneItemId": item.id, "sourceName": item.source, "sceneItemEnabled": item.enabled})
}

type fakeCollection struct {
	scenes  map[string][]*fakeItem
	inputs  map[string]object
	filters map[string]object
	muted   map[string]bool
}

type fakeObs struct {
	lock        sync.Mutex
	collections map[string]*fakeCollection
	collection  string
	profiles    map[string]map[string]string
	profile     string
	program     string
	nextID      int
	requests    []string
	streaming   bool
	coming      string // The profile that opens after a few more looks at the list.
	wait        int
	loaded      map[string]string // The settings that each profile was last opened with.
}

func newFakeCollection() *fakeCollection {
	return &fakeCollection{scenes: map[string][]*fakeItem{"Scene": {}}, inputs: map[string]object{},
		filters: map[string]object{},
		muted:   map[string]bool{"Desktop Audio": false, "Mic/Aux": false}}
}

func newFakeObs() *fakeObs {
	return &fakeObs{collections: map[string]*fakeCollection{"Mine": newFakeCollection()}, collection: "Mine",
		profiles: map[string]map[string]string{"Mine": {}}, profile: "Mine", program: "Scene"}
}

func (fake *fakeObs) open(profile string) {
	fake.profile, fake.coming, fake.loaded = profile, "", map[string]string{}
	if fake.profiles[profile] == nil {
		fake.profiles[profile] = map[string]string{}
	}
	for name, value := range fake.profiles[profile] {
		fake.loaded[name] = value
	}
}

func (fake *fakeObs) count(request string) int {
	count := 0
	for _, one := range fake.requests {
		if one == request {
			count++
		}
	}
	return count
}

func (fake *fakeObs) call(_ context.Context, request string, data any, into any) error {
	fake.lock.Lock()
	defer fake.lock.Unlock()
	fake.requests = append(fake.requests, request)
	encoded, _ := json.Marshal(data)
	asked := object{}
	_ = json.Unmarshal(encoded, &asked)
	answer, code := fake.handle(request, asked)
	if code != 0 {
		return &obs.RequestError{Request: request, Code: code}
	}
	if into == nil || answer == nil {
		return nil
	}
	encoded, _ = json.Marshal(answer)
	return json.Unmarshal(encoded, into)
}

func (fake *fakeObs) handle(request string, asked object) (any, int) {
	text := func(name string) string { value, _ := asked[name].(string); return value }
	now := fake.collections[fake.collection]
	find := func() *fakeItem {
		for _, item := range now.scenes[text("sceneName")] {
			if id, _ := asked["sceneItemId"].(float64); item.id == int(id) || item.source == text("sourceName") {
				return item
			}
		}
		return nil
	}
	add := func(source string) object {
		fake.nextID++
		now.scenes[text("sceneName")] = append(now.scenes[text("sceneName")],
			&fakeItem{id: fake.nextID, source: source, enabled: true})
		return object{"sceneItemId": fake.nextID}
	}
	switch request {
	case "GetStreamStatus":
		return object{"outputActive": fake.streaming}, 0
	case "GetRecordStatus", "StopReplayBuffer":
		return object{"outputActive": false}, 0
	case "SetSourceFilterSettings":
		if now.filters[text("sourceName")] == nil {
			return nil, 600
		}
		now.filters[text("sourceName")] = asked["filterSettings"].(object)
	case "CreateSourceFilter":
		now.filters[text("sourceName")] = asked["filterSettings"].(object)
	case "SetInputAudioSyncOffset":
	case "GetSceneCollectionList":
		names := []string{}
		for name := range fake.collections {
			names = append(names, name)
		}
		return object{"currentSceneCollectionName": fake.collection, "sceneCollections": names}, 0
	case "CreateSceneCollection":
		fake.collection = text("sceneCollectionName")
		fake.collections[fake.collection] = newFakeCollection()
	case "SetCurrentSceneCollection":
		fake.collection = text("sceneCollectionName")
	case "GetInputKindList":
		return object{"inputKinds": []string{"browser_source", "wasapi_input_capture", "wasapi_output_capture"}}, 0
	case "GetProfileList":
		// Like OBS, which answers first and changes the profile a moment later.
		if fake.coming != "" {
			if fake.wait--; fake.wait == 0 {
				fake.open(fake.coming)
			}
		}
		names := []string{}
		for name := range fake.profiles {
			names = append(names, name)
		}
		return object{"currentProfileName": fake.profile, "profiles": names}, 0
	case "CreateProfile", "SetCurrentProfile":
		fake.coming, fake.wait = text("profileName"), 3
	case "GetProfileParameter":
		value, ok := fake.profiles[fake.profile][text("parameterCategory")+"."+text("parameterName")]
		if !ok {
			return object{"parameterValue": nil}, 0
		}
		return object{"parameterValue": value}, 0
	case "SetProfileParameter":
		fake.profiles[fake.profile][text("parameterCategory")+"."+text("parameterName")] = text("parameterValue")
	case "GetSceneList":
		scenes := []object{}
		for name := range now.scenes {
			scenes = append(scenes, object{"sceneName": name})
		}
		return object{"scenes": scenes}, 0
	case "CreateScene":
		if now.scenes[text("sceneName")] != nil {
			return nil, 601
		}
		now.scenes[text("sceneName")] = []*fakeItem{}
	case "GetInputList":
		inputs := []object{}
		for name := range now.inputs {
			inputs = append(inputs, object{"inputName": name})
		}
		return object{"inputs": inputs}, 0
	case "CreateInput":
		if now.inputs[text("inputName")] != nil {
			return nil, 601
		}
		now.inputs[text("inputName")], _ = asked["inputSettings"].(object)
		return add(text("inputName")), 0
	case "SetInputSettings":
		for name, value := range asked["inputSettings"].(object) {
			now.inputs[text("inputName")][name] = value
		}
	case "GetSceneItemId":
		if item := find(); item != nil {
			return object{"sceneItemId": item.id}, 0
		}
		return nil, 600
	case "CreateSceneItem":
		return add(text("sourceName")), 0
	case "GetSceneItemList":
		return object{"sceneItems": now.scenes[text("sceneName")]}, 0
	case "SetSceneItemTransform":
		find().transform = asked["sceneItemTransform"].(object)
	case "SetSceneItemEnabled":
		find().enabled = asked["sceneItemEnabled"].(bool)
	case "SetSceneItemIndex":
		item, items := find(), []*fakeItem{}
		for _, one := range now.scenes[text("sceneName")] {
			if one != item {
				items = append(items, one)
			}
		}
		index := int(asked["sceneItemIndex"].(float64))
		now.scenes[text("sceneName")] = append(items[:index:index], append([]*fakeItem{item}, items[index:]...)...)
	case "GetSpecialInputs":
		return object{"desktop1": "Desktop Audio", "desktop2": nil, "mic1": "Mic/Aux"}, 0
	case "GetInputMute":
		muted, ok := now.muted[text("inputName")]
		if !ok {
			return nil, 600
		}
		return object{"inputMuted": muted}, 0
	case "SetInputMute":
		now.muted[text("inputName")] = asked["inputMuted"].(bool)
	default:
		return nil, 204
	}
	return nil, 0
}
