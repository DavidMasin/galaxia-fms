// The scope: the last minute of every sensor, to be drawn above what the robot says of itself.

package bench

import (
	"github.com/DavidMasin/galaxia-fms/device"
	"github.com/DavidMasin/galaxia-fms/robotdata"
	"math"
	"strings"
	"time"
)

const (
	scopeLasts  = 60 * time.Second
	scopePoints = 3000
)

type point struct {
	at    time.Time
	value any // A number, true or false, or nil while the device is away.
}

func (seen *sensor) keep(channel *device.Channel, value any, at time.Time) {
	number, ok := value.(float64)
	if !ok {
		return
	}
	if channel.Type == device.TypeDigital {
		value = number != 0
	}
	if n := len(seen.points); n > 0 && seen.points[n-1].value == value {
		return // A value holds until the next one.
	}
	// The last one before the minute is kept, as it held at its beginning.
	drop, oldest := 0, at.Add(-scopeLasts)
	for drop+1 < len(seen.points) && seen.points[drop+1].at.Before(oldest) {
		drop++
	}
	seen.points = append(seen.points[max(drop, len(seen.points)-scopePoints):], point{at, value})
}

func (seen *sensor) gap(at time.Time) {
	if n := len(seen.points); n > 0 && seen.points[n-1].value != nil {
		seen.points = append(seen.points, point{at, nil})
	}
}

// History is the last seconds of the named sensors ("device/channel"), by seconds before now, as the Robot page has the
// robot's values.
func (b *Bench) History(names []string, length time.Duration) (time.Time, []robotdata.Series) {
	length = min(max(length, time.Second), scopeLasts)
	list := []robotdata.Series{}
	now := b.now()
	for _, name := range names {
		id, channelID, _ := strings.Cut(name, "/")
		one := robotdata.Series{Name: name, Kind: "number", Times: []float64{}, Values: []any{}}
		if info, ok := b.devices.Device(id); ok && info.Manifest != nil {
			if channel := info.Manifest.Channel(channelID); channel != nil {
				one.Unit = channel.Unit
				if channel.Type == device.TypeDigital {
					one.Kind = "flag"
				}
			}
		}
		b.mu.Lock()
		if seen := b.sensors[device.ChannelRef{Device: id, Channel: channelID}]; seen != nil {
			for i, point := range seen.points {
				before := now.Sub(point.at)
				if before > length {
					if i+1 < len(seen.points) && now.Sub(seen.points[i+1].at) >= length {
						continue
					}
					before = length
				}
				one.Times = append(one.Times, -math.Round(max(before, 0).Seconds()*1000)/1000)
				one.Values = append(one.Values, point.value)
			}
		}
		b.mu.Unlock()
		list = append(list, one)
	}
	return now.UTC(), list
}
