package operations

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"odea/connector/internal/grammar"
	"odea/connector/internal/pyjson"
)

type changedFixture struct {
	id       int
	version  int
	content  string
	archived bool
}

func changedDeckJSON(blocks []changedFixture) string {
	parts := make([]string, 0, len(blocks))
	for index, block := range blocks {
		parts = append(parts, fmt.Sprintf(`{"id":%d,"position":%d,"version":%d,"type":"text","content":%s,"archived":%t,"owner":{"handle":"agent@host"},"modified_by":{"handle":"peer@host"},"modified_at":"2026-12-03T11:04:00Z"}`,
			block.id, index+1, block.version, jsonOf(block.content), block.archived))
	}
	return fmt.Sprintf(`{"id":9,"title":"Spec","state":"draft","nature":"read","round":1,"block_count":%d,"owner":{"handle":"agent@host"},"blocks":[%s]}`,
		len(blocks), strings.Join(parts, ","))
}

func changedService(t *testing.T, blocks *[]changedFixture) *Service {
	t.Helper()
	service, _ := mockService(t, func(rec recordedHTTP, _ *http.Request) *http.Response {
		if rec.Method == "GET" && rec.Path == "/api/v3/threads/42/decks/9" {
			return jsonResp(200, json.RawMessage(changedDeckJSON(*blocks)))
		}
		t.Errorf("unexpected HTTP call: %s %s", rec.Method, rec.Path)
		return jsonResp(404, json.RawMessage(`{"error":"not_found"}`))
	})
	return service
}

func changedOutput(t *testing.T, service *Service, argv []string) string {
	t.Helper()
	resp := runCLI(t, service, argv, nil)
	if code, _ := pyjson.Int(resp.Get("code")); code != grammar.OK {
		t.Fatalf("%v failed: %s", argv, resp.Get("output"))
	}
	return s(resp.Get("output"))
}

func TestDocReadChangedNeverReadGivesWholeDocument(t *testing.T) {
	blocks := []changedFixture{{901, 1, "one", false}, {902, 1, "two", false}, {903, 1, "three", false}}
	service := changedService(t, &blocks)

	first := changedOutput(t, service, []string{"doc", "42", "9", "--changed"})
	if !strings.Contains(first, "never read by this session") {
		t.Errorf("expected the never-read line, got:\n%s", first)
	}
	for _, label := range []string{"9.1", "9.2", "9.3"} {
		if !strings.Contains(first, label) {
			t.Errorf("expected whole document with %s, got:\n%s", label, first)
		}
	}

	second := changedOutput(t, service, []string{"doc", "42", "9", "--changed"})
	if strings.Contains(second, "── 9.") || !strings.Contains(second, "no change since your last read") || !strings.Contains(second, "3 unchanged panels") {
		t.Errorf("second call should print no panel, got:\n%s", second)
	}
}

func TestDocReadChangedReportsOnlyChangedAddedAndArchivedPanels(t *testing.T) {
	blocks := []changedFixture{{901, 1, "one", false}, {902, 1, "alpha", false}, {903, 1, "beta", false}}
	service := changedService(t, &blocks)

	changedOutput(t, service, []string{"doc", "42", "9"})

	blocks[1] = changedFixture{902, 2, "alpha updated", false}
	out := changedOutput(t, service, []string{"doc", "42", "9", "--changed"})
	if !strings.Contains(out, "── 9.2 · v1 → v2 · changed") {
		t.Errorf("expected panel 9.2 changed from v1 to v2, got:\n%s", out)
	}
	if !strings.Contains(out, "  - alpha") || !strings.Contains(out, "  + alpha updated") {
		t.Errorf("expected the changed lines of 9.2, got:\n%s", out)
	}
	if strings.Contains(out, "9.1") || strings.Contains(out, "9.3") {
		t.Errorf("unchanged panels must not be printed, got:\n%s", out)
	}
	if !strings.Contains(out, "2 unchanged panels") {
		t.Errorf("expected 2 unchanged panels, got:\n%s", out)
	}

	blocks = append(blocks, changedFixture{904, 1, "gamma", false})
	blocks[2] = changedFixture{903, 2, "beta", true}
	out = changedOutput(t, service, []string{"doc", "42", "9", "--changed"})
	if !strings.Contains(out, "── 9.3 · v1 → v2 · changed · archived") {
		t.Errorf("expected panel 9.3 reported as archived, got:\n%s", out)
	}
	if !strings.Contains(out, "── 9.4 · v1 · new") {
		t.Errorf("expected added panel 9.4 reported as new, got:\n%s", out)
	}
	if !strings.Contains(out, "2 unchanged panels") {
		t.Errorf("expected panels 9.1 and 9.2 counted as unchanged, got:\n%s", out)
	}
}

func TestDocReadChangedIsNotHiddenByASinglePanelRead(t *testing.T) {
	blocks := []changedFixture{{901, 1, "one", false}, {902, 1, "two", false}, {903, 1, "three", false}}
	service := changedService(t, &blocks)

	changedOutput(t, service, []string{"doc", "42", "9"})

	blocks[2] = changedFixture{903, 2, "three updated", false}
	changedOutput(t, service, []string{"doc", "42", "9.1"})

	out := changedOutput(t, service, []string{"doc", "42", "9", "--changed"})
	if !strings.Contains(out, "── 9.3 · v1 → v2 · changed") {
		t.Errorf("a change to panel 9.3 must survive a read of panel 9.1, got:\n%s", out)
	}
	if !strings.Contains(out, "2 unchanged panels") {
		t.Errorf("expected 2 unchanged panels, got:\n%s", out)
	}
}

func TestDocReadChangedRefusesPanelTargetAndListing(t *testing.T) {
	blocks := []changedFixture{{901, 1, "one", false}}
	service := changedService(t, &blocks)

	for _, argv := range [][]string{
		{"doc", "42", "9.1", "--changed"},
		{"doc", "42", "--changed"},
	} {
		resp := runCLI(t, service, argv, nil)
		if code, _ := pyjson.Int(resp.Get("code")); code == grammar.OK {
			t.Errorf("%v should be refused, got: %s", argv, resp.Get("output"))
		}
	}
}
