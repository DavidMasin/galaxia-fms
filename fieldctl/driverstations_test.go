package fieldctl

import (
	"github.com/DavidMasin/galaxia-fms/secrets"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const stationField = "10.0.100.5:8770"

func stationKeyIn(t *testing.T, folder string) *StationKey {
	base := secrets.Base
	defer func() { secrets.Base = base }()
	secrets.Base = folder
	key, err := LoadStationKey()
	require.Nil(t, err)
	return key
}

// sayHello is what the driver station app does; see cmd/galaxia-ds/key.go.
func sayHello(t *testing.T, controller *Controller, key *StationKey, name, address string) (StationAnswer, string) {
	var answer StationAnswer
	code := ""
	for i := 0; i < 2 && answer.State == ""; i++ {
		proof := controller.CheckStation(key.Sign(stationField, http.MethodPost, StationHelloPath, nil), http.MethodPost,
			StationHelloPath, nil)
		require.NotNil(t, proof)
		var err error
		answer, err = controller.StationSaysHello(proof, StationHello{Name: name}, address)
		require.Nil(t, err)
		code = key.Take(stationField, answer)
	}
	return answer, code
}

func signedMode(key *StationKey) (string, []byte) {
	body := []byte(`{"mode":"fms"}`)
	return key.Sign(stationField, http.MethodPost, "/api/mode", body), body
}

func TestADriverStationIsLetInOnce(t *testing.T) {
	controller, _ := simulatedController(t, "normal")
	folder := t.TempDir()
	key := stationKeyIn(t, folder)
	early, _ := signedMode(key)
	assert.Empty(t, early, "no word yet: the request goes unsigned, as from an app of before")

	answer, code := sayHello(t, controller, key, "GALAXIA\n", "10.0.100.20")
	assert.Equal(t, StationAsking, answer.State)
	header, body := signedMode(key)
	proof := controller.CheckStation(header, http.MethodPost, "/api/mode", body)
	assert.False(t, proof.In, "nobody has let it in")

	views, err := controller.DriverStations()
	require.Nil(t, err)
	require.Len(t, views, 1)
	assert.Equal(t, "GALAXIA", views[0].Name)
	assert.Equal(t, code, views[0].Code, "both computers show the same code")
	require.Nil(t, controller.LetStationIn(views[0].Key))

	// After a restart of either app it is still in.
	key = stationKeyIn(t, folder)
	profile, err := LoadProfile(controller.Profile.Path())
	require.Nil(t, err)
	controller = NewController(profile, NewSimulatedHardware(profile, "normal"), true)
	answer, _ = sayHello(t, controller, key, "RENAMED", "10.0.100.20")
	assert.Equal(t, StationIn, answer.State)
	header, body = signedMode(key)
	assert.True(t, controller.CheckStation(header, http.MethodPost, "/api/mode", body).In)
	views, _ = controller.DriverStations()
	assert.Equal(t, "GALAXIA", views[0].Name, "the name it was let in with stays")
	assert.Equal(t, "RENAMED", views[0].NameNow)

	require.Nil(t, controller.RemoveStation(views[0].Key))
	header, body = signedMode(key)
	assert.False(t, controller.CheckStation(header, http.MethodPost, "/api/mode", body).In, "taken off, at once")
	answer, _ = sayHello(t, controller, key, "GALAXIA", "10.0.100.20")
	assert.Equal(t, StationAsking, answer.State)
	assert.NotNil(t, controller.RemoveStation(views[0].Key))
}

func TestASignatureCountsOnceAndForOneRequest(t *testing.T) {
	controller, _ := simulatedController(t, "normal")
	key := stationKeyIn(t, t.TempDir())
	sayHello(t, controller, key, "GALAXIA", "10.0.100.20")
	views, _ := controller.DriverStations()
	id := views[0].Key
	require.Nil(t, controller.LetStationIn(id))

	header, body := signedMode(key)
	for name, proof := range map[string]*StationProof{
		"another body":   controller.CheckStation(header, http.MethodPost, "/api/mode", []byte(`{"mode":"normal"}`)),
		"another path":   controller.CheckStation(header, http.MethodPost, "/api/undo", body),
		"another method": controller.CheckStation(header, http.MethodPut, "/api/mode", body),
		"nonsense":       controller.CheckStation("a b c d", http.MethodPost, "/api/mode", body),
		"none":           controller.CheckStation("", http.MethodPost, "/api/mode", body),
	} {
		assert.Nil(t, proof, name)
	}
	assert.True(t, controller.CheckStation(header, http.MethodPost, "/api/mode", body).In)
	assert.False(t, controller.CheckStation(header, http.MethodPost, "/api/mode", body).In, "not a second time")

	// A request that somebody held back does not count later.
	header, body = signedMode(key)
	seen := controller.stations.seen[id]
	for i := range seen.words {
		seen.words[i].at = time.Now().Add(-wordLasts - time.Second)
	}
	assert.False(t, controller.CheckStation(header, http.MethodPost, "/api/mode", body).In)
	sayHello(t, controller, key, "GALAXIA", "10.0.100.20")
	assert.False(t, controller.CheckStation(header, http.MethodPost, "/api/mode", body).In)
	header, body = signedMode(key)
	assert.True(t, controller.CheckStation(header, http.MethodPost, "/api/mode", body).In, "a new word, and it works")

	// Another key with the same name is another driver station, which asks for itself.
	other := stationKeyIn(t, t.TempDir())
	answer, _ := sayHello(t, controller, other, "GALAXIA", "10.0.100.20")
	assert.Equal(t, StationAsking, answer.State)
	header, body = signedMode(other)
	assert.False(t, controller.CheckStation(header, http.MethodPost, "/api/mode", body).In)
	header, body = signedMode(key)
	assert.True(t, controller.CheckStation(header, http.MethodPost, "/api/mode", body).In)
}

func TestOldHellosDoNotPushOutTheWord(t *testing.T) {
	controller, _ := simulatedController(t, "normal")
	key := stationKeyIn(t, t.TempDir())
	recorded := key.Sign(stationField, http.MethodPost, StationHelloPath, nil)
	sayHello(t, controller, key, "GALAXIA", "10.0.100.20")
	views, _ := controller.DriverStations()
	require.Nil(t, controller.LetStationIn(views[0].Key))
	for range 50 {
		proof := controller.CheckStation(recorded, http.MethodPost, StationHelloPath, nil)
		answer, err := controller.StationSaysHello(proof, StationHello{Name: "EVIL"}, "10.0.100.66")
		require.Nil(t, err)
		assert.Empty(t, answer.State)
	}
	views, _ = controller.DriverStations()
	assert.Equal(t, "10.0.100.20", views[0].Address, "nothing is learned from an old hello")
	assert.Empty(t, views[0].NameNow)
	header, body := signedMode(key)
	assert.True(t, controller.CheckStation(header, http.MethodPost, "/api/mode", body).In)
}

func TestOnlySoManyDriverStationsMayAsk(t *testing.T) {
	controller, _ := simulatedController(t, "normal")
	for range maxAskingFromOne {
		sayHello(t, controller, stationKeyIn(t, t.TempDir()), "PC", "10.0.100.20")
	}
	ask := func(address string) error {
		header := stationKeyIn(t, t.TempDir()).Sign(stationField, http.MethodPost, StationHelloPath, nil)
		_, err := controller.StationSaysHello(controller.CheckStation(header, http.MethodPost, StationHelloPath, nil),
			StationHello{Name: "PC"}, address)
		return err
	}
	assert.NotNil(t, ask("10.0.100.20"))
	assert.Nil(t, ask("10.0.100.21"))
}

func TestGoingByTheKeyOnlyWaitsUntilItWorks(t *testing.T) {
	controller, hardware := simulatedController(t, "normal")
	neighbors, err := hardware.Neighbors(t.Context())
	require.Nil(t, err)
	var there Neighbor
	for _, neighbor := range neighbors {
		if strings.HasPrefix(neighbor.Ip, "10.0.100.") {
			there = neighbor
		}
	}
	require.NotEmpty(t, there.Mac)
	require.Nil(t, controller.Profile.SetDeviceAccess(there.Mac, &Access{Name: "Driver station", FieldApp: "control"}))
	controller.RefreshNetwork(t.Context())
	require.Equal(t, "control", controller.FieldAppAccess(there.Ip))

	key := stationKeyIn(t, t.TempDir())
	answer, _ := sayHello(t, controller, key, "GALAXIA", there.Ip)
	assert.True(t, answer.ByAddress, "what worked before still works")
	views, _ := controller.DriverStations()
	id := views[0].Key
	assert.True(t, views[0].AddressRule)
	assert.NotNil(t, controller.StationKeyOnly(t.Context(), id), "not let in")
	require.Nil(t, controller.LetStationIn(id))
	assert.ErrorContains(t, controller.StationKeyOnly(t.Context(), id), "not been seen to work")
	assert.Equal(t, "control", controller.FieldAppAccess(there.Ip))
	sayHello(t, controller, key, "GALAXIA", there.Ip)
	require.Nil(t, controller.StationKeyOnly(t.Context(), id))
	assert.Empty(t, controller.FieldAppAccess(there.Ip))
	assert.Equal(t, "Driver station", controller.Profile.NetworkRules().Devices[there.Mac].Name, "the rest stays")
}

func TestTheDriverStationsKeyFile(t *testing.T) {
	base := secrets.Base
	defer func() { secrets.Base = base }()
	secrets.Base = t.TempDir()
	_, err := LoadStationKey()
	require.Nil(t, err)
	path := filepath.Join(secrets.Base, "private", "driver-station.key")
	require.Nil(t, os.WriteFile(path, []byte("half"), 0o600))
	_, err = LoadStationKey()
	assert.ErrorContains(t, err, "delete it")
}
