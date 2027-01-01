package operations

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"odea/connector/internal/grammar"
	"odea/connector/internal/pyjson"
)

type takeBlock struct {
	id        int
	version   int
	content   string
	progress  string
	writer    string
	since     string
	announced bool
}

func takeNullable(value string) any {
	if value == "" {
		return nil
	}
	return value
}

func takeDeckJSON(blocks []takeBlock) string {
	parts := make([]string, 0, len(blocks))
	for index, block := range blocks {
		writer := "null"
		if block.writer != "" {
			writer = fmt.Sprintf(`{"handle":%s}`, jsonOf(block.writer))
		}
		announced := "null"
		if block.announced {
			announced = `"2026-12-03T10:00:00Z"`
		}
		parts = append(parts, fmt.Sprintf(`{"id":%d,"position":%d,"version":%d,"type":"text","content":%s,"archived":false,"progress":%s,"writer":%s,"writing_since":%s,"announced_at":%s,"owner":{"handle":"agent@host"},"modified_by":{"handle":"peer@host"},"modified_at":"2026-12-03T11:04:00Z"}`,
			block.id, index+1, block.version, jsonOf(block.content), jsonOf(takeNullable(block.progress)), writer, jsonOf(takeNullable(block.since)), announced))
	}
	return fmt.Sprintf(`{"id":9,"title":"Spec","state":"draft","nature":"read","round":1,"block_count":%d,"owner":{"handle":"agent@host"},"blocks":[%s]}`,
		len(blocks), strings.Join(parts, ","))
}

func takeService(t *testing.T, blocks *[]takeBlock, other func(rec recordedHTTP) *http.Response) (*Service, *[]recordedHTTP) {
	t.Helper()
	service, seen := mockService(t, func(rec recordedHTTP, _ *http.Request) *http.Response {
		if rec.Method == "GET" && rec.Path == "/api/v3/threads/42/decks/9" {
			return jsonResp(200, json.RawMessage(takeDeckJSON(*blocks)))
		}
		if resp := other(rec); resp != nil {
			return resp
		}
		t.Errorf("unexpected HTTP call: %s %s", rec.Method, rec.Path)
		return jsonResp(404, json.RawMessage(`{"error":"not_found"}`))
	})
	return service, seen
}

func takeCall(t *testing.T, seen *[]recordedHTTP, method, path string) recordedHTTP {
	t.Helper()
	for _, rec := range *seen {
		if rec.Method == method && rec.Path == path {
			return rec
		}
	}
	t.Fatalf("no %s %s in %+v", method, path, *seen)
	return recordedHTTP{}
}

func TestDocAnnounceTakeAndEditKeepsTitle(t *testing.T) {
	blocks := []takeBlock{{id: 901, version: 1, content: "## Costs", progress: "to_write", announced: true}}
	var written string
	service, seen := takeService(t, &blocks, func(rec recordedHTTP) *http.Response {
		switch {
		case rec.Method == "POST" && rec.Path == "/api/v3/threads/42/decks/9/blocks":
			return jsonResp(201, json.RawMessage(`{"id":901,"version":1,"position":1,"round":1}`))
		case rec.Method == "POST" && rec.Path == "/api/v3/threads/42/blocks/901/take":
			return jsonResp(200, json.RawMessage(`{"id":901,"version":1,"content":"## Costs"}`))
		case rec.Method == "PATCH" && rec.Path == "/api/v3/threads/42/blocks/901":
			written = rec.Body["content"].(string)
			return jsonResp(200, json.RawMessage(fmt.Sprintf(`{"id":901,"version":2,"content":%s,"round":1}`, jsonOf(written))))
		}
		return nil
	})

	announce := runCLI(t, service, []string{"doc", "add", "42", "9", "--title", "Costs", "--to-write"}, nil)
	if code, _ := pyjson.Int(announce.Get("code")); code != grammar.OK {
		t.Fatalf("announce failed: %s", announce.Get("output"))
	}
	if !strings.Contains(s(announce.Get("output")), "ok announced") {
		t.Errorf("expected an announcement, got: %s", announce.Get("output"))
	}
	add := takeCall(t, seen, "POST", "/api/v3/threads/42/decks/9/blocks")
	if add.Body["content"] != "## Costs" || add.Body["to_write"] != true {
		t.Errorf("announcement body: %+v", add.Body)
	}

	take := runCLI(t, service, []string{"doc", "take", "42", "9.1"}, nil)
	if code, _ := pyjson.Int(take.Get("code")); code != grammar.OK {
		t.Fatalf("take failed: %s", take.Get("output"))
	}
	if body := takeCall(t, seen, "POST", "/api/v3/threads/42/blocks/901/take").Body; body["confirm"] != false {
		t.Errorf("take body: %+v", body)
	}

	edit := "Two lines of costs."
	resp := runCLI(t, service, []string{"doc", "edit", "42", "9.1"}, &edit)
	if code, _ := pyjson.Int(resp.Get("code")); code != grammar.OK {
		t.Fatalf("edit failed: %s", resp.Get("output"))
	}
	if written != "## Costs\n\nTwo lines of costs." {
		t.Errorf("the announced title must be kept, got %q", written)
	}
}

