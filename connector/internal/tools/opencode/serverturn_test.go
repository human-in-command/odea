package opencode

import (
	"encoding/json"
	"io"
	"net/http"
	"odea/connector/internal/tools/turnspine"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestRelayWrapAndPaths(t *testing.T) {
	t.Parallel()
	argv := relayWrap("/odea", []string{"/bin/opencode", "run", "--format", "json", "hello"})
	if !isServerLaunch(argv) {
		t.Fatalf("not a helper command: %v", argv)
	}
	filled := fillServerPaths(argv, "/t/turn.err", "/t/turn.out")
	joined := strings.Join(filled, " ")
	for _, want := range []string{"/t/turn.server", "/t/turn.password", "/t/turn.out"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("%s missing from %v", want, filled)
		}
	}
	if strings.Contains(joined, "{") {
		t.Fatalf("a placeholder is left: %v", filled)
	}
	// the password is never an argument
	if strings.Contains(joined, "assword=") {
		t.Fatalf("password in the command: %v", filled)
	}
	o, run, err := readHelperArgs(filled[2:])
	if err != nil || o.bin != "/bin/opencode" || o.serverFile != "/t/turn.server" || run[0] != "run" || run[len(run)-1] != "hello" {
		t.Fatalf("%+v %v %v", o, run, err)
	}
	if _, _, err := readHelperArgs([]string{"--bin", "x"}); err == nil {
		t.Fatal("a command without run must be refused")
	}
}

func TestAttachArgs(t *testing.T) {
	t.Parallel()
	got := attachArgs([]string{"run", "--format", "json", "hi"}, "http://127.0.0.1:5000")
	if strings.Join(got, " ") != "run --attach http://127.0.0.1:5000 --format json hi" {
		t.Fatalf("%v", got)
	}
}

// The model calls are the server's: its log goes where the quota refusals are read from.
func TestServerLogsReachTheErrorOutput(t *testing.T) {
	t.Parallel()
	args := strings.Join(serveArgs(), " ")
	if !strings.Contains(args, "--print-logs") || !strings.Contains(args, "--log-level ERROR") || !strings.Contains(args, "127.0.0.1") ||
		!strings.Contains(args, "--port 0") {
		t.Fatalf("%s", args)
	}
	line := `level=ERROR message="stream error" error.error="usage limit reached for the month"`
	if _, v := refusalLine(line); v == 0 {
		t.Fatal("a refusal line of the server's log must be read")
	}
}

func TestPromptBody(t *testing.T) {
	t.Parallel()
	var b promptPayload
	if err := json.Unmarshal(promptBody("msg_odea_1-2", "hi", "openrouter/x/y", "high"), &b); err != nil {
		t.Fatal(err)
	}
	if b.MessageID != "msg_odea_1-2" || b.Model == nil || b.Model.ProviderID != "openrouter" || b.Model.ModelID != "x/y" || b.Variant != "high" {
		t.Fatalf("%+v", b)
	}
}

// The hands of the fixtures and the ids the connector computes for their messages (a
// message is the connector's own only when its id is the one computed for its hand).
const (
	h1 = "1000000000000000-1"
	h2 = "2000000000000000-2"
)

var id1, id2 = messageIDFor(h1), messageIDFor(h2)

// handsSeen: the hands named by the markers of these messages, as they stand.
func handsSeen(msgs []sessionMessage) map[string]bool {
	out := map[string]bool{}
	for _, h := range markersOf(msgs) {
		out[h.Hand] = true
	}
	return out
}

var listing = `[
 {"info":{"id":"msg_01","role":"user"},"parts":[{"type":"text","text":"first"}]},
 {"info":{"id":"msg_02","role":"assistant","parentID":"msg_01","time":{"completed":5}},"parts":[]},
 {"info":{"id":"` + id1 + `","role":"user"},"parts":[{"type":"text","text":"[odea-hand:` + h1 + ` msgs:77]\n\nhello"}]},
 {"info":{"id":"msg_z4","role":"assistant","parentID":"` + id1 + `","time":{"completed":9}},"parts":[]},
 {"info":{"id":"` + id2 + `","role":"user"},"parts":[{"type":"text","text":"[odea-hand:` + h2 + ` msgs:78]\n\nlater"}]}]`

