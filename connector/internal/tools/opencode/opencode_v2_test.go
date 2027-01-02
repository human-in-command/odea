package opencode

import (
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"odea/connector/internal/contract"
	"odea/connector/internal/tools/turnspine"
	"odea/connector/internal/turnwatch"
)

// Outputs measured on OpenCode 2.7.0 (`opencode run --standalone --format json`).
const v2OutputOK = `{"type":"step_start","timestamp":1,"sessionID":"ses_d2b74fb50ffegCtZCdH9L5b5wx","part":{"type":"step-start"}}
{"type":"text","timestamp":2,"sessionID":"ses_d2b74fb50ffegCtZCdH9L5b5wx","part":{"type":"text","text":"pong"}}
{"type":"step_finish","timestamp":3,"sessionID":"ses_d2b74fb50ffegCtZCdH9L5b5wx","part":{"type":"step-finish","reason":"stop","cost":0,"tokens":{"input":12,"output":3,"reasoning":0,"cache":{"read":0,"write":0}}}}
`

const v2OutputGone = `{"type":"step_start","timestamp":1,"sessionID":"ses_d2b74d67affeJElS7sjEv1CeLu","part":{"type":"step-start"}}
{"type":"error","timestamp":2,"sessionID":"ses_d2b74d67affeJElS7sjEv1CeLu","error":{"type":"provider.invalid-request","message":"No endpoints found for fake/gone-model: not found","status":404}}
`

const v2RetryDaily = `{"type":"retry","timestamp":2,"sessionID":"ses_d2b74ee2cffe2xLv16vsKxiKi1","attempt":2,"error":{"type":"provider.rate-limit","message":"Rate limit exceeded: free-models-per-day.","status":429,"retryAfterMs":60000}}`

func TestV2ParseOutputAndRefusalClassification(t *testing.T) {
	t.Parallel()
	drv := driverByMajor("2")

	okRes := ParseOutputWith(drv, v2OutputOK)
	if okRes.Err() != nil || okRes.Session != "ses_d2b74fb50ffegCtZCdH9L5b5wx" || okRes.Text != "pong" || okRes.Context != 15 {
		t.Fatalf("v2 ok = %+v", okRes)
	}

	goneRes := ParseOutputWith(drv, v2OutputGone)
	if goneRes.Err() == nil || goneRes.ErrStatus != 404 || !strings.Contains(goneRes.ErrMessage, "not found") {
		t.Fatalf("v2 gone = %+v", goneRes)
	}

	reason, verdict := refusalLineWith(drv, v2RetryDaily)
	if verdict != turnwatch.Stop || !strings.Contains(reason, "free-models-per-day") {
		t.Fatalf("v2 retry daily = (%q, %v), want Stop", reason, verdict)
	}

	// Synthetic StoppedByConnector event written by watchTurn must parse under v2 too.
	stoppedRes := ParseOutputWith(drv, stopEvent(reason))
	if !stoppedRes.RateLimited() || stoppedRes.ErrStatus != 429 {
		t.Fatalf("v2 stopped event = %+v", stoppedRes)
	}
	a := newTestAgent()
	conv := &conversation{Record: turnspine.Record{Provider: FreeProvider}, Major: "2"}
	facts := a.collectFacts(conv, stopEvent(reason), "")
	if !facts.PlanExhausted || facts.RetryAfter != stoppedTurnRetry {
		t.Fatalf("v2 collectFacts = %+v", facts)
	}
}

