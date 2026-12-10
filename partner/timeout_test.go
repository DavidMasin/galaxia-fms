package partner

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

// A partner that never answers (half-working venue internet) gives up after the client's limit, so that neither a
// Setup page nor the publish after a match waits for ever.
func TestAPartnerThatNeverAnswersGivesUp(t *testing.T) {
	release := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { <-release }))
	defer server.Close()
	defer close(release)
	saved := partnerHttpClient
	partnerHttpClient = &http.Client{Timeout: 100 * time.Millisecond}
	defer func() { partnerHttpClient = saved }()

	client := NewTbaClient("2026test", "id", "secret")
	client.BaseUrl = server.URL
	start := time.Now()
	_, err := client.getRequest("/api/v3/team/frc254")
	assert.Error(t, err)
	_, err = client.postRequest("matches", "update", []byte("[]"))
	assert.Error(t, err)
	nexus := NewNexusClient("2026test", "")
	nexus.BaseUrl = server.URL
	_, err = nexus.getRequest("/api/v1/event/2026test")
	assert.Error(t, err)
	assert.Less(t, time.Since(start), 5*time.Second)
	assert.Positive(t, saved.Timeout, "the real client has a limit")
}
