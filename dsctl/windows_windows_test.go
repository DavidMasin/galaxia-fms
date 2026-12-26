package dsctl

import (
	"github.com/stretchr/testify/assert"
	"sync"
	"testing"
	"time"
)

// The app's page, the stop panel and the loop that keeps the windows in place all look for windows and screens at the
// same time. Looking must not depend on what another search is doing.
func TestWindowsAndScreensAreFoundFromManyPlacesAtOnce(t *testing.T) {
	alone, err := Monitors()
	assert.Nil(t, err)
	var searches sync.WaitGroup
	end := time.Now().Add(3 * time.Second)
	for range 8 {
		searches.Add(1)
		go func() {
			defer searches.Done()
			for time.Now().Before(end) {
				FindWindow("no-such-program.exe")
				monitors, err := Monitors()
				if err != nil || !assert.Equal(t, alone, monitors) {
					return
				}
			}
		}()
	}
	searches.Wait()
}
