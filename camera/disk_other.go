//go:build !windows

package camera

import "golang.org/x/sys/unix"

// freeSpace is how many bytes can still be written to the disk that the folder is on.
func freeSpace(folder string) (uint64, error) {
	var status unix.Statfs_t
	if err := unix.Statfs(folder, &status); err != nil {
		return 0, err
	}
	return uint64(status.Bavail) * uint64(status.Bsize), nil
}
