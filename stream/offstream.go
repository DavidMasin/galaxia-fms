// Cameras that viewers must not see.

package stream

import (
	"fmt"
	"log"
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
	if off {
		config.Off = append(config.Off, name)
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