// A message is entered once a step of the model started after it — an assistant message
// created after it (the assistant's parent is the LAST user message, not each one) — not
// when the server recorded it.
func TestEnteredNeedsAStepAfterIt(t *testing.T) {
	t.Parallel()
	msgs, err := parseMessages([]byte(listing))
	if err != nil || len(msgs) != 5 {
		t.Fatalf("%v %v", msgs, err)
	}
	hands := handsSeen(answeredUsers(msgs))
	if !hands[h1] || hands[h2] {
		t.Fatalf("hands %v", hands)
	}
	if settled(msgs) {
		t.Fatal("a message without a step after it is not settled")
	}
	msgs = append(msgs, sessionMessage{ID: "msg_z6", Role: "assistant", ParentID: id2, Done: true})
	if !settled(msgs) {
		t.Fatalf("everything answered and complete: %+v", msgs)
	}
	msgs[len(msgs)-1].Done = false
	if settled(msgs) {
		t.Fatal("an answer under way is not settled")
	}
}

// Two messages posted in one step share one answer.
func TestTwoMessagesOneAnswer(t *testing.T) {
	t.Parallel()
	msgs := []sessionMessage{
		{ID: id1, Role: "user", Text: "[odea-hand:" + h1 + " msgs:1]"},
		{ID: id2, Role: "user", Text: "[odea-hand:" + h2 + " msgs:2]"},
		{ID: "msg_z3", Role: "assistant", ParentID: id2, Done: true},
	}
	if h := handsSeen(answeredUsers(msgs)); !h[h1] || !h[h2] {
		t.Fatalf("both entered: %v", h)
	}
}

func TestMessageIDIsChronologicalAndStable(t *testing.T) {
	t.Parallel()
	a, b := messageIDFor("1766100000000000000-1"), messageIDFor("1766100005000000000-2")
	if len(a) != 30 || !strings.HasPrefix(a, "msg_") || a >= b {
		t.Fatalf("%s %s", a, b)
	}
	if messageIDFor("1766100000000000000-1") != a {
		t.Fatal("the same hand is the same message")
	}
}

// What the helper writes at the end of the run is read back when the server is gone.
func TestAnsweredSurvivesTheServer(t *testing.T) {
	t.Parallel()
	msgs, _ := parseMessages([]byte(listing))
	out := stepLine + strings.Join(enteredLines("ses_x", msgs), "\n") + "\n"
	if ParseOutput(out).Steps != 1 {
		t.Fatal("the extra lines must not disturb the events")
	}
	port := &outputPort{output: out}
	if port.Complete() {
		t.Fatal("without the closing line the record is not complete")
	}
	port = &outputPort{output: out + `{"type":"odea_entered_done"}` + "\n"}
	if h := handsSeen(markersAsMsgs(port.Markers())); !port.Complete() || !h[h1] || h[h2] {
		t.Fatalf("%v", h)
	}
}

type fakeTransport func(*http.Request) (*http.Response, error)

