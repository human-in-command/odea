package operations

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"odea/connector/internal/grammar"
	"odea/connector/internal/pyjson"
)

func TestDocReadySendsCheckWritingAndNamesTheDraftPanels(t *testing.T) {
	blocks := []takeBlock{
		{id: 901, version: 1, content: "## Done", progress: "written"},
	}
	service, seen := takeService(t, &blocks, func(rec recordedHTTP) *http.Response {
		if rec.Method == "POST" && rec.Path == "/api/v3/threads/42/decks/9/ready" {
			return jsonResp(409, json.RawMessage(`{"error":"draft_in_progress","why":"2 panel(s) of this document are not written yet.","what_to_do":"Wait until every panel is written or released, or send the same call with confirm=true to deliver anyway.","details":{"panels":[{"position":3,"progress":"to_write"},{"position":5,"progress":"writing","writer":"peer@host","writing_since":"2026-12-03T11:00:00Z"}]}}`))
		}
		return nil
	})

	resp := runCLI(t, service, []string{"doc", "ready", "42", "9"}, nil)
	if code, _ := pyjson.Int(resp.Get("code")); code != grammar.REFUSAL {
		t.Fatalf("expected a refusal, got: %s", resp.Get("output"))
	}
	out := s(resp.Get("output"))
	if !strings.Contains(out, "draft_in_progress") {
		t.Errorf("the refusal must carry its code, got:\n%s", out)
	}
	if !strings.Contains(out, "9.3 to write") || !strings.Contains(out, "9.5 being written by peer@host since") {
		t.Errorf("the refusal must name each panel and its writer, got:\n%s", out)
	}
	if !strings.Contains(out, "odea doc ready 42 9 --confirm") {
		t.Errorf("the refusal must give the command that delivers anyway, got:\n%s", out)
	}

	var sent recordedHTTP
	for _, rec := range *seen {
		if rec.Method == "POST" && rec.Path == "/api/v3/threads/42/decks/9/ready" {
			sent = rec
		}
	}
	if !strings.Contains(string(sent.RawBody), `"check_writing":true`) {
		t.Errorf("the command must always send check_writing, body: %s", sent.RawBody)
	}
	if strings.Contains(string(sent.RawBody), `"confirm":true`) {
		t.Errorf("without --confirm the body must not confirm, body: %s", sent.RawBody)
	}
}

func TestDocReadyConfirmDeliversWhilePanelsAreDrafted(t *testing.T) {
	blocks := []takeBlock{{id: 901, version: 1, content: "## Costs", progress: "to_write", announced: true}}
	service, seen := takeService(t, &blocks, func(rec recordedHTTP) *http.Response {
		if rec.Method == "POST" && rec.Path == "/api/v3/threads/42/decks/9/ready" {
			return jsonResp(200, json.RawMessage(`{"round":1,"warnings":[]}`))
		}
		return nil
	})

	resp := runCLI(t, service, []string{"doc", "ready", "42", "9", "--confirm"}, nil)
	out := s(resp.Get("output"))
	if !strings.Contains(out, "ok doc #9 ready") {
		t.Fatalf("expected the document delivered, got:\n%s", out)
	}
	var sent recordedHTTP
	for _, rec := range *seen {
		if rec.Method == "POST" && rec.Path == "/api/v3/threads/42/decks/9/ready" {
			sent = rec
		}
	}
	if !strings.Contains(string(sent.RawBody), `"confirm":true`) {
		t.Errorf("--confirm must reach the server, body: %s", sent.RawBody)
	}
}
