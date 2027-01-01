package turnwatch

import (
	"bytes"
	"io"
	"os"
	"time"
)

const maxRead = 256 << 10

type Verdict int

const (
	Ignore Verdict = iota
	Stop
	Refused
)

const Patience = 2 * time.Minute

type Watch struct {
	Path  string
	Match func(line string) (reason string, verdict Verdict)

	offset       int64
	rest         []byte
	refusedSince time.Time
	written      int64
}

func (w *Watch) Next(written int64, now time.Time) (string, bool) {
	if written > w.written {
		w.refusedSince = time.Time{}
	}
	f, err := os.Open(w.Path)
	if err != nil {
		return "", false
	}
	defer func() { _ = f.Close() }()
	data, err := io.ReadAll(io.NewSectionReader(f, w.offset, maxRead))
	if err != nil {
		return "", false
	}
	w.offset += int64(len(data))
	lines := bytes.Split(append(w.rest, data...), []byte("\n"))
	w.rest = lines[len(lines)-1]
	if len(w.rest) > maxRead {
		w.rest = nil
	}
	for _, l := range lines[:len(lines)-1] {
		reason, verdict := w.Match(string(l))
		switch {
		case verdict == Stop:
			return reason, true
		case verdict != Refused:
		case w.refusedSince.IsZero():
			w.refusedSince, w.written = now, written
		case now.Sub(w.refusedSince) >= Patience:
			return reason, true
		}
	}
	return "", false
}