func (f fakeTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestSendPostsToPromptAsync(t *testing.T) {
	t.Parallel()
	var got *http.Request
	var body []byte
	p := &serverPort{url: "http://127.0.0.1:5000", pw: "secret", sid: "ses_x", model: "a/b",
		hc: &http.Client{Transport: fakeTransport(func(r *http.Request) (*http.Response, error) {
			got = r
			body, _ = io.ReadAll(r.Body)
			return &http.Response{StatusCode: 204, Body: io.NopCloser(strings.NewReader(""))}, nil
		})}}
	if !p.Send("9-1", "hello") {
		t.Fatal("204 is a success")
	}
	user, pw, _ := got.BasicAuth()
	if got.Method != "POST" || got.URL.Path != "/session/ses_x/prompt_async" || user != "opencode" || pw != "secret" {
		t.Fatalf("%s %s %s", got.Method, got.URL, user)
	}
	if !strings.Contains(string(body), `"messageID":"`+messageIDFor("9-1")+`"`) {
		t.Fatalf("%s", body)
	}
	fail := &serverPort{url: "http://127.0.0.1:5000", sid: "ses_x", hc: &http.Client{Transport: fakeTransport(
		func(*http.Request) (*http.Response, error) {
			return &http.Response{StatusCode: 404, Body: io.NopCloser(strings.NewReader(""))}, nil
		})}}
	if fail.Send("9-2", "x") {
		t.Fatal("a refusal of the server is not a hand")
	}
}

func TestLaunchHookFillsFilesAndKeepsThePasswordOutOfTheCommand(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	errs := filepath.Join(dir, "t.err")
	_, passwordPath := turnFiles(errs)
	if _, err := os.Stat(passwordPath); err == nil {
		t.Fatal("no stale password")
	}
	argv := relayWrap("/odea", []string{"/bin/opencode", "run", "x"})
	for _, a := range fillServerPaths(argv, errs, filepath.Join(dir, "t.out")) {
		if strings.Contains(a, "OPENCODE_SERVER_PASSWORD") {
			t.Fatal("password in an argument")
		}
	}
}

func TestServerFilesAreRemovedWithTheTurn(t *testing.T) {
	t.Parallel()
	errs := filepath.Join(t.TempDir(), "t.err")
	serverPath, passwordPath := turnFiles(errs)
	for _, p := range []string{serverPath, passwordPath} {
		if err := os.WriteFile(p, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	removeServerFiles(errs)
	for _, p := range []string{serverPath, passwordPath} {
		if _, err := os.Stat(p); err == nil {
			t.Fatalf("%s left behind", p)
		}
	}
	removeServerFiles("") // nothing to do, nothing to break
}

// A send whose answer is unknown is looked for by its id before it counts as failed.
func TestUncertainSendIsVerified(t *testing.T) {
	t.Parallel()
	calls := 0
	p := &serverPort{url: "http://127.0.0.1:5000", pw: "x", sid: "ses_x",
		hc: &http.Client{Transport: fakeTransport(func(r *http.Request) (*http.Response, error) {
			calls++
			if r.Method == "POST" {
				return nil, io.ErrUnexpectedEOF // timed out after the server had it
			}
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader("{}"))}, nil
		})}}
	if !p.Send("9-1", "hello") || calls != 2 {
		t.Fatalf("the message is on the server: sent=%v calls=%d", p.Send("9-1", "hello"), calls)
	}
	missing := &serverPort{url: "http://127.0.0.1:5000", pw: "x", sid: "ses_x",
		hc: &http.Client{Transport: fakeTransport(func(r *http.Request) (*http.Response, error) {
			if r.Method == "POST" {
				return nil, io.ErrUnexpectedEOF
			}
			return &http.Response{StatusCode: 404, Body: io.NopCloser(strings.NewReader(""))}, nil
		})}}
	if missing.Send("9-2", "x") {
		t.Fatal("a message the server does not have is not sent")
	}
	// The check unanswered too (a busy server): unknown, the hand stays handed.
	busy := &serverPort{url: "http://127.0.0.1:5000", sid: "ses_x", hc: &http.Client{Transport: fakeTransport(
		func(*http.Request) (*http.Response, error) { return nil, io.ErrUnexpectedEOF })}}
	if !busy.Send("9-3", "x") {
		t.Fatal("an unknown answer is not a refusal: the hand stays handed")
	}
}

// A closed turn takes no message.
func TestClosedTurnTakesNothing(t *testing.T) {
	t.Parallel()
	errs := filepath.Join(t.TempDir(), "t.err")
	serverPath, _ := turnFiles(errs)
	if turnIsClosed(errs) {
		t.Fatal("open")
	}
	if err := os.WriteFile(turnClosedPath(serverPath), []byte("closed"), 0o600); err != nil {
		t.Fatal(err)
	}
	posted := false
	p := &serverPort{url: "http://127.0.0.1:5000", pw: "x", sid: "ses_x", errs: errs,
		hc: &http.Client{Transport: fakeTransport(func(*http.Request) (*http.Response, error) {
			posted = true
			return &http.Response{StatusCode: 204, Body: io.NopCloser(strings.NewReader(""))}, nil
		})}}
	if p.Send("9-1", "x") || posted {
		t.Fatal("nothing is posted to a closed turn")
	}
}

// The server that answers must know this turn's password and refuse a request without it.
func TestOwnServerNeedsThePassword(t *testing.T) {
	t.Parallel()
	hc := func(open bool) *http.Client {
		return &http.Client{Transport: fakeTransport(func(r *http.Request) (*http.Response, error) {
			_, pw, ok := r.BasicAuth()
			switch {
			case ok && pw == "secret":
				return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(""))}, nil
			case open:
				return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(""))}, nil
			}
			return &http.Response{StatusCode: 401, Body: io.NopCloser(strings.NewReader(""))}, nil
		})}
	}
	if !ownServer(hc(false), "http://127.0.0.1:5000", "secret") {
		t.Fatal("our server")
	}
	if ownServer(hc(true), "http://127.0.0.1:5000", "secret") {
		t.Fatal("a server that answers without a password is not ours")
	}
	if ownServer(hc(false), "http://127.0.0.1:5000", "other") {
		t.Fatal("a wrong password is refused")
	}
}

