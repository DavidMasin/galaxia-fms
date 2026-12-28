//go:build !windows

package camera

import "path/filepath"

func hasBattery() bool {
	batteries, _ := filepath.Glob("/sys/class/power_supply/BAT*")
	return len(batteries) > 0
}
