package stream

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestTheCameraNearTheRobotIsPreferred(t *testing.T) {
	robot := "[1, 0, 0.5]"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodGet, r.Method)
		assert.Equal(t, "/status.json", r.URL.Path)
		_, _ = w.Write([]byte(`{"connected": true, "robot": ` + robot + `, "cameras": [
			{"name": "near", "place": [3, 0], "live": true}, {"name": "far", "place": [9, 0], "live": true}]}`))
	}))
	studio := &Studio{follow: newReceiver(server.URL)}
	studio.watchFollow(context.Background())
	assert.Nil(t, studio.nearness, "nobody needs it")

	studio.config.Auto = AutoConfig{On: true, HoldSec: 6, LongSec: 60}
	studio.watchFollow(context.Background())
	assert.Equal(t, map[string]float64{"near": 1, "far": 0.25}, studio.nearness)

	pick := func(near, far int, current string) string {
		cameras := []camera{{Name: "near", Live: true, Activity: near}, {Name: "far", Live: true, Activity: far}}
		return choose(preferNear(cameras, studio.nearness), current, 10*time.Second, studio.config.Auto)
	}
	assert.Equal(t, "near", pick(30, 60, "near"), "people walk past the other one")
	assert.Equal(t, "near", pick(30, 30, "far"))
	assert.Equal(t, "far", pick(5, 40, "near"), "near the robot, but it sees nothing")

	assert.True(t, studio.steers, "films have to wait")

	robot = "null"
	studio.watchFollow(context.Background())
	assert.Nil(t, studio.nearness)
	assert.Equal(t, "far", pick(30, 60, "near"), "as without the follow program")
	server.Close()
	studio.watchFollow(context.Background())
	assert.False(t, studio.steers)
	assert.Nil(t, studio.nearness)
}