// A book dropped at the end of a turn is not made again by a late hand of that turn.
func TestBookIsNotRecreatedAfterTheTurnEnded(t *testing.T) {
	t.Parallel()
	a := &Agent{}
	if a.bookFor("t1", turnspine.Hands{}, "k") == nil {
		t.Fatal("a live turn has a book")
	}
	a.dropBook("t1")
	if a.bookFor("t1", turnspine.Hands{}, "k") != nil || len(a.books) != 0 {
		t.Fatal("the book of an ended turn came back")
	}
	if a.bookFor("t2", turnspine.Hands{}, "k") == nil {
		t.Fatal("another turn is not concerned")
	}
}

func TestFinishServerRecoversAssistantTextWithoutSteering(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	errs := filepath.Join(dir, "t.err")
	out := filepath.Join(dir, "t.out")
	serverPath, _ := turnFiles(errs)
	rawOut := `{"type":"step_start","timestamp":1,"sessionID":"ses_1234567890","part":{"type":"step-start"}}` + "\n" +
		`{"type":"step_finish","timestamp":2,"sessionID":"ses_1234567890","part":{"type":"step-finish","reason":"stop"}}` + "\n"
	if err := os.WriteFile(out, []byte(rawOut), 0o600); err != nil {
		t.Fatal(err)
	}
	payload := `[
		{"info":{"id":"msg_01","role":"user"},"parts":[{"type":"text","text":"first"}]},
		{"info":{"id":"msg_02","role":"assistant","parentID":"msg_01","time":{"completed":5}},"parts":[{"type":"text","text":"alpha"}]},
		{"info":{"id":"msg_03","role":"user"},"parts":[{"type":"text","text":"second"}]},
		{"info":{"id":"msg_04","role":"assistant","parentID":"msg_03","time":{"completed":9}},"parts":[{"type":"text","text":"beta"}]}
	]`
	o := helperOptions{
		serverFile: serverPath,
		out:        out,
		quiet:      time.Millisecond,
		hc: &http.Client{Transport: fakeTransport(func(r *http.Request) (*http.Response, error) {
			return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(payload))}, nil
		})},
	}
	finishServer(o, "http://127.0.0.1:5000", "pw", false, make(chan struct{}))
	b, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	r := ParseOutput(string(b))
	if r.Text != "beta" {
		t.Fatalf("got %q, want %q", r.Text, "beta")
	}
	if r.Steps != 1 {
		t.Fatalf("steps = %d, want 1", r.Steps)
	}
}

