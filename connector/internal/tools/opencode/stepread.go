package opencode

import (
	"bytes"
	"io"
	"os"
	"regexp"
	"sync"
)

// The server is read once per new step: a message handed to the turn enters only
// at a new step, which the stream announces as step_start.
var stepStartRe = regexp.MustCompile(`"type"\s*:\s*"step_start"`)

type stepRead struct {
	mu     sync.Mutex
	errs   string
	off    int64
	steps  int
	readAt int
	have   bool
	msgs   []sessionMessage
}

func (s *stepRead) advance(out string) int {
	f, err := os.Open(out)
	if err != nil {
		return s.steps
	}
	defer func() { _ = f.Close() }()
	if st, err := f.Stat(); err == nil && st.Size() < s.off {
		s.off, s.steps, s.have = 0, 0, false
	}
	if _, err := f.Seek(s.off, io.SeekStart); err != nil {
		return s.steps
	}
	b, err := io.ReadAll(io.LimitReader(f, 64<<20))
	if err != nil {
		return s.steps
	}
	end := bytes.LastIndexByte(b, '\n') + 1
	s.steps += len(stepStartRe.FindAll(b[:end], -1))
	s.off += int64(end)
	return s.steps
}

func (s *stepRead) read(out string, fetch func() ([]sessionMessage, error)) ([]sessionMessage, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	n := s.advance(out)
	if s.have && n == s.readAt {
		return s.msgs, true
	}
	msgs, err := fetch()
	if err != nil {
		return nil, false
	}
	s.msgs, s.readAt, s.have = msgs, n, true
	return msgs, true
}

func (a *Agent) readsFor(key, errs string) *stepRead {
	a.smu.Lock()
	defer a.smu.Unlock()
	if a.reads == nil {
		a.reads = map[string]*stepRead{}
	}
	r := a.reads[key]
	if r == nil || r.errs != errs {
		r = &stepRead{errs: errs}
		a.reads[key] = r
	}
	return r
}
