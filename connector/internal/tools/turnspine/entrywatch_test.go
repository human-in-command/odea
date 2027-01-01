package turnspine

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"odea/connector/internal/contract"
	"odea/connector/internal/machine"
)

func TestStdoutLineProvesEntry(t *testing.T) {
	t.Parallel()
	cases := map[string]struct {
		line string
		want bool
	}{
		"opencode step_start":          {line: `{"type":"step_start","sessionID":"ses_1","part":{"type":"step-start"}}`, want: true},
		"opencode text":                {line: `{"type":"text","sessionID":"ses_1","part":{"text":"ok"}}`, want: true},
		"opencode step_finish":         {line: `{"type":"step_finish","sessionID":"ses_1"}`, want: true},
		"opencode error":               {line: `{"type":"error","sessionID":"ses_1","error":{"name":"APIError"}}`, want: false},
		"vibe assistant":               {line: `{"role":"assistant","content":"hi","message_id":"m1"}`, want: true},
		"vibe tool":                    {line: `{"role":"tool","content":"ok","message_id":"m2"}`, want: true},
		"vibe system prompt":           {line: `{"role":"system","content":"sys","message_id":"m0"}`, want: false},
		"vibe user echo":               {line: `{"role":"user","content":"hi","message_id":"m1"}`, want: false},
		"cursor assistant":             {line: `{"type":"assistant","message":"hi"}`, want: true},
		"cursor result success":        {line: `{"type":"result","subtype":"success","result":"ok","session_id":"c1"}`, want: true},
		"cursor result error":          {line: `{"type":"result","subtype":"error","is_error":true,"result":"bad"}`, want: false},
		"pi session header":            {line: `{"type":"session","id":"p1"}`, want: false},
		"pi turn_start":                {line: `{"type":"turn_start"}`, want: false},
		"pi message_start system":      {line: `{"type":"message_start","message":{"role":"system"}}`, want: false},
		"pi message_end user":          {line: `{"type":"message_end","message":{"role":"user"}}`, want: false},
		"pi message_update":            {line: `{"type":"message_update","assistantMessageEvent":{"type":"thinking_delta"}}`, want: true},
		"pi tool_execution_start":      {line: `{"type":"tool_execution_start","toolName":"bash"}`, want: true},
		"pi message_end assistant":     {line: `{"type":"message_end","message":{"role":"assistant","stopReason":"stop"}}`, want: true},
		"pi message_end error":         {line: `{"type":"message_end","message":{"role":"assistant","stopReason":"error"}}`, want: false},
		"dsh status turn_start":        {line: `{"type":"status","phase":"turn_start","turn":1}`, want: false},
		"dsh status step_start":        {line: `{"type":"status","phase":"step_start","turn":1,"step":1}`, want: false},
		"dsh thinking":                 {line: `{"type":"thinking","text":"ok"}`, want: true},
		"dsh tool_call":                {line: `{"type":"tool_call","callId":"c1","tool":"bash"}`, want: true},
		"dsh final completed":          {line: `{"type":"final","reason":{"kind":"completed"},"text":"ok"}`, want: true},
		"dsh final error":              {line: `{"type":"final","reason":{"kind":"error","error":{"status":429}}}`, want: false},
		"grok text":                    {line: `{"type":"text","data":"hello"}`, want: true},
		"grok usage":                   {line: `{"type":"usage","input_tokens":10}`, want: true},
		"grok end stop":                {line: `{"type":"end","stopReason":"stop"}`, want: true},
		"grok end error stopReason":    {line: `{"type":"end","stopReason":"error"}`, want: false},
		"grok end aborted stop_reason": {line: `{"type":"end","stop_reason":"aborted"}`, want: false},
		"grok end http 429":            {line: `{"type":"end","status":429}`, want: false},
		"grok end statusCode 500":      {line: `{"type":"end","statusCode":500}`, want: false},
		"non-json log line":            {line: `INFO starting tool`, want: false},
		"malformed json":               {line: `{"type":"step_start"`, want: false},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if got := StdoutLineProvesEntry(tc.line); got != tc.want {
				t.Fatalf("StdoutLineProvesEntry(%q) = %v, want %v", tc.line, got, tc.want)
			}
		})
	}
}

