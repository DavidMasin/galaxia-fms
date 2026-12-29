package main

import (
	"fmt"
	"golang.org/x/sys/unix"
	"os"
	"runtime"
)

// inside does something on the computer's network. A socket stays on the network that it was opened on.
func (c *computer) inside(do func() error) error {
	if c == nil {
		return do()
	}
	done := make(chan error, 1)
	go func() {
		// The thread is never unlocked, so that it ends here and nothing else runs on that network by mistake.
		runtime.LockOSThread()
		namespace, err := os.Open("/run/netns/" + c.name)
		if err != nil {
			done <- err
			return
		}
		defer namespace.Close()
		if err = unix.Setns(int(namespace.Fd()), unix.CLONE_NEWNET); err != nil {
			done <- fmt.Errorf("going to the network of %s: %w", c.name, err)
			return
		}
		done <- do()
	}()
	return <-done
}
