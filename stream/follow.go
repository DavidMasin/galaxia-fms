// Where the robot is, from the program that finds it with the same cameras. Only read: nothing here can move a robot.

package stream

import (
	"context"
	"encoding/json"
	"math"
)

const (
	followAddress = "http://localhost:8794"
	// Nearer than this a camera is as near as another.
	besideRobot = 1.0
)

type followStatus struct {
	Connected bool      `json:"connected"` // To a robot.
	LookOnly  bool      `json:"look_only"` // It sends the robot nothing.
	Robot     []float64 `json:"robot"`     // x, y in metres, and where it points; null until it is found.
	Cameras   []struct {
		Name  string    `json:"name"`
		Place []float64 `json:"place"`
	} `json:"cameras"`
}

// nearness says for each camera how close it is to the robot: 1 for the nearest, half of that at twice the distance.
// It is nil when the robot's place is not known.
func (status followStatus) nearness() map[string]float64 {
	if !status.Connected || len(status.Robot) < 2 {
		return nil
	}
	distances, nearest := map[string]float64{}, math.Inf(1)
	for _, camera := range status.Cameras {
		if len(camera.Place) < 2 {
			continue
		}
		distance := math.Hypot(camera.Place[0]-status.Robot[0], camera.Place[1]-status.Robot[1])
		distances[camera.Name] = max(distance, besideRobot)
		nearest = min(nearest, distances[camera.Name])
	}
	for name, distance := range distances {
		distances[name] = nearest / distance
	}
	return distances
}

// preferNear counts movement up to twice in the cameras near the robot, so that people walking past another camera do
// not take the picture away from it. A camera that sees nothing move gains nothing: being near is not seeing.
func preferNear(cameras []camera, nearness map[string]float64) []camera {
	preferred := append([]camera{}, cameras...)
	for i := range preferred {
		if preferred[i].Activity >= quiet {
			preferred[i].Activity = int(float64(preferred[i].Activity) * (1 + nearness[preferred[i].Name]))
		}
	}
	return preferred
}

func (studio *Studio) watchFollow(ctx context.Context) {
	var nearness map[string]float64
	var status followStatus
	if config := studio.Config(); config.Auto.On || config.Films {
		data, err := studio.follow.get(ctx, "/status.json", 1<<20)
		if err == nil && json.Unmarshal(data, &status) == nil {
			nearness = status.nearness()
		}
	}
	studio.lock.Lock()
	studio.nearness = nearness
	studio.steers = status.Connected && !status.LookOnly
	studio.lock.Unlock()
}
