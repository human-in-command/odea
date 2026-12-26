package gemini

import (
	"bufio"
	"bytes"
	"encoding/json"
	"io"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const transcriptTailCheck = 64

type transcriptToolCall struct {
	Name string `json:"name"`
}

type transcriptEntry struct {
	StepIndex       *int                 `json:"step_index"`
	Type            string               `json:"type"`
	CreatedAt       string               `json:"created_at"`
	ToolCalls       []transcriptToolCall `json:"tool_calls"`
	InputTokens     int64                `json:"input_tokens"`
	CacheReadTokens int64                `json:"cache_read_tokens"`
	OutputTokens    int64                `json:"output_tokens"`
}

type transcriptState struct {
	working  bool
	since    string
	lastStep int
	known    bool
	bgKind   string
	modTime  time.Time
}

type transcriptSnapshot struct {
	offset      int64
	size        int64
	modTime     time.Time
	info        os.FileInfo
	head        []byte
	tail        []byte
	state       transcriptState
	steps       map[int]geminiStepTokens
	inProgress  bool
	turnStart   string
	endAt       string
	hasCommand  bool
	hasSubagent bool
	hasTimer    bool
}

type transcriptCursor struct {
	mu   sync.Mutex
	snap transcriptSnapshot
}

// parseTranscriptString (pure): parses a transcript snippet using the same
// state machine as incremental file reads.
func parseTranscriptString(queue string) (transcriptState, map[int]geminiStepTokens) {
	snap := emptyTranscriptSnapshot()
	var steps map[int]geminiStepTokens
	for _, raw := range strings.Split(queue, "\n") {
		if l, ok := parseTranscriptEntry([]byte(raw)); ok {
			snap.applyEntry(l, &steps)
		}
	}
	snap.finalizeState(time.Time{})
	return snap.state, steps
}

// transcriptStepTokens (pure): parses a transcript snippet and returns the
// counters of each step observed as a PLANNER_RESPONSE (indexed by
// step_index), plus whether any PLANNER_RESPONSE was read.
func transcriptStepTokens(queue string) (map[int]geminiStepTokens, bool) {
	_, out := parseTranscriptString(queue)
	return out, len(out) > 0
}

func emptyTranscriptSnapshot() transcriptSnapshot {
	return transcriptSnapshot{state: transcriptState{lastStep: -1}}
}

func parseTranscriptEntry(raw []byte) (transcriptEntry, bool) {
	s := bytes.TrimSpace(raw)
	if len(s) == 0 || s[0] != '{' || s[len(s)-1] != '}' {
		return transcriptEntry{}, false
	}
	var l transcriptEntry
	if json.Unmarshal(s, &l) != nil || l.StepIndex == nil || l.Type == "" {
		return transcriptEntry{}, false
	}
	return l, true
}

func (s *transcriptSnapshot) applyEntry(l transcriptEntry, steps *map[int]geminiStepTokens) {
	s.state.known = true
	if *l.StepIndex > s.state.lastStep {
		s.state.lastStep = *l.StepIndex
	}
	end := (l.Type == "PLANNER_RESPONSE" && len(l.ToolCalls) == 0) || l.Type == "ERROR_MESSAGE"
	if end {
		s.inProgress = false
		s.turnStart = ""
		if l.CreatedAt != "" {
			s.endAt = l.CreatedAt
		}
	} else if !s.inProgress {
		s.inProgress = true
		s.turnStart = l.CreatedAt
	} else if s.turnStart == "" && l.CreatedAt != "" {
		s.turnStart = l.CreatedAt
	}
	if l.Type == "USER_INPUT" || l.Type == "SYSTEM_MESSAGE" {
		s.hasCommand, s.hasSubagent, s.hasTimer = false, false, false
	} else {
		for _, tc := range l.ToolCalls {
			switch tc.Name {
			case "run_command":
				s.hasCommand = true
			case "invoke_subagent", "run_workflow":
				s.hasSubagent = true
			case "schedule":
				s.hasTimer = true
			}
		}
	}
	if l.Type == "PLANNER_RESPONSE" {
		if *steps == nil {
			*steps = maps.Clone(s.steps)
			if *steps == nil {
				*steps = map[int]geminiStepTokens{}
			}
		}
		(*steps)[*l.StepIndex] = geminiStepTokens{
			Input:     l.InputTokens,
			CacheRead: l.CacheReadTokens,
			Output:    l.OutputTokens,
		}
	}
}

func (s *transcriptSnapshot) finalizeState(modTime time.Time) {
	s.state.modTime = modTime
	if !s.state.known {
		s.state.working = false
		s.state.since = ""
		s.state.lastStep = -1
		s.state.bgKind = bgKindNone
		return
	}
	s.state.working = s.inProgress
	if s.inProgress {
		s.state.since = s.turnStart
	} else {
		s.state.since = s.endAt
	}
	switch {
	case s.hasCommand:
		s.state.bgKind = bgKindCommand
	case s.hasSubagent:
		s.state.bgKind = bgKindSubagent
	case s.hasTimer:
		s.state.bgKind = bgKindTimer
	default:
		s.state.bgKind = bgKindNone
	}
}

func shiftTail(buf []byte, chunk []byte) []byte {
	if len(chunk) >= transcriptTailCheck {
		return append(buf[:0], chunk[len(chunk)-transcriptTailCheck:]...)
	}
	total := len(buf) + len(chunk)
	if total <= transcriptTailCheck {
		return append(buf, chunk...)
	}
	drop := total - transcriptTailCheck
	if drop >= len(buf) {
		return append(buf[:0], chunk[drop-len(buf):]...)
	}
	copy(buf, buf[drop:])
	buf = buf[:len(buf)-drop]
	return append(buf, chunk...)
}

func (s *transcriptSnapshot) canResume(f *os.File, st os.FileInfo) bool {
	if s.offset <= 0 || s.info == nil || !os.SameFile(s.info, st) || st.Size() < s.offset || len(s.tail) == 0 {
		return false
	}
	if len(s.head) > 0 {
		hbuf := make([]byte, len(s.head))
		if _, err := f.ReadAt(hbuf, 0); err != nil || !bytes.Equal(hbuf, s.head) {
			return false
		}
	}
	if _, err := f.Seek(s.offset-int64(len(s.tail)), io.SeekStart); err != nil {
		return false
	}
	buf := make([]byte, len(s.tail))
	if _, err := io.ReadFull(f, buf); err != nil {
		return false
	}
	return bytes.Equal(buf, s.tail)
}

func (a *Agent) transcriptCursorFor(path string) *transcriptCursor {
	a.tmu.Lock()
	defer a.tmu.Unlock()
	if a.transcripts == nil {
		a.transcripts = map[string]*transcriptCursor{}
	}
	cur := a.transcripts[path]
	if cur == nil {
		cur = &transcriptCursor{snap: emptyTranscriptSnapshot()}
		a.transcripts[path] = cur
	}
	return cur
}

func (s *transcriptSnapshot) matches(st os.FileInfo) bool {
	return s.info != nil && os.SameFile(s.info, st) && st.Size() == s.size &&
		s.offset == s.size && st.ModTime().Equal(s.modTime) &&
		time.Since(st.ModTime()) >= 100*time.Millisecond
}

func (s *transcriptSnapshot) appendCompleteLine(line, headBuf, tailBuf []byte, steps *map[int]geminiStepTokens) ([]byte, []byte) {
	if len(headBuf) < transcriptTailCheck {
		need := min(transcriptTailCheck-len(headBuf), len(line))
		headBuf = append(headBuf, line[:need]...)
	}
	tailBuf = shiftTail(tailBuf, line)
	if l, ok := parseTranscriptEntry(line); ok {
		s.applyEntry(l, steps)
	}
	return headBuf, tailBuf
}

func (s *transcriptSnapshot) consume(f *os.File, st os.FileInfo) []byte {
	var nextSteps map[int]geminiStepTokens
	var tailing []byte
	headBuf := append([]byte(nil), s.head...)
	tailBuf := make([]byte, len(s.tail), transcriptTailCheck)
	copy(tailBuf, s.tail)
	committed := int64(0)
	br := bufio.NewReader(f)
	for {
		line, err := br.ReadBytes('\n')
		if len(line) > 0 {
			if line[len(line)-1] != '\n' {
				tailing = line
			} else {
				committed += int64(len(line))
				headBuf, tailBuf = s.appendCompleteLine(line, headBuf, tailBuf, &nextSteps)
			}
		}
		if err != nil {
			break
		}
	}
	if nextSteps != nil {
		s.steps = nextSteps
	}
	s.offset += committed
	s.size = st.Size()
	s.modTime = st.ModTime()
	s.info = st
	s.head = headBuf
	s.tail = append([]byte(nil), tailBuf...)
	s.finalizeState(st.ModTime())
	return tailing
}

func (s transcriptSnapshot) withTailing(tailing []byte, modTime time.Time) (transcriptState, map[int]geminiStepTokens) {
	if len(tailing) > 0 {
		if l, ok := parseTranscriptEntry(tailing); ok {
			var tmpSteps map[int]geminiStepTokens
			s.applyEntry(l, &tmpSteps)
			s.finalizeState(modTime)
			if tmpSteps != nil {
				return s.state, tmpSteps
			}
			return s.state, s.steps
		}
	}
	return s.state, s.steps
}

// #2548: readTranscript incrementally reads transcript.jsonl from the last
// committed line offset, resetting only on truncation or file replacement.
func (a *Agent) readTranscript(path string) (transcriptState, map[int]geminiStepTokens) {
	if path == "" {
		return transcriptState{lastStep: -1}, nil
	}
	cur := a.transcriptCursorFor(path)
	cur.mu.Lock()
	defer cur.mu.Unlock()

	st, err := os.Stat(path)
	if err != nil {
		cur.snap = emptyTranscriptSnapshot()
		return cur.snap.state, nil
	}
	if cur.snap.matches(st) {
		return cur.snap.state, cur.snap.steps
	}

	f, err := os.Open(path)
	if err != nil {
		cur.snap = emptyTranscriptSnapshot()
		return cur.snap.state, nil
	}
	defer func() { _ = f.Close() }()
	st, err = f.Stat()
	if err != nil {
		cur.snap = emptyTranscriptSnapshot()
		return cur.snap.state, nil
	}
	if !cur.snap.canResume(f, st) {
		cur.snap = emptyTranscriptSnapshot()
		if _, err := f.Seek(0, io.SeekStart); err != nil {
			return cur.snap.state, nil
		}
	}
	tailing := cur.snap.consume(f, st)
	return cur.snap.withTailing(tailing, st.ModTime())
}

func (a *Agent) readTranscriptSteps(conv string) (map[int]geminiStepTokens, int, bool) {
	ts, steps := a.readTranscript(a.transcriptPath(conv))
	return steps, ts.lastStep, ts.known
}

func (a *Agent) transcriptPath(conv string) string {
	if conv == "" || a.convsFolder == "" {
		return ""
	}
	return filepath.Join(filepath.Dir(a.convsFolder), "brain", conv, ".system_generated", "logs", "transcript.jsonl")
}

// lastTranscriptStep: the last complete `step_index` present in
// `transcript.jsonl` for `conv` (`-1` if absent or unreadable).
func (a *Agent) lastTranscriptStep(conv string) int {
	ts, _ := a.readTranscript(a.transcriptPath(conv))
	if !ts.known {
		return -1
	}
	return ts.lastStep
}