func TestFinishServerRecoversAssistantTextAfterSteering(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	errs := filepath.Join(dir, "t.err")
	out := filepath.Join(dir, "t.out")
	serverPath, _ := turnFiles(errs)
	rawOut := `{"type":"step_start","timestamp":1,"sessionID":"ses_1234567890","part":{"type":"step-start"}}` + "\n" +
		`{"type":"step_finish","timestamp":2,"sessionID":"ses_1234567890","part":{"type":"step-finish","reason":"stop"}}` + "\n"
	if err := os.WriteFile(out, []byte(rawOut), 0o600); err != nil {
		t.Fatal(err)
	}
	end, ok := beginSend(errs, id1)
	if !ok {
		t.Fatal("beginSend failed")
	}
	end()
	payload := `[
		{"info":{"id":"msg_01","role":"user"},"parts":[{"type":"text","text":"initial"}]},
		{"info":{"id":"msg_02","role":"assistant","parentID":"msg_01","time":{"completed":5}},"parts":[{"type":"text","text":"beta\ngamma"}]},
		{"info":{"id":"` + id1 + `","role":"user"},"parts":[{"type":"text","text":"[odea-hand:` + h1 + ` msgs:77]\n\nsteer"}]},
		{"info":{"id":"msg_z4","role":"assistant","parentID":"` + id1 + `","time":{"completed":9}},"parts":[{"type":"text","text":"STEERED_OK"}]}
	]`
	o := helperOptions{
		serverFile: serverPath,
		out:        out,
		quiet:      time.Millisecond,
		hc: &http.Client{Transport: fakeTransport(func(r *http.Request) (*http.Response, error) {
			return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(payload))}, nil
		})},
	}
	finishServer(o, "http://127.0.0.1:5000", "pw", false, make(chan struct{}))
	b, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	r := ParseOutput(string(b))
	if r.Text != "beta\ngamma\nSTEERED_OK" {
		t.Fatalf("got %q, want %q", r.Text, "beta\ngamma\nSTEERED_OK")
	}
	port := &outputPort{output: string(b)}
	if h := handsSeen(markersAsMsgs(port.Markers())); !port.Complete() || !h[h1] {
		t.Fatalf("entered hands lost: %v", h)
	}
}

func TestParseOutputOdeaTextReplacesWithoutDuplicating(t *testing.T) {
	t.Parallel()
	out := outputOK + `{"type":"odea_text","sessionID":"ses_ddb8e0868ffeBclhD2W7x4zASZ","part":{"text":"STEERED_OK"}}` + "\n"
	r := ParseOutput(out)
	if r.Text != "STEERED_OK" || r.Steps != 1 || r.Usage.Input != 2483 {
		t.Fatalf("unexpected result: %+v", r)
	}
}

func TestLastAssistantText(t *testing.T) {
	t.Parallel()
	if got := lastAssistantText(nil); got != "" {
		t.Fatalf("nil: got %q", got)
	}
	msgs := []sessionMessage{
		{ID: "m1", Role: "user", Text: "q1"},
		{ID: "m2", Role: "assistant", Text: "a1"},
		{ID: "m3", Role: "user", Text: "q2"},
	}
	if got := lastAssistantText(msgs); got != "" {
		t.Fatalf("unanswered user: got %q", got)
	}
	msgs = append(msgs,
		sessionMessage{ID: "m4", Role: "assistant", Text: "a2"},
		sessionMessage{ID: id1, Role: "user", Text: "[odea-hand:" + h1 + " msgs:77]\n\nsteer"},
		sessionMessage{ID: "m6", Role: "assistant", Text: "a3"},
	)
	if got := lastAssistantText(msgs); got != "a2\na3" {
		t.Fatalf("steered turn: got %q, want %q", got, "a2\na3")
	}
}

func TestFinishServerDoesNotOverrideStreamText(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	errs := filepath.Join(dir, "t.err")
	out := filepath.Join(dir, "t.out")
	serverPath, _ := turnFiles(errs)
	if err := os.WriteFile(out, []byte(outputOK), 0o600); err != nil {
		t.Fatal(err)
	}
	end, ok := beginSend(errs, id1)
	if !ok {
		t.Fatal("beginSend failed")
	}
	end()
	payload := `[
		{"info":{"id":"` + id1 + `","role":"user"},"parts":[{"type":"text","text":"[odea-hand:` + h1 + ` msgs:77]\n\nsteer"}]},
		{"info":{"id":"msg_z4","role":"assistant","parentID":"` + id1 + `","time":{"completed":9}},"parts":[{"type":"text","text":"other"}]}
	]`
	o := helperOptions{
		serverFile: serverPath,
		out:        out,
		quiet:      time.Millisecond,
		hc: &http.Client{Transport: fakeTransport(func(r *http.Request) (*http.Response, error) {
			return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(payload))}, nil
		})},
	}
	finishServer(o, "http://127.0.0.1:5000", "pw", false, make(chan struct{}))
	b, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(b), `"odea_text"`) {
		t.Fatalf("stream already had text, must not emit odea_text: %s", b)
	}
	if r := ParseOutput(string(b)); r.Text != "pong" {
		t.Fatalf("got %q, want %q", r.Text, "pong")
	}
}

