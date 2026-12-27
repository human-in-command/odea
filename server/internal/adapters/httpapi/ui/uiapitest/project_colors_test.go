package uiapitest

import (
	"encoding/json"
	"net/http"
	"testing"

	"odea/server/internal/testhttp"
	"odea/server/internal/testserver"
)

func TestProjectColorCatalogThroughScreenAuth(t *testing.T) {
	harness := testserver.SetupW3Harness(t)

	resp, raw := testhttp.RtJSON(t, harness.Srv, http.MethodPost, "/api/v3/ui/projects", map[string]any{"display_name": "Client Site"}, harness.OpHeaders)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create project: status=%d body=%s", resp.StatusCode, raw)
	}

	resp, raw = testhttp.RtJSON(t, harness.Srv, http.MethodGet, "/api/v3/ui/projects/colors", nil, harness.OpHeaders)
	testhttp.MustStatus(t, resp, raw, http.StatusOK)
	var catalog struct {
		Items []struct {
			ColorKey    string `json:"color_key"`
			DisplayName string `json:"display_name"`
		} `json:"items"`
	}
	if err := json.Unmarshal(raw, &catalog); err != nil {
		t.Fatalf("decode project-colors: %v", err)
	}
	found := false
	for _, item := range catalog.Items {
		if item.DisplayName == "Client Site" && item.ColorKey != "" {
			found = true
		}
	}
	if !found {
		t.Fatalf("project-colors = %s, want the screen owner's project with a colour key", raw)
	}

	resp, raw = testhttp.RtJSON(t, harness.Srv, http.MethodGet, "/api/v3/ui/projects/colors", nil, nil)
	if resp.StatusCode == http.StatusOK {
		t.Fatalf("project-colors without a session: status=200 body=%s, want a refusal", raw)
	}
}
