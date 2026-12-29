//go:build !windows

package room

import "os/exec"

// lowly makes a command one of the lowest priority. A program's threads each have their own here, so it has to have it
// from the start.
func lowly(program string, arguments []string) (string, []string) {
	if nice, err := exec.LookPath("nice"); err == nil {
		return nice, append([]string{"-n", "19", program}, arguments...)
	}
	return program, arguments
}

func lower(int) {}