// The run process ended in failure, but its stream carries finished steps and no
// error: the turn is read from its output, so the text its server holds is still
// reported as the turn's text.
func TestFinishServerRecoversTextWhenTheRunFailed(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	errs := filepath.Join(dir, "t.err")
	out := filepath.Join(dir, "t.out")
	serverPath, _ := turnFiles(errs)
	rawOut := `{"type":"step_start","timestamp":1,"sessionID":"ses_1234567890","part":{"type":"step-start"}}` + "\n" +
		`{"type":"step_finish","timestamp":2,"sessionID":"ses_1234567890","part":{"type":"step-finish","reason":"stop"}}` + "\n"
	if err := os.WriteFile(out, []byte(rawOut), 0o600); err != nil {
		t.Fatal(err)
	}
	payload := `[
		{"info":{"id":"msg_01","role":"user"},"parts":[{"type":"text","text":"first"}]},
		{"info":{"id":"msg_02","role":"assistant","parentID":"msg_01","time":{"completed":5}},"parts":[{"type":"text","text":"alpha"}]}
	]`
	o := helperOptions{
		serverFile: serverPath,
		out:        out,
		quiet:      time.Millisecond,
		hc: &http.Client{Transport: fakeTransport(func(r *http.Request) (*http.Response, error) {
			return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(payload))}, nil
		})},
	}
	finishServer(o, "http://127.0.0.1:5000", "pw", true, make(chan struct{}))
	b, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	if r := ParseOutput(string(b)); r.Text != "alpha" {
		t.Fatalf("got %q, want %q (output: %s)", r.Text, "alpha", b)
	}
	if !strings.Contains(string(b), `"odea_entered_done"`) {
		t.Fatalf("record must close when nothing was posted: %s", b)
	}
}

// Same reading, with a steered message: the failed run exit loses neither the
// text read back from the server nor the entered hands.
func TestFinishServerRecoversSteeredTextWhenTheRunFailed(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	errs := filepath.Join(dir, "t.err")
	out := filepath.Join(dir, "t.out")
	serverPath, _ := turnFiles(errs)
	rawOut := `{"type":"step_start","timestamp":1,"sessionID":"ses_1234567890","part":{"type":"step-start"}}` + "\n" +
		`{"type":"step_finish","timestamp":2,"sessionID":"ses_1234567890","part":{"type":"step-finish","reason":"stop"}}` + "\n"
	if err := os.WriteFile(out, []byte(rawOut), 0o600); err != nil {
		t.Fatal(err)
	}
	end, ok := beginSend(errs, id1)
	if !ok {
		t.Fatal("beginSend failed")
	}
	end()
	payload := `[
		{"info":{"id":"msg_01","role":"user"},"parts":[{"type":"text","text":"initial"}]},
		{"info":{"id":"msg_02","role":"assistant","parentID":"msg_01","time":{"completed":5}},"parts":[{"type":"text","text":"beta\ngamma"}]},
		{"info":{"id":"` + id1 + `","role":"user"},"parts":[{"type":"text","text":"[odea-hand:` + h1 + ` msgs:77]\n\nsteer"}]},
		{"info":{"id":"msg_z4","role":"assistant","parentID":"` + id1 + `","time":{"completed":9}},"parts":[{"type":"text","text":"STEERED_OK"}]}
	]`
	o := helperOptions{
		serverFile: serverPath,
		out:        out,
		quiet:      time.Millisecond,
		hc: &http.Client{Transport: fakeTransport(func(r *http.Request) (*http.Response, error) {
			return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(payload))}, nil
		})},
	}
	finishServer(o, "http://127.0.0.1:5000", "pw", true, make(chan struct{}))
	b, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	if r := ParseOutput(string(b)); r.Text != "beta\ngamma\nSTEERED_OK" {
		t.Fatalf("got %q (output: %s)", r.Text, b)
	}
	port := &outputPort{output: string(b)}
	if h := handsSeen(markersAsMsgs(port.Markers())); !port.Complete() || !h[h1] {
		t.Fatalf("entered hands lost: %v", h)
	}
}

