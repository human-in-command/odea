package turnspine

// The file helpers of counting a turn's steps while it runs. An adapter whose
// turn writes one event per line counts each step as the line is written: it
// keeps a Counted state on its conversation (persisted), reads the output
// beyond the state's offset, and adds what it finds. The parsing and the token
// sums stay in each adapter; only what every adapter uses unchanged is here.

import (
	"io"
	"os"
	"strings"
)

// Counted: how far the steps of one turn are in its conversation's total: the
// turn it counts, how far into its output it has read (whole lines), how many
// steps that was, and whether the turn is closed (settled).
type Counted struct {
	Key    string `json:"key"`    // the turn: its output file and start
	Offset int64  `json:"offset"` // bytes of the output already read (whole lines)
	Steps  int    `json:"steps"`  // steps already added to the total
	Done   bool   `json:"done,omitempty"`
}

// TurnKey (pure): what names a turn across restarts ("" when there is no turn).
func TurnKey(ev *Persisted) string {
	if ev == nil || ev.Output == "" {
		return ""
	}
	return ev.Output + "|" + ev.StartedAt
}

// WholeLines (pure): the part of a chunk made of complete lines.
func WholeLines(chunk string) string {
	if i := strings.LastIndexByte(chunk, '\n'); i >= 0 {
		return chunk[:i+1]
	}
	return ""
}

// ReadTail: a turn's output file from an offset (bounded), with the size the
// file had; a file shorter than the offset says the turn was restarted, and is
// read from its start.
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
