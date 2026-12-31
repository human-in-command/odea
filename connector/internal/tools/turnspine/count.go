package turnspine

import (
	"io"
	"os"
	"strings"
)

type Counted struct {
	Key    string `json:"key"`
	Offset int64  `json:"offset"`
	Steps  int    `json:"steps"`
	Done   bool   `json:"done,omitempty"`
}

func TurnKey(ev *Persisted) string {
	if ev == nil || ev.Output == "" {
		return ""
	}
	return ev.Output + "|" + ev.StartedAt
}

func WholeLines(chunk string) string {
	if i := strings.LastIndexByte(chunk, '\n'); i >= 0 {
		return chunk[:i+1]
	}
	return ""
}

// A file shorter than the offset means the turn was restarted: it is read from its start.
func ReadTail(path string, offset int64) (string, int64, bool) {
	f, err := os.Open(path)
	if err != nil {
		return "", 0, false
	}
	defer func() { _ = f.Close() }()
	info, err := f.Stat()
	if err != nil {
		return "", 0, false
	}
	if offset > info.Size() {
		offset = 0
	}
	if _, err := f.Seek(offset, io.SeekStart); err != nil {
		return "", 0, false
	}
	b, err := io.ReadAll(io.LimitReader(f, 64<<20))
	if err != nil {
		return "", 0, false
	}
	return string(b), info.Size(), true
}
