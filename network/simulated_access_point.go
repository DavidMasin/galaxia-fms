// A pretend field access point, for the simulated field (galaxia-fms -simulate-access-point): it answers the same
// API as the real one (github.com/patfair/frc-radio-api) from inside the FMS, so that everything the FMS does with
// an access point can be tried on any computer. Each team put on it links at once, and uses a made-up amount of
// bandwidth that drifts between 1 and 3 Mbps. While the per-team bandwidth limit is on, Red 2 and Blue 2 also go over
// 5 Mbps for ten seconds in every minute, to show what a team over the limit looks like.

package network

import (
	"encoding/json"
	"io"
	"math"
	"net/http"
	"strings"
	"sync"
	"time"
)

// SimulatedAccessPoint, when set, is used in place of the access point at the configured address.
var SimulatedAccessPoint *SimulatedAccessPointApi

// simulatedAccessPointUrl is the address the access point is reached at when it is the simulated one.
const simulatedAccessPointUrl = "http://simulated-access-point"

// How long the simulated access point takes to apply a configuration.
const simulatedConfigureTime = 2 * time.Second

// The station names in the order the access point's status lists them.
var simulatedStations = []string{"red1", "red2", "red3", "blue1", "blue2", "blue3"}

// When in each minute, in seconds, a station goes over the limit for ten seconds.
var simulatedBursts = map[string]float64{"red2": 15, "blue2": 45}

// SimulatedAccessPointApi is the pretend access point. Now can be replaced, for tests.
type SimulatedAccessPointApi struct {
	Now func() time.Time

	mutex        sync.Mutex
	start        time.Time
	channel      int
	stations     map[string]stationConfiguration
	configuredAt time.Time
	bursts       bool
}

// SetBursts says whether Red 2 and Blue 2 go over 5 Mbps for ten seconds a minute: only while the limit is on.
func (sim *SimulatedAccessPointApi) SetBursts(on bool) {
	sim.mutex.Lock()
	defer sim.mutex.Unlock()
	sim.bursts = on
}

func NewSimulatedAccessPoint() *SimulatedAccessPointApi {
	return &SimulatedAccessPointApi{Now: time.Now, start: time.Now(), channel: 5}
}

// RoundTrip answers a request to the access point's API, so that the simulated access point can stand in for the
// network in an http.Client.
func (sim *SimulatedAccessPointApi) RoundTrip(request *http.Request) (*http.Response, error) {
	status, body := http.StatusNotFound, "not found"
	switch {
	case request.Method == http.MethodGet && request.URL.Path == "/status":
		data, _ := json.Marshal(sim.status())
		status, body = http.StatusOK, string(data)
	case request.Method == http.MethodPost && request.URL.Path == "/configuration":
		var configuration configurationRequest
		if request.Body == nil || json.NewDecoder(request.Body).Decode(&configuration) != nil {
			status, body = http.StatusBadRequest, "malformed configuration"
		} else {
			sim.configure(configuration)
			status, body = http.StatusAccepted, "New configuration received and will be applied asynchronously."
		}
	}
	if request.Body != nil {
		_ = request.Body.Close()
	}
	return &http.Response{
		StatusCode: status, Status: http.StatusText(status), Proto: "HTTP/1.1", ProtoMajor: 1, ProtoMinor: 1,
		Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body)), Request: request,
	}, nil
}

func (sim *SimulatedAccessPointApi) configure(configuration configurationRequest) {
	sim.mutex.Lock()
	defer sim.mutex.Unlock()
	sim.channel = configuration.Channel
	sim.stations = configuration.StationConfigurations
	sim.configuredAt = sim.Now()
}

func (sim *SimulatedAccessPointApi) status() accessPointStatus {
	sim.mutex.Lock()
	defer sim.mutex.Unlock()
	now := sim.Now()
	status := accessPointStatus{Channel: sim.channel, Status: "ACTIVE", StationStatuses: map[string]*stationStatus{}}
	if now.Sub(sim.configuredAt) < simulatedConfigureTime {
		status.Status = "CONFIGURING"
	}
	for i, station := range simulatedStations {
		config, ok := sim.stations[station]
		if !ok || status.Status != "ACTIVE" {
			status.StationStatuses[station] = nil
			continue
		}
		status.StationStatuses[station] = &stationStatus{
			Ssid: config.Ssid, IsLinked: true, RxRateMbps: 573.5, TxRateMbps: 288.2, SignalNoiseRatio: 38 + i,
			BandwidthUsedMbps: simulatedBandwidth(station, i, now.Sub(sim.start).Seconds(), sim.bursts),
			ConnectionQuality: "excellent",
		}
	}
	return status
}

// simulatedBandwidth is the made-up traffic of the robot at the given station, the given number of seconds after
// the simulated access point started, with or without the bursts over the limit.
func simulatedBandwidth(station string, index int, seconds float64, bursts bool) float64 {
	mbps := 1.0 + 0.35*float64(index) + 0.4*math.Sin(seconds/5+float64(index))
	if burst, ok := simulatedBursts[station]; ok && bursts {
		if into := math.Mod(seconds, 60) - burst; into >= 0 && into < 10 {
			mbps += 3.8
		}
	}
	return math.Round(mbps*1000) / 1000
}
