package fieldctl

import (
	"github.com/stretchr/testify/assert"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"runtime"
	"testing"
	"time"
)

func TestStartFmsSaysAtOnceWhenGalaxiaCloses(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses a Unix program that exits at once")
	}
	exe, err := exec.LookPath("false")
	if err != nil {
		t.Skip("no false program")
	}
	profile := DefaultProfile()
	profile.Fms.Exe, profile.Fms.Url = exe, "http://127.0.0.1:1"
	profile.Fms.Args = []string{"-dev"}
	start := time.Now()
	err = (&RealHardware{Profile: profile}).StartFms(t.Context())
	if assert.Error(t, err) {
		assert.Contains(t, err.Error(), "closed as it started")
	}
	assert.Less(t, time.Since(start), 10*time.Second, "not the whole 30 s wait")
}

func TestGalaxiaServerAddress(t *testing.T) {
	assert.Equal(t, "10.0.100.5", galaxiaServerAddress(nil))
	assert.Equal(t, "", galaxiaServerAddress([]string{"-dev"}))
	assert.Equal(t, "", galaxiaServerAddress([]string{"--dev=true"}))
	assert.Equal(t, "10.0.100.5", galaxiaServerAddress([]string{"-dev=false"}))
	assert.Equal(t, "10.1.2.3", galaxiaServerAddress([]string{"-server-ip", "10.1.2.3"}))
	assert.Equal(t, "10.1.2.4", galaxiaServerAddress([]string{"-no-window", "--server-ip=10.1.2.4"}))
}

func TestStartFmsSaysWhenTheFieldAddressIsMissing(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses a Unix program that exits at once")
	}
	exe, err := exec.LookPath("false")
	if err != nil {
		t.Skip("no false program")
	}
	profile := DefaultProfile()
	profile.Fms.Exe, profile.Fms.Url = exe, "http://127.0.0.1:1"
	profile.Fms.Args = []string{"-server-ip", "203.0.113.77"} // an address no test machine has
	err = (&RealHardware{Profile: profile}).StartFms(t.Context())
	if assert.Error(t, err) {
		assert.Contains(t, err.Error(), "does not have 203.0.113.77")
	}
}

// Galaxia is told apart from another web server on its port, which it could not start beside.
func TestProbeFmsKnowsGalaxia(t *testing.T) {
	serve := func(handler http.HandlerFunc) string {
		server := httptest.NewServer(handler)
		t.Cleanup(server.Close)
		return server.URL
	}
	list := serve(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"games":[]}`))
	})
	locked := serve(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("WWW-Authenticate", `Bearer realm="galaxia-fms"`)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusUnauthorized)
	})
	someoneElse := serve(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		w.WriteHeader(http.StatusNotFound)
	})
	for url, want := range map[string][2]bool{
		list: {true, false}, locked: {true, false}, someoneElse: {false, true}, "http://127.0.0.1:1": {false, false},
	} {
		galaxia, other := probeFms(t.Context(), url)
		assert.Equal(t, want, [2]bool{galaxia, other}, url)
	}
	real := &RealHardware{Profile: DefaultProfile()}
	real.Profile.Fms.Url = someoneElse
	assert.ErrorContains(t, real.StartFms(t.Context()), "another program answers")
}
