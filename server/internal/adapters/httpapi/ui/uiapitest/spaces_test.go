package uiapitest

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"odea/server/internal/testhttp"
	"odea/server/internal/testserver"
)

func TestSpacesCRUDAndPropagationIntegration(t *testing.T) {
	h := testserver.SetupW3Harness(t)
	ctx := context.Background()

	type spaceDTO struct {
		Key          string `json:"key"`
		Label        string `json:"label"`
		IsDefault    bool   `json:"is_default"`
		ProjectCount int    `json:"project_count"`
	}
	listSpaces := func(headers map[string]string) []spaceDTO {
		t.Helper()
		resp, raw := testhttp.RtJSON(t, h.Srv, http.MethodGet, "/api/v3/ui/spaces", nil, headers)
		testhttp.MustStatus(t, resp, raw, http.StatusOK)
		var out struct {
			Items []spaceDTO `json:"items"`
		}
		if err := json.Unmarshal(raw, &out); err != nil {
			t.Fatalf("decode GET /ui/spaces: %v", err)
		}
		return out.Items
	}

	initial := listSpaces(h.OpHeaders)
	if len(initial) != 1 || initial[0].Key != "default" || !initial[0].IsDefault || initial[0].ProjectCount != 0 {
		t.Fatalf("initial spaces = %+v, want only default space", initial)
	}

	resp, raw := testhttp.RtJSON(t, h.Srv, http.MethodPost, "/api/v3/ui/spaces", map[string]any{"label": "Clients Élite"}, h.OpHeaders)
	testhttp.MustStatus(t, resp, raw, http.StatusCreated)
	var created spaceDTO
	_ = json.Unmarshal(raw, &created)
	if created.Key != "clients-elite" || created.Label != "Clients Élite" || created.IsDefault {
		t.Fatalf("created space = %+v, want key=clients-elite label=Clients Élite", created)
	}

	resp, raw = testhttp.RtJSON(t, h.Srv, http.MethodPost, "/api/v3/ui/spaces", map[string]any{"label": "Clients Elite"}, h.OpHeaders)
	if resp.StatusCode != http.StatusConflict || !strings.Contains(string(raw), `"space_key_taken"`) {
		t.Fatalf("duplicate space key: status=%d body=%s, want 409 space_key_taken", resp.StatusCode, raw)
	}

	for _, badLabel := range []string{"", "All", "12345", "line1\nline2"} {
		resp, raw = testhttp.RtJSON(t, h.Srv, http.MethodPost, "/api/v3/ui/spaces", map[string]any{"label": badLabel}, h.OpHeaders)
		if resp.StatusCode != http.StatusUnprocessableEntity {
			t.Fatalf("bad label %q: status=%d body=%s, want 422", badLabel, resp.StatusCode, raw)
		}
	}

	resp, raw = testhttp.RtJSON(t, h.Srv, http.MethodPost, "/api/v3/ui/spaces", map[string]any{"label": "Alpha Lab"}, h.OpHeaders)
	testhttp.MustStatus(t, resp, raw, http.StatusCreated)

	ordered := listSpaces(h.OpHeaders)
	gotKeys := []string{}
	for _, s := range ordered {
		gotKeys = append(gotKeys, s.Key)
	}
	if !reflect.DeepEqual(gotKeys, []string{"default", "alpha-lab", "clients-elite"}) {
		t.Fatalf("ordered spaces = %v, want [default alpha-lab clients-elite]", gotKeys)
	}

	resp, raw = testhttp.RtJSON(t, h.Srv, http.MethodPatch, "/api/v3/ui/spaces/clients-elite", map[string]any{"label": "Clients Pro"}, h.OpHeaders)
	testhttp.MustStatus(t, resp, raw, http.StatusOK)
	var renamed spaceDTO
	_ = json.Unmarshal(raw, &renamed)
	if renamed.Key != "clients-elite" || renamed.Label != "Clients Pro" {
		t.Fatalf("renamed space = %+v, want key=clients-elite label=Clients Pro", renamed)
	}

	resp, raw = testhttp.RtJSON(t, h.Srv, http.MethodDelete, "/api/v3/ui/spaces/default?confirm=true", nil, h.OpHeaders)
	if resp.StatusCode != http.StatusConflict || !strings.Contains(string(raw), `"space_is_default"`) {
		t.Fatalf("delete default space: status=%d body=%s, want 409 space_is_default", resp.StatusCode, raw)
	}

	createProj := func(name string, spaces []string, allSpaces bool) int64 {
		t.Helper()
		body := map[string]any{"display_name": name}
		if spaces != nil {
			body["spaces"] = spaces
		}
		if allSpaces {
			body["all_spaces"] = true
		}
		resp, raw := testhttp.RtJSON(t, h.Srv, http.MethodPost, "/api/v3/ui/projects", body, h.OpHeaders)
		testhttp.MustStatus(t, resp, raw, http.StatusCreated)
		if allSpaces && !strings.Contains(string(raw), `"spaces":[]`) {
			t.Fatalf("create project with all_spaces=true must keep \"spaces\":[] in JSON, got %s", string(raw))
		}
		var out struct {
			ID        int64    `json:"id"`
			Spaces    []string `json:"spaces"`
			AllSpaces bool     `json:"all_spaces"`
		}
		_ = json.Unmarshal(raw, &out)
		return out.ID
	}

	defaultProj := createProj("Default Project", nil, false)
	orphanProj := createProj("Orphan Client Project", []string{"clients-elite"}, false)
	sharedProj := createProj("Shared Client Lab Project", []string{"clients-elite", "alpha-lab"}, false)
	allProj := createProj("Launcher Everywhere", []string{}, true)

	resp, raw = testhttp.RtJSON(t, h.Srv, http.MethodGet, "/api/v3/ui/projects?context=clients-elite", nil, h.OpHeaders)
	testhttp.MustStatus(t, resp, raw, http.StatusOK)
	var filteredList struct {
		Items []struct {
			ID int64 `json:"id"`
		} `json:"items"`
	}
	_ = json.Unmarshal(raw, &filteredList)
	gotIDs := map[int64]bool{}
	for _, it := range filteredList.Items {
		gotIDs[it.ID] = true
	}
	if !gotIDs[orphanProj] || !gotIDs[sharedProj] || !gotIDs[allProj] || gotIDs[defaultProj] {
		t.Fatalf("GET /ui/projects?context=clients-elite ids=%v, want orphan+shared+all and NOT default", gotIDs)
	}

	resp, raw = testhttp.RtJSON(t, h.Srv, http.MethodGet, "/api/v3/ui/projects?context=no-such-space", nil, h.OpHeaders)
	if resp.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("unknown context space: status=%d body=%s, want 422", resp.StatusCode, raw)
	}

	var otherUserID int64
	if err := h.Pool.QueryRow(ctx, `
		INSERT INTO users (login, display_name, email)
		VALUES ('other-space-owner', 'Other Owner', 'other-space-owner@example.test')
		RETURNING id
	`).Scan(&otherUserID); err != nil {
		t.Fatalf("seed other user: %v", err)
	}
	if _, err := h.Pool.Exec(ctx, `
		INSERT INTO spaces (owner_user_id, key, label, is_default)
		VALUES ($1, 'secret-other', 'Secret Other', FALSE)
	`, otherUserID); err != nil {
		t.Fatalf("seed other user space: %v", err)
	}
	resp, raw = testhttp.RtJSON(t, h.Srv, http.MethodGet, "/api/v3/ui/projects?context=secret-other", nil, h.OpHeaders)
	if resp.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("other user's space in ?context=: status=%d body=%s, want 422", resp.StatusCode, raw)
	}
	resp, raw = testhttp.RtJSON(t, h.Srv, http.MethodPut, fmt.Sprintf("/api/v3/ui/projects/%d/spaces", defaultProj),
		map[string]any{"spaces": []string{"secret-other"}, "all_spaces": false}, h.OpHeaders)
	if resp.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("other user's space in PUT /spaces: status=%d body=%s, want 422", resp.StatusCode, raw)
	}

	resp, raw = testhttp.RtJSON(t, h.Srv, http.MethodDelete, "/api/v3/ui/spaces/clients-elite", nil, h.OpHeaders)
	if resp.StatusCode != http.StatusConflict || !strings.Contains(string(raw), `"space_in_use"`) {
		t.Fatalf("delete in-use space without confirm: status=%d body=%s, want 409 space_in_use", resp.StatusCode, raw)
	}
	if !strings.Contains(string(raw), "Orphan Client Project, Shared Client Lab Project") {
		t.Fatalf("409 space_in_use why does not list sorted projects: %s", raw)
	}

	resp, raw = testhttp.RtJSON(t, h.Srv, http.MethodDelete, "/api/v3/ui/spaces/clients-elite?confirm=true", nil, h.OpHeaders)
	testhttp.MustStatus(t, resp, raw, http.StatusOK)

	getProjSpaces := func(repoID int64) ([]string, bool) {
		t.Helper()
		resp, raw := testhttp.RtJSON(t, h.Srv, http.MethodGet, fmt.Sprintf("/api/v3/ui/projects/%d", repoID), nil, h.OpHeaders)
		testhttp.MustStatus(t, resp, raw, http.StatusOK)
		var out struct {
			Spaces    []string `json:"spaces"`
			AllSpaces bool     `json:"all_spaces"`
		}
		_ = json.Unmarshal(raw, &out)
		return out.Spaces, out.AllSpaces
	}
	if sp, all := getProjSpaces(orphanProj); !reflect.DeepEqual(sp, []string{"default"}) || all {
		t.Fatalf("orphanProj after confirmed delete = (%v, all=%v), want ([default], false)", sp, all)
	}
	if sp, all := getProjSpaces(sharedProj); !reflect.DeepEqual(sp, []string{"alpha-lab"}) || all {
		t.Fatalf("sharedProj after confirmed delete = (%v, all=%v), want ([alpha-lab], false)", sp, all)
	}
	if sp, all := getProjSpaces(allProj); len(sp) != 0 || !all {
		t.Fatalf("allProj after confirmed delete = (%v, all=%v), want ([], true)", sp, all)
	}

	resp, raw = testhttp.RtJSON(t, h.Srv, http.MethodPost, "/api/v3/ui/projects/same",
		map[string]any{"first_repository_id": sharedProj, "second_repository_id": allProj}, h.OpHeaders)
	testhttp.MustStatus(t, resp, raw, http.StatusOK)
	var mergeOut struct {
		Target struct {
			ID        int64    `json:"id"`
			Spaces    []string `json:"spaces"`
			AllSpaces bool     `json:"all_spaces"`
		} `json:"target_repository"`
	}
	if err := json.Unmarshal(raw, &mergeOut); err != nil {
		t.Fatalf("decode merge response: %v", err)
	}
	if !reflect.DeepEqual(mergeOut.Target.Spaces, []string{"alpha-lab"}) || !mergeOut.Target.AllSpaces {
		t.Fatalf("target after merge with allProj = (%v, all=%v), want ([alpha-lab], true)", mergeOut.Target.Spaces, mergeOut.Target.AllSpaces)
	}

	_, sessCode, _ := h.DeclareSession(t, "space-agent")
	resp, raw = testhttp.RtJSON(t, h.Srv, http.MethodPost, "/api/v3/ui/spaces", map[string]any{"label": "Agent Space"}, h.SessionHeaders(sessCode))
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("agent POST /ui/spaces: status=%d body=%s, want 403", resp.StatusCode, raw)
	}
	resp, raw = testhttp.RtJSON(t, h.Srv, http.MethodDelete, "/api/v3/ui/spaces/alpha-lab?confirm=true", nil, h.SessionHeaders(sessCode))
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("agent DELETE /ui/spaces: status=%d body=%s, want 403", resp.StatusCode, raw)
	}
}
