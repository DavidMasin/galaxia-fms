//go:build !windows

package join

import "os/exec"

func hideWindow(*exec.Cmd) {}