func TestStdoutLineProvesEntryRejectsRecorded429Fixtures(t *testing.T) {
	t.Parallel()
	fixtures := []string{
		filepath.Join("..", "pi", "testdata", "turn_429_final.jsonl"),
		filepath.Join("..", "dsh", "testdata", "turn_429_final.jsonl"),
	}
	for _, path := range fixtures {
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("read %s: %v", path, err)
		}
		for i, line := range strings.Split(string(raw), "\n") {
			if StdoutLineProvesEntry(line) {
				t.Fatalf("%s line %d falsely proved entry: %s", path, i+1, line)
			}
		}
	}
}

type stubWatchTurn struct {
	outPath string
	errPath string
	done    chan struct{}
	polled  chan struct{}
	mu      sync.Mutex
	output  string
	err     error
}

func (t *stubWatchTurn) Finished() <-chan struct{} {
	if t.polled != nil {
		select {
		case t.polled <- struct{}{}:
		default:
		}
	}
	return t.done
}
func (t *stubWatchTurn) Result() (string, error) {
	<-t.done
	if t.outPath != "" {
		return ReadQueue(t.outPath, 1<<20), t.err
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.output, t.err
}
func (t *stubWatchTurn) Errors() string                     { return "" }
func (t *stubWatchTurn) Active() bool                       { return true }
func (t *stubWatchTurn) Stop() error                        { return nil }
func (t *stubWatchTurn) Fingerprint() (int, string, string) { return 0, t.outPath, t.errPath }

type watchTestHooks struct {
	*Core[*recConv]
}

func (watchTestHooks) DetailText() string { return "opencode" }

func newEntryWatchTestCore(t *testing.T, tr Turn, collect func(*recConv, string, string) Facts) (*Core[*recConv], *recConv, *Queue[*recConv]) {
	t.Helper()
	dir := t.TempDir()
	core := NewCore[*recConv]("opencode", nil, nil, nil)
	core.TurnsFolder = filepath.Join(dir, "turns")
	core.Scopes = machine.Scopes{}
	core.OffService = nil
	core.Wrap = func(argv []string, _ *[]string) []string { return argv }
	core.NewConv = func(job, root string, l contract.Launch, model, thinking string) *recConv {
		return &recConv{Record: NewRecord(job, job, root, l.Repository, l.Role, model)}
	}
	core.Resumable = func(*recConv) bool { return true }
	core.CollectFacts = collect
	core.PrepareTurn = func(key string, batch []Entry) (TurnPrep[*recConv], int, bool) {
		return TurnPrep[*recConv]{Conv: core.Convs[key], Folder: dir, Argv: []string{"opencode"}}, 0, true
	}
	core.LaunchFile = func(_ []string, _ string, _ []string, _, _, _ string) (Turn, error) {
		return tr, nil
	}
	cv := &recConv{Record: NewRecord("k1", "k1", dir, "repo", "role", "m")}
	core.Convs["k1"] = cv
	q := NewQueue[*recConv](watchTestHooks{&core}, "k1")
	core.Queues.Keep("k1", q)
	return &core, cv, q
}

func TestRunBatchEarlyStdoutAckAndOnEntryCallback(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "turn.out")
	errPath := filepath.Join(dir, "turn.err")
	if err := os.WriteFile(outPath, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	tr := &stubWatchTurn{outPath: outPath, errPath: errPath, done: make(chan struct{}), polled: make(chan struct{}, 1)}
	core, _, q := newEntryWatchTestCore(t, tr, func(_ *recConv, _, _ string) Facts {
		return Facts{Tool: "opencode", Settled: true, Requests: 1, Text: "done"}
	})

	notified := make(chan struct{}, 4)
	q.SetOnEntry(func() {
		select {
		case notified <- struct{}{}:
		default:
		}
	})

	if err := q.Deliver("hello", &contract.DeliveryMessage{ID: "101", Thread: "42"}); err != nil {
		t.Fatal(err)
	}

	f, err := os.OpenFile(outPath, os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteString(`{"type":"step_start","sessionID":"ses_1","part":{"type":"step-start"}}` + "\n"); err != nil {
		t.Fatal(err)
	}
	_ = f.Close()

	select {
	case <-notified:
	case <-time.After(time.Second):
		t.Fatal("expected early SetOnEntry notification while turn was still running")
	}

	if got := q.Entered(); !reflect.DeepEqual(got, []string{"101"}) {
		t.Fatalf("early Entered() = %v, want [101]", got)
	}

	close(tr.done)
	core.Jobs.Wait()

	if got := q.Entered(); len(got) != 0 {
		t.Fatalf("post-turn Entered() = %v, want empty (no duplicate)", got)
	}
	if q.Pending() != 0 {
		t.Fatalf("Pending() = %d, want 0", q.Pending())
	}
}

func TestRunBatchErrorEventDoesNotAckEarlyAndRequeues(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "turn.out")
	errPath := filepath.Join(dir, "turn.err")
	if err := os.WriteFile(outPath, []byte(`{"type":"error","sessionID":"ses_1","error":{"name":"APIError","data":{"message":"rate limit","statusCode":429}}}`+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	tr := &stubWatchTurn{outPath: outPath, errPath: errPath, done: make(chan struct{}), polled: make(chan struct{}, 1)}
	core, _, q := newEntryWatchTestCore(t, tr, func(_ *recConv, _, _ string) Facts {
		return Facts{Tool: "opencode", Outcome: "error", ErrMessage: "rate limit", ErrStatus: 429, RateLimited: true}
	})
	q.SetAfterFunc(func(time.Duration, func()) *time.Timer { return nil })

	notified := make(chan struct{}, 2)
	q.SetOnEntry(func() {
		select {
		case notified <- struct{}{}:
		default:
		}
	})

	if err := q.Deliver("hello", &contract.DeliveryMessage{ID: "102", Thread: "42"}); err != nil {
		t.Fatal(err)
	}
	select {
	case <-tr.polled:
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for entry watch to scan error output")
	}
	close(tr.done)
	core.Jobs.Wait()

	select {
	case <-notified:
		t.Fatal("error event must not trigger early entry notification")
	default:
	}
	if got := q.Entered(); len(got) != 0 {
		t.Fatalf("Entered() = %v, want empty on error turn", got)
	}
	if q.Pending() != 1 {
		t.Fatalf("Pending() = %d, want 1 (requeued on error)", q.Pending())
	}
}

func TestRunBatchFallsBackToTurnEnteredWithoutEarlyStdoutEvent(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "turn.out")
	errPath := filepath.Join(dir, "turn.err")
	if err := os.WriteFile(outPath, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	tr := &stubWatchTurn{outPath: outPath, errPath: errPath, done: make(chan struct{}), polled: make(chan struct{}, 1)}
	core, _, q := newEntryWatchTestCore(t, tr, func(_ *recConv, _, _ string) Facts {
		return Facts{Tool: "cursor-agent", Settled: true, Requests: 1, Text: "ok"}
	})

	if err := q.Deliver("hello", &contract.DeliveryMessage{ID: "103", Thread: "42"}); err != nil {
		t.Fatal(err)
	}
	close(tr.done)
	core.Jobs.Wait()

	if got := q.Entered(); !reflect.DeepEqual(got, []string{"103"}) {
		t.Fatalf("fallback Entered() = %v, want [103]", got)
	}
}

func TestSetOnEntryNotifiesWhenAlreadyEntered(t *testing.T) {
	tr := &stubWatchTurn{done: make(chan struct{})}
	core, cv, q := newEntryWatchTestCore(t, tr, func(_ *recConv, _, _ string) Facts {
		return Facts{Tool: "opencode", Settled: true}
	})
	cv.SetSpineAcks([]string{"pre-1"})
	q.ResumeAcks()

	notified := make(chan struct{}, 1)
	q.SetOnEntry(func() {
		select {
		case notified <- struct{}{}:
		default:
		}
	})
	select {
	case <-notified:
	default:
		t.Fatal("expected SetOnEntry to fire immediately when entered IDs are already buffered")
	}
	if got := q.Entered(); !reflect.DeepEqual(got, []string{"pre-1"}) {
		t.Fatalf("Entered() = %v, want [pre-1]", got)
	}
	_ = core
}