func TestV2LaunchAndResumeUseMajorDriverAndRelay(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	bin := filepath.Join(dir, "opencode2")
	if err := os.WriteFile(bin, []byte("stub"), 0o755); err != nil {
		t.Fatal(err)
	}
	repo := filepath.Join(dir, "repo")
	if err := os.MkdirAll(repo, 0o755); err != nil {
		t.Fatal(err)
	}

	a := newTestAgent()
	a.Home = dir
	a.TurnsFolder = filepath.Join(dir, "turns")
	a.FileState = filepath.Join(dir, "opencode.json")
	a.Trust = func(string) bool { return true }
	a.Checked = func(string) bool { return true }
	a.Candidates = func() []string { return []string{bin} }
	a.OffService = func(cmd []string, _ string) []string { return cmd }
	a.GitRoot = func(string) string { return repo }
	a.WorkRoot = func(string) string { return repo }
	a.readVersion = func(string) string { return "2.7.0" }
	a.readModels = func(string, string) (string, error) { return "opencode/deepseek-v4.1-flash-free\n", nil }
	a.serve = true
	a.Declare = func(sig contract.Signal) (contract.Declared, error) {
		return contract.Declared{SessionID: 77, Code: "oc2", Welcome: "welcome"}, nil
	}

	var launchedArgv []string
	a.Start = func(argv []string, _ string, _ []string, _ string) (currentTurn, error) {
		launchedArgv = append([]string(nil), argv...)
		return newFakeTurn(v2OutputOK, nil), nil
	}

	sl, err := a.Launch(contract.Launch{
		Binary:      bin,
		Folder:      repo,
		Repository:  "demo",
		Name:        "alice-v2",
		Instruction: "hello",
		Model:       "opencode/deepseek-v4.1-flash-free",
		Reasoning:   "high",
	})
	if err != nil {
		t.Fatalf("Launch v2: %v", err)
	}
	a.Jobs.Wait()

	if !isServerLaunch(launchedArgv) {
		t.Fatalf("expected v2 turn to use relay server on linux: %v", launchedArgv)
	}
	opts, runArgs, err := readHelperArgs(launchedArgv[2:])
	if err != nil {
		t.Fatalf("readHelperArgs: %v", err)
	}
	if opts.major != "2" {
		t.Fatalf("relay major = %q, want 2", opts.major)
	}
	joined := " " + strings.Join(runArgs, " ") + " "
	if !strings.Contains(joined, " --standalone ") || !strings.Contains(joined, " -m opencode/deepseek-v4.1-flash-free#high ") {
		t.Fatalf("v2 run args = %v", runArgs)
	}

	a.Mu.Lock()
	conv := a.Convs[sl.SessionKey]
	major := conv.Major
	conv.Conversation = "ses_d2b74fb50ffegCtZCdH9L5b5wx"
	a.Mu.Unlock()
	if major != "2" {
		t.Fatalf("persisted conversation Major = %q, want 2", major)
	}

	prep, outcome, ok := a.prepareTurn(sl.SessionKey, []turnspine.Entry{{ID: "m1", Thread: "1", Text: "follow-up"}})
	if !ok {
		t.Fatalf("prepareTurn v2 failed: outcome=%d", outcome)
	}
	resumeOpts, resumeRun, err := readHelperArgs(prep.Argv[2:])
	if err != nil || resumeOpts.major != "2" {
		t.Fatalf("resume relay = (%+v, %v)", resumeOpts, err)
	}
	resumeJoined := " " + strings.Join(resumeRun, " ") + " "
	if !strings.Contains(resumeJoined, " -s ses_d2b74fb50ffegCtZCdH9L5b5wx ") || !strings.Contains(resumeJoined, " -m opencode/deepseek-v4.1-flash-free#high ") {
		t.Fatalf("v2 resume args = %v", resumeRun)
	}
}

