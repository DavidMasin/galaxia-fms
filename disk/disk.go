// Package disk says how much room there is on a disk.
package disk

import "fmt"

// almostFull is less room than an evening of matches can take, with their logs and a copy of the database after each.
const almostFull = 300 << 20

// Warning is what to tell people about the disk that the folder is on, or "" while there is room or nothing is known.
func Warning(folder string) string {
	return warning(folder, Free)
}

func warning(folder string, free func(folder string) (uint64, error)) string {
	bytes, err := free(folder)
	if err != nil || bytes >= almostFull {
		return ""
	}
	return fmt.Sprintf(
		"The disk of the FMS computer is almost full (%d MB left). Once it is full, match logs and copies of the "+
			"event are not kept. Make room on it.", bytes>>20,
	)
}
