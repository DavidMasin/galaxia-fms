package fieldctl

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

// What Galaxia answered, or failed to, is said in words David can act on.
func TestGalaxiaProblemsAreSaidPlainly(t *testing.T) {
	answer := func(handler http.HandlerFunc) error {
		server := httptest.NewServer(handler)
		defer server.Close()
		fms := NewFms(FmsSettings{Url: server.URL})
		fms.Client.Timeout = 200 * time.Millisecond
		_, err := fms.Devices(context.Background())
		return err
	}

	// Galaxia's pages answer errors as plain text.
	err := answer(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "there is no device 7; reload the page.", http.StatusNotFound)
	})
	assert.ErrorContains(t, err, "there is no device 7; reload the page.")

	// Something else on the port answers a page that is not JSON.
	err = answer(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte("<html>Welcome to nginx</html>"))
	})
	assert.ErrorContains(t, err, "could not be read")
	assert.ErrorContains(t, err, "is it Galaxia FMS")

	// Galaxia is there but stuck.
	err = answer(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-time.After(2 * time.Second):
		}
	})
	assert.ErrorContains(t, err, "did not answer in time")
}
