package main

import (
	"errors"
	"os"
	"testing"
)

// TestRehearsal plays the whole evening, which takes about two minutes because the matches run on the clock.
func TestRehearsal(t *testing.T) {
	if testing.Short() {
		t.Skip("the matches run on the clock")
	}
	// The parts it plays with come in several pull requests. Once all are in main, this can go.
	for _, part := range []string{"../../automation/engine.go", "../../web/api_app.go"} {
		if _, err := os.Stat(part); err != nil {
			t.Skipf("the FMS here has no %s yet", part)
		}
	}
	findings, err := run("../..", false, t.Output())
	if errors.Is(err, errPortsTaken) {
		t.Skip(err)
	}
	if err != nil {
		t.Fatal(err)
	}
	for _, one := range failed(findings) {
		t.Errorf("%s: %s: %v", one.Part, one.What, one.Err)
	}
}