func TestV2ServerProbeSteeringAndDrain(t *testing.T) {
	t.Parallel()
	drv := driverByMajor("2")

	// OpenCode 2 returns 200 HTML on /session without auth, and 401/200 on /api/session.
	hc := &http.Client{Transport: fakeTransport(func(r *http.Request) (*http.Response, error) {
		if r.URL.Path == "/session" {
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader("<!doctype html>"))}, nil
		}
		if r.URL.Path == "/api/session" {
			_, pw, ok := r.BasicAuth()
			if !ok || pw != "secret" {
				return &http.Response{StatusCode: 401, Body: io.NopCloser(strings.NewReader(""))}, nil
			}
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"data":[]}`))}, nil
		}
		return &http.Response{StatusCode: 404, Body: io.NopCloser(strings.NewReader(""))}, nil
	})}
	if !ownServer(hc, drv, "http://127.0.0.1:4999", "secret") {
		t.Fatal("v2 ownServer must validate /api/session with Basic Auth")
	}

	// Mid-turn steer posts to /api/session/<sid>/prompt with deterministic id.
	var postReq *http.Request
	var postBody map[string]string
	hand := "1000000000000000-1"
	msgID := messageIDFor(hand)
	v2Listing := `{"data":[` +
		`{"id":"msg_z9","time":{"created":5},"type":"idle","outcome":"succeeded"},` +
		`{"id":"msg_z8","time":{"created":4,"completed":4.5},"type":"assistant","content":[{"type":"text","text":"steered-ok"}]},` +
		`{"id":"` + msgID + `","time":{"created":3},"text":"[odea-hand:` + hand + ` msgs:99]\n\nhello","type":"user"},` +
		`{"id":"msg_01","time":{"created":1},"text":"start","type":"user"}` +
		`]}`
	port := &serverPort{
		drv: drv,
		url: "http://127.0.0.1:4999",
		pw:  "secret",
		sid: "ses_v2steer1234",
		hc: &http.Client{Transport: fakeTransport(func(r *http.Request) (*http.Response, error) {
			switch {
			case r.Method == http.MethodPost && r.URL.Path == "/api/session/ses_v2steer1234/prompt":
				postReq = r
				raw, _ := io.ReadAll(r.Body)
				_ = json.Unmarshal(raw, &postBody)
				return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"data":{"id":"` + msgID + `","delivery":"steer"}}`))}, nil
			case r.Method == http.MethodGet && r.URL.Path == "/api/session/ses_v2steer1234/message/"+msgID:
				return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"data":{"id":"` + msgID + `"}}`))}, nil
			case r.Method == http.MethodGet && r.URL.Path == "/api/session/ses_v2steer1234/message":
				return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(v2Listing))}, nil
			default:
				return &http.Response{StatusCode: 404, Body: io.NopCloser(strings.NewReader(""))}, nil
			}
		})},
	}
	if !port.Send(hand, "[odea-hand:"+hand+" msgs:99]\n\nhello") {
		t.Fatal("v2 steer POST should succeed on HTTP 200")
	}
	if postReq == nil || postBody["id"] != msgID {
		t.Fatalf("v2 steer payload = %+v, want id=%q", postBody, msgID)
	}
	if have, known := port.recorded(msgID); !have || !known {
		t.Fatalf("v2 recorded = (%v, %v), want (true, true)", have, known)
	}
	markers := port.Markers()
	if len(markers) != 1 || markers[0].Hand != hand {
		t.Fatalf("v2 markers = %+v, want hand %q", markers, hand)
	}

	// Drain at turn end writes odea_entered + odea_entered_done for v2.
	dir := t.TempDir()
	outPath := filepath.Join(dir, "t.out")
	srvPath := filepath.Join(dir, "t.server")
	if err := os.WriteFile(outPath, []byte(`{"type":"step_finish","sessionID":"ses_v2steer1234","part":{"tokens":{"input":1,"output":1}}}`+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	endSend, ok := beginSend(filepath.Join(dir, "t.err"), msgID)
	if !ok {
		t.Fatal("beginSend failed")
	}
	endSend()
	opts := helperOptions{major: "2", serverFile: srvPath, out: outPath, hc: port.hc, quiet: time.Millisecond}
	finishServer(opts, "http://127.0.0.1:4999", "secret", false, make(chan struct{}))
	finalOut, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatal(err)
	}
	finalStr := string(finalOut)
	if !strings.Contains(finalStr, `"odea_entered"`) || !strings.Contains(finalStr, `"odea_entered_done"`) || !strings.Contains(finalStr, `"steered-ok"`) {
		t.Fatalf("v2 finishServer output missing expected lines:\n%s", finalStr)
	}
}

func TestOpenCode2BinaryCandidatesFallbackAfterOpenCode(t *testing.T) {
	t.Parallel()
	linux := agentCandidates("linux", "/home/alice")
	if !slices.Contains(linux, "/home/alice/.local/bin/opencode2") {
		t.Fatalf("linux candidates missing opencode2: %v", linux)
	}
	if slices.Index(linux, "/home/alice/.local/bin/opencode") > slices.Index(linux, "/home/alice/.local/bin/opencode2") {
		t.Fatalf("opencode must stay preferred over opencode2: %v", linux)
	}
	win := agentCandidates("windows", `C:\Users\alice`)
	if !strings.HasSuffix(win[len(win)-1], "opencode2.exe") {
		t.Fatalf("windows candidates missing opencode2.exe: %v", win)
	}
}
