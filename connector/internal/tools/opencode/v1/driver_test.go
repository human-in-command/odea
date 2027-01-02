package v1_test

import (
	"slices"
	"strings"
	"testing"
	"time"

	"odea/connector/internal/tools/opencode/driver"
	v1 "odea/connector/internal/tools/opencode/v1"
)

func TestV1RunAndAttachArgs(t *testing.T) {
	t.Parallel()
	drv := v1.New()
	if drv.Major() != "1" {
		t.Fatalf("Major() = %q, want 1", drv.Major())
	}
	args := drv.RunArgs(driver.TurnSpec{
		Folder:     "/repo",
		Resumption: "ses_abc12345",
		Model:      "openrouter/google/gemma:free",
		Variant:    "high",
		ExtraArgs:  []string{"--dir", "/ignored", "--variant", "low", "--thinking"},
	})
	want := []string{
		"run", "--format", "json", "--print-logs", "--log-level", "ERROR",
		"--dir", "/repo", "--auto", "--session", "ses_abc12345",
		"--model", "openrouter/google/gemma:free", "--variant", "high", "--thinking",
	}
	if !slices.Equal(args, want) {
		t.Fatalf("RunArgs = %v, want %v", args, want)
	}
	attached := drv.AttachArgs(args, "http://127.0.0.1:4321")
	if attached[0] != "run" || attached[1] != "--attach" || attached[2] != "http://127.0.0.1:4321" {
		t.Fatalf("AttachArgs = %v", attached)
	}
}

func TestV1ServerProtocolPathsAndParsing(t *testing.T) {
	t.Parallel()
	drv := v1.New()
	if drv.ServerProbePath() != "/session" {
		t.Fatalf("ServerProbePath = %q", drv.ServerProbePath())
	}
	if drv.PromptPath("ses_1") != "/session/ses_1/prompt_async" {
		t.Fatalf("PromptPath = %q", drv.PromptPath("ses_1"))
	}
	if drv.MessagePath("ses_1", "msg_1") != "/session/ses_1/message/msg_1" {
		t.Fatalf("MessagePath = %q", drv.MessagePath("ses_1", "msg_1"))
	}
	if drv.MessagesPath("ses_1", 10) != "/session/ses_1/message?limit=10" {
		t.Fatalf("MessagesPath = %q", drv.MessagesPath("ses_1", 10))
	}
	if drv.UpdateUnavailableReason() != "" {
		t.Fatalf("v1 update must stay available, got %q", drv.UpdateUnavailableReason())
	}

	event, ok := drv.ParseErrorEvent([]byte(`{"type":"error","error":{"name":"APIError","data":{"message":"Quota exceeded","statusCode":429,"responseHeaders":{"Retry-After":"45"}}}}`), time.Now())
	if !ok || event.Message != "Quota exceeded" || event.Status != 429 || event.RetryAfter != 45*time.Second {
		t.Fatalf("ParseErrorEvent = (%+v, %v)", event, ok)
	}

	if drv.RefusalSource() != driver.RefusalStderr {
		t.Fatalf("RefusalSource = %v, want RefusalStderr", drv.RefusalSource())
	}
	line := `level=ERROR message="stream error" small=false error.error="Key limit exceeded"`
	if msg, ok := drv.ExtractRefusal(line); !ok || msg != "Key limit exceeded" {
		t.Fatalf("ExtractRefusal = (%q, %v)", msg, ok)
	}
	if _, ok := drv.ExtractRefusal(strings.Replace(line, "small=false", "small=true", 1)); ok {
		t.Fatal("small=true stream errors must be ignored")
	}
}
