package operations

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"odea/connector/internal/api"
	"odea/connector/internal/grammar"
	"odea/connector/internal/local"
	"odea/shared/apiv3"
)

func stepsOps(handler func(method, path string, body any) (any, error)) (*Operations, *[]recordedCall) {
	seen := &[]recordedCall{}
	g := &Operations{raw: rawOf(func(m, p string, body any) (any, error) {
		*seen = append(*seen, recordedCall{m, p, body})
		return handler(m, p, body)
	})}
	return g, seen
}

func stepsDetail(t *testing.T, steps apiv3.ThreadSteps) json.RawMessage {
	t.Helper()
	raw, err := json.Marshal(apiv3.ThreadDetail{ID: 35, Subject: "Thread", State: apiv3.ThreadStateOpen, Steps: steps})
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func stepsReply(t *testing.T, steps apiv3.ThreadSteps) json.RawMessage {
	t.Helper()
	raw, err := json.Marshal(apiv3.ReplaceThreadStepsResponse{ThreadID: 35, Steps: steps})
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func aStep(id int64, status apiv3.ThreadStepStatus, body string) apiv3.ThreadStep {
	return apiv3.ThreadStep{ID: id, Status: status, Body: body}
}

func baseSteps() []apiv3.ThreadStep {
	return []apiv3.ThreadStep{
		aStep(101, apiv3.ThreadStepStatusDone, "design"),
		aStep(102, apiv3.ThreadStepStatusInProgress, "code"),
		aStep(103, apiv3.ThreadStepStatusToDiscuss, "review"),
	}
}

func stepsHandler(t *testing.T, current, put apiv3.ThreadSteps) func(method, path string, body any) (any, error) {
	t.Helper()
	return func(m, p string, _ any) (any, error) {
		switch m {
		case "GET":
			if p != "/api/v3/threads/35" {
				t.Fatalf("GET path = %q", p)
			}
			return stepsDetail(t, current), nil
		case "PUT":
			if p != "/api/v3/threads/35/steps" {
				t.Fatalf("PUT path = %q", p)
			}
			return stepsReply(t, put), nil
		default:
			t.Fatalf("unexpected method %q", m)
			return nil, nil
		}
	}
}

func stepsPutBody(t *testing.T, seen *[]recordedCall) apiv3.ReplaceThreadStepsRequest {
	t.Helper()
	for _, c := range *seen {
		if c.method != "PUT" {
			continue
		}
		req, ok := c.body.(apiv3.ReplaceThreadStepsRequest)
		if !ok {
			t.Fatalf("PUT body = %T, want apiv3.ReplaceThreadStepsRequest", c.body)
		}
		return req
	}
	t.Fatalf("no PUT call in %+v", *seen)
	return apiv3.ReplaceThreadStepsRequest{}
}

func stepsCallCount(seen *[]recordedCall, method string) int {
	n := 0
	for _, c := range *seen {
		if c.method == method {
			n++
		}
	}
	return n
}

func checkStepInput(t *testing.T, in apiv3.ThreadStepInput, wantID *int64, wantStatus apiv3.ThreadStepStatus, wantBody string) {
	t.Helper()
	if in.Body != wantBody || in.Status != wantStatus {
		t.Fatalf("input = %+v, want body %q status %q", in, wantBody, wantStatus)
	}
	if wantID == nil {
		if in.ID != nil {
			t.Fatalf("input %q: ID = %d, want nil (new step)", wantBody, *in.ID)
		}
		return
	}
	if in.ID == nil || *in.ID != *wantID {
		t.Fatalf("input %q: ID = %v, want %d", wantBody, in.ID, *wantID)
	}
}

func idPtr(id int64) *int64 { return &id }

func TestStepsShowEmpty(t *testing.T) {
	current := apiv3.ThreadSteps{Version: "v0", Items: []apiv3.ThreadStep{}}
	g, seen := stepsOps(stepsHandler(t, current, current))
	out, err := g.steps(A{"thread": grammar.Int64(35)}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if out.Text != "no step · thread 35" {
		t.Fatalf("output = %q", out.Text)
	}
	if len(*seen) != 1 || (*seen)[0].method != "GET" {
		t.Fatalf("calls = %+v, want one GET", *seen)
	}
	if !strings.Contains(out.Output(true), `"version": "v0"`) {
		t.Fatalf("--json output = %s, want the raw server answer", out.Output(true))
	}
}

func TestStepsShowFilledOnePerLineAndJSON(t *testing.T) {
	current := apiv3.ThreadSteps{Version: "v1", Items: []apiv3.ThreadStep{
		aStep(412, apiv3.ThreadStepStatusDone, "design"),
		aStep(413, apiv3.ThreadStepStatusInProgress, "code"),
	}}
	g, _ := stepsOps(stepsHandler(t, current, current))
	out, err := g.steps(A{"thread": grammar.Int64(35)}, nil)
	if err != nil {
		t.Fatal(err)
	}
	want := "Steps · thread 35\n1 [done] design\n2 [in_progress] code"
	if out.Text != want {
		t.Fatalf("output\n got %q\nwant %q", out.Text, want)
	}
	if strings.Contains(out.Text, "412") {
		t.Fatalf("shown text must number 1..N, not database IDs: %q", out.Text)
	}
	raw := out.Output(true)
	if !strings.Contains(raw, `"id": 412`) || !strings.Contains(raw, `"version": "v1"`) {
		t.Fatalf("--json must keep the raw server answer, got:\n%s", raw)
	}
}

func TestStepsShowStale(t *testing.T) {
	current := apiv3.ThreadSteps{Version: "v1", Stale: true, Items: baseSteps()}
	g, _ := stepsOps(stepsHandler(t, current, current))
	out, err := g.steps(A{"thread": grammar.Int64(35)}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.Text, "Steps · thread 35 (stale)") ||
		!strings.Contains(out.Text, "3 [to_discuss] review") {
		t.Fatalf("output = %q, want (stale) and numbered steps", out.Text)
	}
}

func TestStepsReplaceFromStdinPreservesUnchanged(t *testing.T) {
	current := apiv3.ThreadSteps{Version: "v1", Items: baseSteps()}
	put := apiv3.ThreadSteps{Version: "v2", Items: []apiv3.ThreadStep{
		aStep(101, apiv3.ThreadStepStatusDone, "design"),
		aStep(102, apiv3.ThreadStepStatusInProgress, "code"),
		aStep(104, apiv3.ThreadStepStatusToDiscuss, "ship it"),
		aStep(103, apiv3.ThreadStepStatusToDiscuss, "review"),
	}}
	g, seen := stepsOps(stepsHandler(t, current, put))
	text := "  design  \n\ncode\nship it\nreview\n"
	out, err := g.steps(A{"thread": grammar.Int64(35)}, &text)
	if err != nil {
		t.Fatal(err)
	}
	req := stepsPutBody(t, seen)
	if req.Version != "v1" {
		t.Fatalf("PUT version = %q, want v1 (the version read)", req.Version)
	}
	if len(req.Steps) != 4 {
		t.Fatalf("PUT steps = %+v", req.Steps)
	}
	checkStepInput(t, req.Steps[0], idPtr(101), apiv3.ThreadStepStatusDone, "design")
	checkStepInput(t, req.Steps[1], idPtr(102), apiv3.ThreadStepStatusInProgress, "code")
	checkStepInput(t, req.Steps[2], nil, apiv3.ThreadStepStatusToDiscuss, "ship it")
	checkStepInput(t, req.Steps[3], idPtr(103), apiv3.ThreadStepStatusToDiscuss, "review")
	if !strings.Contains(out.Text, "3 [to_discuss] ship it") {
		t.Fatalf("output after PUT = %q", out.Text)
	}
	if !strings.Contains(out.Output(true), `"version": "v2"`) {
		t.Fatalf("--json after PUT must keep the PUT answer, got:\n%s", out.Output(true))
	}
}

func TestStepsReplaceFromStdinConsumesEachCurrentAtMostOnce(t *testing.T) {
	current := apiv3.ThreadSteps{Version: "v1", Items: []apiv3.ThreadStep{
		aStep(201, apiv3.ThreadStepStatusDone, "repeat"),
		aStep(202, apiv3.ThreadStepStatusToDiscuss, "repeat"),
	}}
	g, seen := stepsOps(stepsHandler(t, current, current))
	text := "repeat\nrepeat\nrepeat\n"
	if _, err := g.steps(A{"thread": grammar.Int64(35)}, &text); err != nil {
		t.Fatal(err)
	}
	req := stepsPutBody(t, seen)
	if len(req.Steps) != 3 {
		t.Fatalf("PUT steps = %+v", req.Steps)
	}
	checkStepInput(t, req.Steps[0], idPtr(201), apiv3.ThreadStepStatusDone, "repeat")
	checkStepInput(t, req.Steps[1], idPtr(202), apiv3.ThreadStepStatusToDiscuss, "repeat")
	checkStepInput(t, req.Steps[2], nil, apiv3.ThreadStepStatusToDiscuss, "repeat")
}

func TestStepsDone(t *testing.T) {
	current := apiv3.ThreadSteps{Version: "v1", Items: baseSteps()}
	g, seen := stepsOps(stepsHandler(t, current, current))
	if _, err := g.steps(A{"thread": grammar.Int64(35), "done": grammar.Int64(2)}, nil); err != nil {
		t.Fatal(err)
	}
	req := stepsPutBody(t, seen)
	checkStepInput(t, req.Steps[0], idPtr(101), apiv3.ThreadStepStatusDone, "design")
	checkStepInput(t, req.Steps[1], idPtr(102), apiv3.ThreadStepStatusDone, "code")
	checkStepInput(t, req.Steps[2], idPtr(103), apiv3.ThreadStepStatusToDiscuss, "review")
}

func TestStepsCurrentDemotesOtherInProgress(t *testing.T) {
	current := apiv3.ThreadSteps{Version: "v1", Items: baseSteps()}
	g, seen := stepsOps(stepsHandler(t, current, current))
	if _, err := g.steps(A{"thread": grammar.Int64(35), "current": grammar.Int64(3)}, nil); err != nil {
		t.Fatal(err)
	}
	req := stepsPutBody(t, seen)
	checkStepInput(t, req.Steps[0], idPtr(101), apiv3.ThreadStepStatusDone, "design")
	checkStepInput(t, req.Steps[1], idPtr(102), apiv3.ThreadStepStatusToDiscuss, "code")
	checkStepInput(t, req.Steps[2], idPtr(103), apiv3.ThreadStepStatusInProgress, "review")
}

func TestStepsDoneAndCurrentTogether(t *testing.T) {
	current := apiv3.ThreadSteps{Version: "v1", Items: baseSteps()}
	g, seen := stepsOps(stepsHandler(t, current, current))
	args := A{"thread": grammar.Int64(35), "done": grammar.Int64(3), "current": grammar.Int64(2)}
	if _, err := g.steps(args, nil); err != nil {
		t.Fatal(err)
	}
	if stepsCallCount(seen, "PUT") != 1 {
		t.Fatalf("PUT calls = %+v, want one PUT for both flags", *seen)
	}
	req := stepsPutBody(t, seen)
	checkStepInput(t, req.Steps[0], idPtr(101), apiv3.ThreadStepStatusDone, "design")
	checkStepInput(t, req.Steps[1], idPtr(102), apiv3.ThreadStepStatusInProgress, "code")
	checkStepInput(t, req.Steps[2], idPtr(103), apiv3.ThreadStepStatusDone, "review")
}

func TestStepsDoneAndCurrentTogetherDemotes(t *testing.T) {
	current := apiv3.ThreadSteps{Version: "v1", Items: []apiv3.ThreadStep{
		aStep(101, apiv3.ThreadStepStatusInProgress, "design"),
		aStep(102, apiv3.ThreadStepStatusToDiscuss, "code"),
		aStep(103, apiv3.ThreadStepStatusToDiscuss, "review"),
	}}
	g, seen := stepsOps(stepsHandler(t, current, current))
	args := A{"thread": grammar.Int64(35), "done": grammar.Int64(2), "current": grammar.Int64(3)}
	if _, err := g.steps(args, nil); err != nil {
		t.Fatal(err)
	}
	req := stepsPutBody(t, seen)
	checkStepInput(t, req.Steps[0], idPtr(101), apiv3.ThreadStepStatusToDiscuss, "design")
	checkStepInput(t, req.Steps[1], idPtr(102), apiv3.ThreadStepStatusDone, "code")
	checkStepInput(t, req.Steps[2], idPtr(103), apiv3.ThreadStepStatusInProgress, "review")
}

func TestStepsDoneAndCurrentSameStepRefused(t *testing.T) {
	current := apiv3.ThreadSteps{Version: "v1", Items: baseSteps()}
	g, seen := stepsOps(stepsHandler(t, current, current))
	args := A{"thread": grammar.Int64(35), "done": grammar.Int64(2), "current": grammar.Int64(2)}
	if _, err := g.steps(args, nil); err == nil || !strings.Contains(err.Error(), "cannot target the same step") {
		t.Fatalf("err = %v, want refusal of the same step for --done/--current", err)
	}
	if stepsCallCount(seen, "PUT") != 0 {
		t.Fatalf("nothing must be sent: %+v", *seen)
	}
}

func TestStepsOutOfBoundsRefused(t *testing.T) {
	current := apiv3.ThreadSteps{Version: "v1", Items: baseSteps()}
	for _, args := range []A{
		{"thread": grammar.Int64(35), "done": grammar.Int64(4)},
		{"thread": grammar.Int64(35), "current": grammar.Int64(0)},
		{"thread": grammar.Int64(35), "current": grammar.Int64(int64(1)<<32 + 1)},
	} {
		g, seen := stepsOps(stepsHandler(t, current, current))
		_, err := g.steps(args, nil)
		var refusal *local.LocalRefusal
		if !errors.As(err, &refusal) || refusal.Code != "usage" || !strings.Contains(refusal.WhatToDo, "between 1 and 3") {
			t.Fatalf("args %v: err = %v, want a 1..3 bound refusal", args, err)
		}
		if stepsCallCount(seen, "PUT") != 0 {
			t.Fatalf("args %v: nothing must be sent: %+v", args, *seen)
		}
	}
}

func TestStepsAdvanceOnEmptyListRefused(t *testing.T) {
	current := apiv3.ThreadSteps{Version: "v0", Items: []apiv3.ThreadStep{}}
	g, seen := stepsOps(stepsHandler(t, current, current))
	_, err := g.steps(A{"thread": grammar.Int64(35), "done": grammar.Int64(1)}, nil)
	if err == nil || !strings.Contains(err.Error(), "no steps in thread 35") {
		t.Fatalf("err = %v, want the clear empty-list refusal", err)
	}
	if strings.Contains(err.Error(), "between 1 and 0") {
		t.Fatalf("err must not say between 1 and 0: %v", err)
	}
	if stepsCallCount(seen, "PUT") != 0 {
		t.Fatalf("nothing must be sent: %+v", *seen)
	}
}

func TestStepsStdinPlusFlagsRefused(t *testing.T) {
	current := apiv3.ThreadSteps{Version: "v1", Items: baseSteps()}
	text := "design\n"
	for _, args := range []A{
		{"thread": grammar.Int64(35), "done": grammar.Int64(1)},
		{"thread": grammar.Int64(35), "current": grammar.Int64(1)},
	} {
		g, seen := stepsOps(stepsHandler(t, current, current))
		txt := text
		if _, err := g.steps(args, &txt); err == nil || !strings.Contains(err.Error(), "cannot be combined") {
			t.Fatalf("args %v: err = %v, want the stdin+flags refusal", args, err)
		}
		if stepsCallCount(seen, "PUT") != 0 {
			t.Fatalf("args %v: nothing must be sent: %+v", args, *seen)
		}
	}
}

func TestStepsStaleVersionShowsFreshListFromRefusal(t *testing.T) {
	current := apiv3.ThreadSteps{Version: "v1", Items: []apiv3.ThreadStep{
		aStep(101, apiv3.ThreadStepStatusToDiscuss, "old step"),
	}}
	refusalBody := `{"error":"stale_version","why":"Thread steps version mismatch.","what_to_do":"Reload the current steps and retry with their current version.","details":{"current_version":"v2","steps":[{"id":901,"status":"done","body":"fresh one"},{"id":902,"status":"in_progress","body":"fresh two"}]}}`
	g, seen := stepsOps(func(m, _ string, _ any) (any, error) {
		if m == "GET" {
			return stepsDetail(t, current), nil
		}
		return nil, api.DecodeRefusal(409, []byte(refusalBody))
	})
	out, err := g.steps(A{"thread": grammar.Int64(35), "done": grammar.Int64(1)}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if out.Code != grammar.REFUSAL {
		t.Fatalf("code = %d, want REFUSAL; output = %q", out.Code, out.Text)
	}
	for _, want := range []string{
		"1 [done] fresh one",
		"2 [in_progress] fresh two",
		"odea steps 35 --done <n>",
		"odea steps 35 --current <n>",
		"odea steps 35 <<'EOF'",
	} {
		if !strings.Contains(out.Text, want) {
			t.Fatalf("stale output missing %q:\n%s", want, out.Text)
		}
	}
	if strings.Contains(out.Text, "old step") {
		t.Fatalf("stale output must show the fresh list, not the list read first:\n%s", out.Text)
	}
	if strings.Contains(out.Text, "--version") {
		t.Fatalf("odea steps has no --version option to advise:\n%s", out.Text)
	}
	if req := stepsPutBody(t, seen); req.Version != "v1" {
		t.Fatalf("PUT version = %q, want the stale v1 attempted", req.Version)
	}
	if !strings.Contains(out.Output(true), `"current_version": "v2"`) {
		t.Fatalf("--json must keep the refusal body, got:\n%s", out.Output(true))
	}
}

func TestThreadShowsVisibleHiddenDoneAndStale(t *testing.T) {
	steps := apiv3.ThreadSteps{
		Version:    "v1",
		Stale:      true,
		HiddenDone: 2,
		Items: []apiv3.ThreadStep{
			aStep(101, apiv3.ThreadStepStatusDone, "first done"),
			aStep(102, apiv3.ThreadStepStatusDone, "second done"),
			aStep(103, apiv3.ThreadStepStatusInProgress, "code"),
			aStep(104, apiv3.ThreadStepStatusToDiscuss, "review"),
		},
		Visible: []apiv3.ThreadStep{
			aStep(103, apiv3.ThreadStepStatusInProgress, "code"),
			aStep(104, apiv3.ThreadStepStatusToDiscuss, "review"),
		},
	}
	g, _ := stepsOps(func(m, _ string, _ any) (any, error) {
		return stepsDetail(t, steps), nil
	})
	out, err := g.thread(A{"thread": grammar.Int64(35)}, nil)
	if err != nil {
		t.Fatal(err)
	}
	want := "Steps: 3 [in_progress] code · 4 [to_discuss] review (+2 done) (stale)"
	if !strings.Contains(out.Text, want) {
		t.Fatalf("thread output missing %q:\n%s", want, out.Text)
	}
	if strings.Contains(out.Text, "first done") {
		t.Fatalf("hidden done steps must stay hidden in odea thread:\n%s", out.Text)
	}
}

func TestDecodeStaleStepsFromEnvelopeDetails(t *testing.T) {
	var env apiv3.ErrorResponse
	raw := `{"error":"stale_version","details":{"current_version":"v9","steps":[{"id":901,"status":"done","body":"design"}]}}`
	if err := json.Unmarshal([]byte(raw), &env); err != nil {
		t.Fatal(err)
	}
	ra := api.NewRefusal(409, nil)
	ra.Envelope = &env
	steps, version := decodeStaleSteps(ra)
	if version != "v9" || len(steps) != 1 || steps[0].ID != 901 || steps[0].Body != "design" {
		t.Fatalf("decodeStaleSteps = %v, %q", steps, version)
	}
}

func TestThreadFallsBackToItemsWhenVisibleEmpty(t *testing.T) {
	steps := apiv3.ThreadSteps{Version: "v1", Items: []apiv3.ThreadStep{
		aStep(901, apiv3.ThreadStepStatusDone, "design"),
		aStep(902, apiv3.ThreadStepStatusToDiscuss, "code"),
	}}
	g, _ := stepsOps(func(m, _ string, _ any) (any, error) {
		return stepsDetail(t, steps), nil
	})
	out, err := g.thread(A{"thread": grammar.Int64(35)}, nil)
	if err != nil {
		t.Fatal(err)
	}
	want := "Steps: 1 [done] design · 2 [to_discuss] code"
	if !strings.Contains(out.Text, want) {
		t.Fatalf("thread output missing %q:\n%s", want, out.Text)
	}
}
