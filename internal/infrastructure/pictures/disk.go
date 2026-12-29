package pictures

import (
	"errors"
	"io"
	"syscall"

	"github.com/kipit-labs/kipitchat/internal/domain"
)

const (
	// keepFree is what people's files leave free on the disk, for the database beside them to go on writing: past it
	// they are refused.
	keepFree = 256 << 20
	// checkEvery is how much of a file is written between two looks at the disk.
	checkEvery = 1 << 20
)

// freeSpace is how many bytes are free on the disk dir is on; a variable, for tests.
var freeSpace = func(dir string) (uint64, error) {
	var st syscall.Statfs_t
	if err := syscall.Statfs(dir, &st); err != nil {
		return 0, err
	}
	return st.Bavail * uint64(st.Bsize), nil
}

// roomy reads r while the disk dir is on has room: ErrDiskFull once it hasn't.
type roomy struct {
	r    io.Reader
	dir  string
	left int // to read before the next look
}

func (r *roomy) Read(p []byte) (int, error) {
	if r.left <= 0 {
		free, err := freeSpace(r.dir)
		if err != nil {
			return 0, err
		}
		if free < keepFree+checkEvery {
			return 0, domain.ErrDiskFull
		}
		r.left = checkEvery
	}
	n, err := r.r.Read(p[:min(len(p), r.left)])
	r.left -= n
	return n, err
}

// full is err, or ErrDiskFull when it is the disk's or a quota's end.
func full(err error) error {
	if errors.Is(err, syscall.ENOSPC) || errors.Is(err, syscall.EDQUOT) {
		return domain.ErrDiskFull
	}
	return err
}
