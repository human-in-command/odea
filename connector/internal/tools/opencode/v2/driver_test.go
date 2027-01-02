package v2_test

import (
	"encoding/json"
	"slices"
	"testing"
	"time"

	"odea/connector/internal/tools/opencode/driver"
	v2 "odea/connector/internal/tools/opencode/v2"
)

func TestV2RunAndAttachArgs(t *testing.T) {
	t.Parallel()
	drv := v2.New()
	if drv.Major() != "2" {
		t.Fatalf("Major() = %q, want 2", drv.Major())
	}
	args := drv.RunArgs(driver.TurnSpec{
		Folder:     "/repo",
		Resumption: "ses_abc12345",
		Model:      "openrouter/google/gemma:free",
		Variant:    "high",
		ExtraArgs:  []string{"--dir", "/ignored", "--server", "http://bad", "--standalone", "--thinking"},
	})
	want := []string{
		"run", "--standalone", "--format", "json", "--print-logs", "--log-level", "error", "--auto",
		"-s", "ses_abc12345", "-m", "openrouter/google/gemma:free#high", "--thinking",
	}
	if !slices.Equal(args, want) {
		t.Fatalf("RunArgs = %v, want %v", args, want)
	}

	attached := drv.AttachArgs(args, "http://127.0.0.1:4999")
	if slices.Contains(attached, "--standalone") {
		t.Fatalf("AttachArgs must drop --standalone: %v", attached)
	}
	if attached[0] != "run" || attached[1] != "--server" || attached[2] != "http://127.0.0.1:4999" {
		t.Fatalf("AttachArgs = %v", attached)
	}
}

func TestV2ServerProtocolPathsAndPayload(t *testing.T) {
	t.Parallel()
	drv := v2.New()
	if drv.ServerProbePath() != "/api/session" {
		t.Fatalf("ServerProbePath = %q", drv.ServerProbePath())
	}
	if drv.PromptPath("ses_1") != "/api/session/ses_1/prompt" {
		t.Fatalf("PromptPath = %q", drv.PromptPath("ses_1"))
	}
	if drv.MessagePath("ses_1", "msg_1") != "/api/session/ses_1/message/msg_1" {
		t.Fatalf("MessagePath = %q", drv.MessagePath("ses_1", "msg_1"))
	}
	if drv.MessagesPath("ses_1", 10) != "/api/session/ses_1/message?limit=10" {
		t.Fatalf("MessagesPath = %q", drv.MessagesPath("ses_1", 10))
	}
	if !slices.Equal(drv.ModelsArgs("openrouter"), []string{"models", "--standalone"}) {
		t.Fatalf("ModelsArgs = %v", drv.ModelsArgs("openrouter"))
	}
	if !slices.Equal(drv.ServeArgs(), []string{"serve", "--hostname", "127.0.0.1", "--port", "0", "--print-logs", "--log-level", "error"}) {
		t.Fatalf("ServeArgs = %v", drv.ServeArgs())
	}
	if drv.UpdateUnavailableReason() == "" {
		t.Fatal("v2 update must stay refused until tried")
	}

	var body map[string]string
	if err := json.Unmarshal(drv.PromptBody("msg_1", "hello Alice", "fake/m", "high"), &body); err != nil {
		t.Fatal(err)
	}
	if body["id"] != "msg_1" || body["text"] != "hello Alice" {
		t.Fatalf("PromptBody = %+v", body)
	}
}

const v2MessagesJSON = `{"data":[
  {"id":"msg_5","time":{"created":5},"type":"idle","outcome":"succeeded"},
  {"id":"msg_4","time":{"created":4,"completed":4.5},"type":"assistant","content":[{"type":"text","text":"reply-2"}]},
  {"id":"msg_3","time":{"created":3},"text":"steer-msg","type":"user"},
  {"id":"msg_2","time":{"created":2,"completed":2.5},"type":"assistant","content":[{"type":"tool","name":"shell"}]},
  {"id":"msg_1","time":{"created":1},"text":"initial","type":"user"}
],"cursor":{"next":"opaque"}}`

func TestV2ParseMessagesAndChronologicalSettlement(t *testing.T) {
	t.Parallel()
	drv := v2.New()
	msgs, rawCount, err := drv.ParseMessages([]byte(v2MessagesJSON))
	if err != nil {
		t.Fatal(err)
	}
	if rawCount != 5 {
		t.Fatalf("rawCount = %d, want 5 (includes idle marker)", rawCount)
	}
	if len(msgs) != 4 || msgs[0].ID != "msg_1" || msgs[3].ID != "msg_4" || msgs[3].Text != "reply-2" || !msgs[3].Done {
		t.Fatalf("chronological msgs = %+v", msgs)
	}

	own := func(m driver.SessionMessage) bool { return m.ID == "msg_3" }
	answered := drv.AnsweredUsers(msgs)
	if len(answered) != 2 || answered[0].ID != "msg_1" || answered[1].ID != "msg_3" {
		t.Fatalf("AnsweredUsers = %+v", answered)
	}
	if !drv.Settled(msgs, own) {
		t.Fatal("settled should be true when assistant after steer completed")
	}

	streaming := slices.Clone(msgs)
	streaming[3].Done = false
	if drv.Settled(streaming, own) {
		t.Fatal("streaming assistant after steer must not be settled")
	}

	unanswered := append(slices.Clone(msgs), driver.SessionMessage{ID: "msg_6", Role: "user", Text: "late"})
	ownLate := func(m driver.SessionMessage) bool { return m.ID == "msg_6" }
	if drv.Settled(unanswered, ownLate) {
		t.Fatal("unanswered steer message must not be settled")
	}
}

func TestV2FlatErrorAndStdoutRetryRefusal(t *testing.T) {
	t.Parallel()
	drv := v2.New()
	rawErr := `{"type":"error","timestamp":1,"sessionID":"ses_d2b74d67affeJElS7sjEv1CeLu","error":{"type":"provider.invalid-request","message":"No endpoints found for fake/gone-model: not found","status":404}}`
	event, ok := drv.ParseErrorEvent([]byte(rawErr), time.Now())
	if !ok || event.Status != 404 || event.Message != "No endpoints found for fake/gone-model: not found" {
		t.Fatalf("ParseErrorEvent = (%+v, %v)", event, ok)
	}

	raw429 := `{"type":"error","error":{"type":"provider.rate-limit","message":"Rate limit exceeded","status":429,"retryAfterMs":45000}}`
	ev429, ok := drv.ParseErrorEvent([]byte(raw429), time.Now())
	if !ok || ev429.Status != 429 || ev429.RetryAfter != 45*time.Second {
		t.Fatalf("ParseErrorEvent 429 = (%+v, %v)", ev429, ok)
	}

	if drv.RefusalSource() != driver.RefusalStdout {
		t.Fatalf("RefusalSource = %v, want RefusalStdout", drv.RefusalSource())
	}
	retryLine := `{"type":"retry","sessionID":"ses_1","attempt":2,"error":{"type":"provider.rate-limit","message":"Rate limit exceeded: free-models-per-day.","status":429,"retryAfterMs":60000}}`
	if msg, ok := drv.ExtractRefusal(retryLine); !ok || msg != "Rate limit exceeded: free-models-per-day." {
		t.Fatalf("ExtractRefusal = (%q, %v)", msg, ok)
	}
	if _, ok := drv.ExtractRefusal(`{"type":"text","part":{"text":"hello"}}`); ok {
		t.Fatal("non-retry JSON event must not extract refusal")
	}
}
