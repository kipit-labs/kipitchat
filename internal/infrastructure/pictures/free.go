//go:build !js

package pictures

import "syscall"

// freeSpace is how many bytes are free on the disk dir is on; a variable, for tests.
var freeSpace = func(dir string) (uint64, error) {
	var st syscall.Statfs_t
	if err := syscall.Statfs(dir, &st); err != nil {
		return 0, err
	}
	return st.Bavail * uint64(st.Bsize), nil
}
