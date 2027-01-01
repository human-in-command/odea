package opencode

import (
	"encoding/json"
	"testing"
	"time"

	"odea/connector/internal/contract"
	"odea/connector/internal/turnwatch"
	"odea/shared/apiv3"
)

const googleRetryMessage = "You exceeded your current quota, please check your plan and billing details. Please retry in 10.339626946s."
const googleEmptyCredit = "You exceeded your current quota, please check your plan and billing details."

const googleRetryDelay = 10339626946 * time.Nanosecond

func rateLimitEvent(message string) string {
	data, _ := json.Marshal(map[string]any{
		"type": "error",
		"error": map[string]any{
			"name": "APIError",
			"data": map[string]any{"message": message, "statusCode": 429, "responseHeaders": map[string]string{}},
		},
	})
	return string(data) + "\n"
}

func apiKeyConv(a *Agent) *conversation {
	return a.newConv("job", "/repo", contract.Launch{AccountType: string(apiv3.ToolAccountTypeAPI)}, "", "")
}

func TestRetryInTextReadsTheAnnouncedDelay(t *testing.T) {
	for message, want := range map[string]time.Duration{
		googleRetryMessage:                 googleRetryDelay,
		"Rate limit reached, retry in 20s": 20 * time.Second,
		"please retry in 1m30s then":       90 * time.Second,
		"Please retry in 2h":               2 * time.Hour,
		"retry in 500ms":                   500 * time.Millisecond,
		googleEmptyCredit:                  0,
		"Please try again later":           0,
	} {
		if got := retryInText(message); got != want {
			t.Errorf("%q: delay = %v, want %v", message, got, want)
		}
	}
}

func TestShortWaitIsAWaitNotAPlanStop(t *testing.T) {
	a := newTestAgent()
	c := apiKeyConv(a)
	out := rateLimitEvent(googleRetryMessage)
	if r := ParseOutput(out); !r.ShortWait() {
		t.Fatalf("short wait not read: %+v", r)
	}
	f := a.collectFacts(c, out, "")
	if !f.RateLimited || !f.ShortWait || f.PlanExhausted {
		t.Fatalf("a short wait must not exhaust the plan: %+v", f)
	}
	if f.RetryAfter != googleRetryDelay {
		t.Fatalf("retry delay = %v", f.RetryAfter)
	}
	if _, _, _, _, report := a.quotaReportHook(c, f); report {
		t.Fatal("a short wait must not set the plan aside")
	}
}

func TestEmptyCreditKeepsItsPause(t *testing.T) {
	a := newTestAgent()
	c := apiKeyConv(a)
	f := a.collectFacts(c, rateLimitEvent(googleEmptyCredit), "")
	if f.ShortWait || !f.PlanExhausted || f.RetryAfter != 0 {
		t.Fatalf("empty credit must keep the plan pause: %+v", f)
	}
	if _, _, _, _, report := a.quotaReportHook(c, f); !report {
		t.Fatal("empty credit must still be set aside")
	}
}

func TestShortWaitFirstTurnIsRetriedNotReported(t *testing.T) {
	a := newTestAgent()
	c := apiKeyConv(a)
	if d := a.firstRetry(c, rateLimitEvent(googleRetryMessage), "", 0, time.Now()); d != googleRetryDelay {
		t.Fatalf("first turn delay = %v", d)
	}
	if d := a.firstRetry(c, rateLimitEvent(googleEmptyCredit), "", 0, time.Now()); d != 0 {
		t.Fatalf("empty credit first turn must not be retried: %v", d)
	}
}

func TestShortWaitStopKeepsItsDelay(t *testing.T) {
	reason, verdict := refusalLine(logLine("false", "AI_APICallError: "+googleRetryMessage))
	if verdict != turnwatch.Refused {
		t.Fatalf("verdict = %v, want Refused (no stop on a short wait)", verdict)
	}
	a := newTestAgent()
	f := a.collectFacts(apiKeyConv(a), stopEvent(reason), "")
	if f.PlanExhausted || !f.ShortWait || f.RetryAfter != googleRetryDelay {
		t.Fatalf("stopped short wait: %+v", f)
	}
}

func TestEmptyCreditLineStillStops(t *testing.T) {
	reason, verdict := refusalLine(logLine("false", "AI_APICallError: "+googleEmptyCredit))
	if verdict != turnwatch.Stop {
		t.Fatalf("verdict = %v, want Stop", verdict)
	}
	a := newTestAgent()
	f := a.collectFacts(apiKeyConv(a), stopEvent(reason), "")
	if !f.PlanExhausted {
		t.Fatalf("empty credit stop must carry the plan fact: %+v", f)
	}
}
