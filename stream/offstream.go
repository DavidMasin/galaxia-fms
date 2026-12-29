// Cameras that viewers must not see.

package stream

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"slices"
)

// onStream gives the cameras that viewers may see.
func onStream(cameras []camera) []camera {
	return slices.DeleteFunc(append([]camera{}, cameras...), func(one camera) bool { return one.Off })
}

// greet marks the cameras that are kept off the stream. One that has never been seen before and joins while the stream
// is live, such as somebody's phone, is kept off until a person lets it on: nobody has looked at its picture yet. It
// needs the lock.
func (studio *Studio) greet(cameras []camera, streaming bool) {
	config := &studio.config.Cameras
	first, changed := len(config.Seen) == 0, false
	for i, camera := range cameras {
		if !slices.Contains(config.Seen, camera.Name) {
			config.Seen, changed = append(slices.Clip(config.Seen), camera.Name), true
			if streaming && !first {
				config.Off = append(slices.Clip(config.Off), camera.Name)
				log.Printf("The camera %s is new and is kept off the stream.", camera.Name)
			}
		}
		cameras[i].Off = slices.Contains(config.Off, camera.Name)
	}
	if changed {
		if err := studio.config.save(studio.path); err != nil {
			log.Printf("Could not save which cameras have been seen: %v", err)
		}
	}
}

// KeepOff keeps a camera off the stream, or lets it on again. When viewers see it now, another one takes its place, or
// the title card when there is none.
func (studio *Studio) KeepOff(name string, off bool) error {
	studio.lock.Lock()
	at := slices.IndexFunc(studio.cameras, func(one camera) bool { return one.Name == name })
	if at < 0 {
		studio.lock.Unlock()
		return fmt.Errorf("there is no camera %q", name)
	}
	config := &studio.config.Cameras
	config.Off = slices.DeleteFunc(slices.Clone(config.Off), func(one string) bool { return one == name })
	config.FacesShown = slices.DeleteFunc(slices.Clone(config.FacesShown), func(one string) bool { return one == name })
	if off {
		config.Off = append(config.Off, name)
	} else if studio.cameras[at].Faces {
		config.FacesShown = append(config.FacesShown, name)
	}
	studio.cameras = slices.Clone(studio.cameras)
	studio.cameras[at].Off = off
	err := studio.config.save(studio.path)
	left, ready := onStream(studio.cameras), studio.ready
	layout, shown := studio.onAir(studio.director.Status().Scene)
	studio.lock.Unlock()
	if ready && off {
		if shown == name {
			next := firstLive(left)
			if next == "" {
				layout = LayoutTitle
			}
			if err := studio.Take(layout, next); err != nil {
				return err
			}
		}
	}
	if ready {
		// The scenes with several cameras.
		if err := studio.act(studio.build); err != nil {
			return err
		}
	}
	return err
}

// facesOf says of each camera whose films have faces blurred whether a person chose, with that, to have it on the stream
// all the same.
type facesOf map[string]bool

// faces asks the camera program, and says whether it can blur at all. What cannot be read says nothing new, so the
// answer is nil then.
func (receiver *receiver) faces(ctx context.Context) (faces facesOf, blurs bool) {
	data, err := receiver.get(ctx, "/blur.json", 1<<20)
	if err != nil {
		return nil, err != statusError(http.StatusNotFound)
	}
	var blur struct {
		Cameras map[string]struct {
			Faces     bool `json:"faces"`
			FacesLive bool `json:"faces_live"`
		} `json:"cameras"`
	}
	if json.Unmarshal(data, &blur) != nil {
		return nil, true
	}
	faces = facesOf{}
	for name, camera := range blur.Cameras {
		if camera.Faces {
			faces[name] = camera.FacesLive
		}
	}
	return faces, true
}

// keepFacesOff keeps the cameras off the stream that see faces nobody may see: finding faces in time for a live picture
// is too much for this computer. A person can let such a camera on. It needs the lock.
func (studio *Studio) keepFacesOff(faces facesOf) {
	if faces == nil {
		return
	}
	config := &studio.config.Cameras
	shown := slices.DeleteFunc(slices.Clone(config.FacesShown), func(name string) bool {
		_, there := faces[name]
		return !there
	})
	changed := len(shown) != len(config.FacesShown)
	config.FacesShown = shown
	for name, live := range faces {
		if live || slices.Contains(shown, name) || slices.Contains(config.Off, name) {
			continue
		}
		config.Off, changed = append(slices.Clip(config.Off), name), true
		log.Printf("Faces are to be blurred on the camera %s, so it is kept off the stream.", name)
		// Off what is on air too, and that takes the lock and OBS.
		go studio.report("the blur of faces", func() error { return studio.KeepOff(name, true) })
	}
	if changed {
		if err := studio.config.save(studio.path); err != nil {
			log.Printf("Could not save which cameras are kept off: %v", err)
		}
	}
}

func facesOnStream(cameras []camera) []string {
	names := []string{}
	for _, camera := range onStream(cameras) {
		if camera.Faces {
			names = append(names, camera.Label)
		}
	}
	return names
}