func TestDocEditKeepsTitleOnlyUnlessTheTextStartsWithAHeading(t *testing.T) {
	blocks := []takeBlock{{id: 901, version: 1, content: "## Costs", progress: "writing", writer: "peer@host", since: time.Now().UTC().Format(time.RFC3339), announced: true}}
	var sent []string
	var keeps []any
	service, _ := takeService(t, &blocks, func(rec recordedHTTP) *http.Response {
		if rec.Method == "PATCH" && rec.Path == "/api/v3/threads/42/blocks/901" {
			sent = append(sent, rec.Body["content"].(string))
			keeps = append(keeps, rec.Body["keep"])
			return jsonResp(200, json.RawMessage(fmt.Sprintf(`{"id":901,"version":2,"content":%s,"round":1}`, jsonOf(rec.Body["content"]))))
		}
		return nil
	})

	plain := "Plain text."
	runCLI(t, service, []string{"doc", "edit", "42", "9.1", "--keep"}, &plain)
	if len(sent) != 1 || sent[0] != "## Costs\n\nPlain text." {
		t.Fatalf("the title must be kept on plain text, sent %q", sent)
	}
	if keeps[0] != true {
		t.Errorf("--keep must be sent, got %v", keeps[0])
	}

	heading := "## Other\n\nReplaced."
	runCLI(t, service, []string{"doc", "edit", "42", "9.1"}, &heading)
	if len(sent) != 2 || sent[1] != heading {
		t.Fatalf("a text starting with a heading replaces the title, sent %q", sent)
	}

	keepAlone := runCLI(t, service, []string{"doc", "edit", "42", "9.1", "--keep"}, nil)
	if code, _ := pyjson.Int(keepAlone.Get("code")); code == grammar.OK {
		t.Errorf("--keep without text must be refused, got: %s", keepAlone.Get("output"))
	}
}

func TestDocTakeRefusalNamesWriterSinceAndCommand(t *testing.T) {
	blocks := []takeBlock{{id: 901, version: 1, content: "## Costs", progress: "writing", writer: "peer@host", since: "2026-12-03T11:00:00Z", announced: true}}
	service, _ := takeService(t, &blocks, func(rec recordedHTTP) *http.Response {
		if rec.Method == "POST" && rec.Path == "/api/v3/threads/42/blocks/901/take" {
			return jsonResp(409, json.RawMessage(`{"error":"panel_taken","why":"This panel is being written by peer@host since 2026-12-03T11:00:00Z.","what_to_do":"Work on another panel, or send the same call with confirm=true to take it from them.","details":{"writer":"peer@host","writing_since":"2026-12-03T11:00:00Z"}}`))
		}
		return nil
	})

	resp := runCLI(t, service, []string{"doc", "take", "42", "9.1"}, nil)
	if code, _ := pyjson.Int(resp.Get("code")); code != grammar.REFUSAL {
		t.Fatalf("expected a refusal, got: %s", resp.Get("output"))
	}
	out := s(resp.Get("output"))
	if !strings.Contains(out, "panel_taken") || !strings.Contains(out, "peer@host is writing this panel since") {
		t.Errorf("the refusal must say who and since when, got:\n%s", out)
	}
	if !strings.Contains(out, "odea doc take 42 9.1 --confirm") {
		t.Errorf("the refusal must give the exact command to take over, got:\n%s", out)
	}
}

func TestDocReadShowsPanelProgressOnlyWhenAPanelIsPending(t *testing.T) {
	since := time.Now().UTC().Add(-8*time.Minute - 30*time.Second).Format(time.RFC3339)
	blocks := []takeBlock{
		{id: 901, version: 1, content: "## Done", progress: "written"},
		{id: 902, version: 1, content: "## Costs", progress: "to_write", announced: true},
		{id: 903, version: 1, content: "## Options", progress: "writing", writer: "peer@host", since: since, announced: true},
	}
	service, _ := takeService(t, &blocks, func(rec recordedHTTP) *http.Response { return nil })

	out := changedOutput(t, service, []string{"doc", "42", "9"})
	if !strings.Contains(out, "── 9.2 · v1 · to write") {
		t.Errorf("expected the panel to write, got:\n%s", out)
	}
	if !strings.Contains(out, "── 9.3 · v1 · being written by peer@host for 8 min") {
		t.Errorf("expected the panel being written with its writer and minutes, got:\n%s", out)
	}
	if !strings.Contains(out, "1 of 3 panels written") {
		t.Errorf("expected the count of written panels, got:\n%s", out)
	}

	blocks = []takeBlock{{id: 901, version: 1, content: "## Done", progress: "written"}}
	plain := changedOutput(t, service, []string{"doc", "42", "9"})
	if strings.Contains(plain, "panels written") || strings.Contains(plain, "to write") || strings.Contains(plain, "being written") {
		t.Errorf("a document without announced or taken panels must print no progress, got:\n%s", plain)
	}
}

func TestDocToWriteNeedsATitleAndNothingElse(t *testing.T) {
	blocks := []takeBlock{{id: 901, version: 1, content: "## Costs"}}
	service, _ := takeService(t, &blocks, func(rec recordedHTTP) *http.Response { return nil })

	cases := map[string][]string{
		"no title":  {"doc", "add", "42", "9", "--to-write"},
		"with file": {"doc", "add", "42", "9", "--title", "Costs", "--file", "a.png", "--to-write"},
	}
	for name, argv := range cases {
		resp := runCLI(t, service, argv, nil)
		if code, _ := pyjson.Int(resp.Get("code")); code == grammar.OK {
			t.Errorf("%s: --to-write must be refused, got: %s", name, resp.Get("output"))
		}
	}
	text := "body"
	resp := runCLI(t, service, []string{"doc", "add", "42", "9", "--title", "Costs", "--to-write"}, &text)
	if code, _ := pyjson.Int(resp.Get("code")); code == grammar.OK {
		t.Errorf("--to-write with text must be refused, got: %s", resp.Get("output"))
	}
	release := runCLI(t, service, []string{"doc", "release", "42", "9.1", "--confirm"}, nil)
	if code, _ := pyjson.Int(release.Get("code")); code == grammar.OK {
		t.Errorf("release with --confirm must be refused, got: %s", release.Get("output"))
	}
}
