package machine

import (
	"os"
	"path/filepath"
	"time"
)

type BinaryStamp struct {
	Binary   string
	Resolved string
	Size     int64
	ModTime  time.Time
}

func (stamp BinaryStamp) Equal(other BinaryStamp) bool {
	return stamp.Binary == other.Binary &&
		stamp.Resolved == other.Resolved &&
		stamp.Size == other.Size &&
		stamp.ModTime.Equal(other.ModTime)
}

func StampBinary(binary string) (BinaryStamp, bool) {
	if binary == "" {
		return BinaryStamp{}, false
	}
	info, err := os.Stat(binary)
	if err != nil {
		return BinaryStamp{}, false
	}
	resolved, err := filepath.EvalSymlinks(binary)
	if err != nil {
		resolved = binary
	}
	return BinaryStamp{
		Binary:   binary,
		Resolved: resolved,
		Size:     info.Size(),
		ModTime:  info.ModTime(),
	}, true
}