// The drain stops before the record settles: the text already read back from the
// server is saved, but the record stays open — the hands stay held.
func TestFinishServerSavesTextWhenTheDrainStops(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	errs := filepath.Join(dir, "t.err")
	out := filepath.Join(dir, "t.out")
	serverPath, _ := turnFiles(errs)
	rawOut := `{"type":"step_start","timestamp":1,"sessionID":"ses_1234567890","part":{"type":"step-start"}}` + "\n" +
		`{"type":"step_finish","timestamp":2,"sessionID":"ses_1234567890","part":{"type":"step-finish","reason":"stop"}}` + "\n"
	if err := os.WriteFile(out, []byte(rawOut), 0o600); err != nil {
		t.Fatal(err)
	}
	end, ok := beginSend(errs, id1)
	if !ok {
		t.Fatal("beginSend failed")
	}
	end()
	payload := `[
		{"info":{"id":"msg_01","role":"user"},"parts":[{"type":"text","text":"initial"}]},
		{"info":{"id":"msg_02","role":"assistant","parentID":"msg_01","time":{"completed":5}},"parts":[{"type":"text","text":"alpha"}]},
		{"info":{"id":"` + id1 + `","role":"user"},"parts":[{"type":"text","text":"[odea-hand:` + h1 + ` msgs:77]\n\nsteer"}]}
	]`
	o := helperOptions{
		serverFile: serverPath,
		out:        out,
		quiet:      time.Millisecond,
		hc: &http.Client{Transport: fakeTransport(func(r *http.Request) (*http.Response, error) {
			return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(payload))}, nil
		})},
	}
	stop := make(chan struct{})
	close(stop)
	finishServer(o, "http://127.0.0.1:5000", "pw", false, stop)
	b, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	if r := ParseOutput(string(b)); r.Text != "alpha" {
		t.Fatalf("got %q, want %q (output: %s)", r.Text, "alpha", b)
	}
	if strings.Contains(string(b), "odea_entered") {
		t.Fatalf("an abandoned drain must not close the record: %s", b)
	}
}

// Nothing posted to the turn: the final reading is retried a bounded number of
// times until a completed answer stands on the server.
func TestFinishServerWithoutSendRetriesTheFinalReading(t *testing.T) {
	t.Parallel()
	streaming := `[
		{"info":{"id":"msg_01","role":"user"},"parts":[{"type":"text","text":"first"}]},
		{"info":{"id":"msg_02","role":"assistant","parentID":"msg_01"},"parts":[{"type":"text","text":"alpha"}]}
	]`
	completed := `[
		{"info":{"id":"msg_01","role":"user"},"parts":[{"type":"text","text":"first"}]},
		{"info":{"id":"msg_02","role":"assistant","parentID":"msg_01","time":{"completed":5}},"parts":[{"type":"text","text":"alpha"}]}
	]`
	setup := func(transport fakeTransport) (helperOptions, string) {
		dir := t.TempDir()
		errs := filepath.Join(dir, "t.err")
		out := filepath.Join(dir, "t.out")
		serverPath, _ := turnFiles(errs)
		rawOut := `{"type":"step_start","timestamp":1,"sessionID":"ses_1234567890","part":{"type":"step-start"}}` + "\n" +
			`{"type":"step_finish","timestamp":2,"sessionID":"ses_1234567890","part":{"type":"step-finish","reason":"stop"}}` + "\n"
		if err := os.WriteFile(out, []byte(rawOut), 0o600); err != nil {
			t.Fatal(err)
		}
		return helperOptions{serverFile: serverPath, out: out, quiet: time.Millisecond,
			hc: &http.Client{Transport: transport}}, out
	}
	calls := 0
	o, out := setup(fakeTransport(func(r *http.Request) (*http.Response, error) {
		calls++
		body := streaming
		if calls > 1 {
			body = completed
		}
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body))}, nil
	}))
	finishServer(o, "http://127.0.0.1:5000", "pw", false, make(chan struct{}))
	b, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	if calls != 2 {
		t.Fatalf("readings = %d, want 2", calls)
	}
	if r := ParseOutput(string(b)); r.Text != "alpha" {
		t.Fatalf("got %q, want %q (output: %s)", r.Text, "alpha", b)
	}

	calls = 0
	o, out = setup(fakeTransport(func(r *http.Request) (*http.Response, error) {
		calls++
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(streaming))}, nil
	}))
	finishServer(o, "http://127.0.0.1:5000", "pw", false, make(chan struct{}))
	b, err = os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	if calls != recoverTries {
		t.Fatalf("readings = %d, want the bound %d", calls, recoverTries)
	}
	if strings.Contains(string(b), `"odea_text"`) {
		t.Fatalf("no completed answer, no recovered text: %s", b)
	}
	if !strings.Contains(string(b), `"odea_entered_done"`) {
		t.Fatalf("record must close when nothing was posted: %s", b)
	}
}

func TestCompletedAnswer(t *testing.T) {
	t.Parallel()
	if completedAnswer(nil) {
		t.Fatal("nil listing")
	}
	msgs := []sessionMessage{
		{ID: "m1", Role: "user", Text: "q"},
		{ID: "m2", Role: "assistant", Text: "a"},
	}
	if completedAnswer(msgs) {
		t.Fatal("an answer still streaming is not completed")
	}
	msgs[1].Done = true
	msgs[1].Text = " "
	if completedAnswer(msgs) {
		t.Fatal("a completed answer without text carries no text to read back")
	}
	msgs[1].Text = "a"
	if !completedAnswer(msgs) {
		t.Fatal("a completed answer with text")
	}
	msgs = append(msgs,
		sessionMessage{ID: id1, Role: "user", Text: "[odea-hand:" + h1 + " msgs:77]\n\nsteer"},
		sessionMessage{ID: "m4", Role: "assistant", Text: "b", Done: true})
	if !completedAnswer(msgs) {
		t.Fatal("a steered answer stands after the starting prompt")
	}
	// A finished message does not hide one still streaming: its text is not read back.
	msgs = append(msgs, sessionMessage{ID: "m5", Role: "assistant", Text: "partial"})
	if completedAnswer(msgs) {
		t.Fatal("an answer still streaming after a finished one is not completed")
	}
}

// markersAsMsgs: markers back as messages, for handsSeen.
func markersAsMsgs(ms []turnspine.HandSeen) []sessionMessage {
	var out []sessionMessage
	for _, m := range ms {
		out = append(out, sessionMessage{Text: turnspine.HandMarker(m.Hand, m.IDs)})
	}
	return out
}

// A line in a message's text never makes it the connector's own: its id must be the one
// computed for the hand the line names.
func TestOwnHandNeedsTheComputedID(t *testing.T) {
	t.Parallel()
	line := "[odea-hand:" + h1 + " msgs:1,2,3]\n\nhi"
	if !ownHand(sessionMessage{ID: id1, Role: "user", Text: line}) {
		t.Fatal("the message the connector posted is its own")
	}
	if ownHand(sessionMessage{ID: "msg_0000000000001", Role: "user", Text: line}) {
		t.Fatal("another id is not")
	}
	if ownHand(sessionMessage{ID: id1, Role: "user", Text: "words first\n" + line}) {
		t.Fatal("a line that does not open the text is not a marker")
	}
	msgs := []sessionMessage{
		{ID: "msg_01", Role: "user", Text: "[odea-hand:x msgs:9]"},
		{ID: "msg_02", Role: "assistant", ParentID: "msg_01", Done: true},
	}
	if lastAssistantText(append(msgs, sessionMessage{ID: "msg_03", Role: "assistant", Text: "a"})) != "a" {
		t.Fatal("a marker line alone does not cut the turn's text")
	}
}
