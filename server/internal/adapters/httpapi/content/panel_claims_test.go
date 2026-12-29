package content_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"odea/server/internal/app/shared"
)

type panelEnv struct {
	*wave4aEnv
	base    string
	deckID  int64
	otherID int64
}

const (
	panelAuthor = "new4a"
	panelOther  = "oth4a"
)

func newPanelEnv(t *testing.T) *panelEnv {
	t.Helper()
	env := &panelEnv{wave4aEnv: newWave4aEnv(t)}
	ctx := context.Background()
	if _, err := env.pool.Exec(ctx, `INSERT INTO machine_tokens (machine_id, token_hash, issued_at, issued_via)
		SELECT machine_id, $1, $2, 'bootstrap' FROM agents WHERE id = $3`, shared.SHA256Hex("mtok-panels"), env.now, env.authorID); err != nil {
		t.Fatalf("seed token: %v", err)
	}
	var otherAgent int64
	if err := env.pool.QueryRow(ctx, `INSERT INTO agents (machine_id, agent_type, name, repo, created_at, last_seen_at)
		SELECT machine_id, 'ai', 'helper', 'agora', $1, $1 FROM agents WHERE id = $2 RETURNING id`, env.now, env.authorID).Scan(&otherAgent); err != nil {
		t.Fatalf("seed agent: %v", err)
	}
	if err := env.pool.QueryRow(ctx, `INSERT INTO sessions (agent_id, code, adapter, wake_mode, started_at, last_seen_at)
		VALUES ($1, $2, 'cli', 'poll', $3, $3) RETURNING id`, otherAgent, panelOther, env.now).Scan(&env.otherID); err != nil {
		t.Fatalf("seed session: %v", err)
	}
	if _, err := env.pool.Exec(ctx, `INSERT INTO thread_participants (thread_id, agent_id, session_id, role, joined_at)
		VALUES ($1, $2, $3, 'member', $4)`, env.threadID, otherAgent, env.otherID, env.now); err != nil {
		t.Fatalf("seed participant: %v", err)
	}
	env.deckID = env.seedDeck(t, "Shared", "read", "draft", "human")
	env.base = fmt.Sprintf("/api/v3/threads/%d", env.threadID)
	return env
}

func (env *panelEnv) as(session, method, path string, body any) (int, map[string]any) {
	raw, _ := json.Marshal(body)
	req := httptest.NewRequest(method, env.base+path, bytes.NewReader(raw))
	req.RemoteAddr = "127.0.0.1:1234"
	req.Header.Set("X-Odea-Token", "mtok-panels")
	req.Header.Set("X-Odea-Session", session)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	env.router.ServeHTTP(rec, req)
	var out map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return rec.Code, out
}

func (env *panelEnv) call(t *testing.T, session, method, path string, body any, want int) map[string]any {
	t.Helper()
	code, out := env.as(session, method, path, body)
	if code != want {
		t.Fatalf("%s %s as %s: %d, want %d: %v", method, path, session, code, want, out)
	}
	return out
}

func (env *panelEnv) announce(t *testing.T) int64 {
	t.Helper()
	out := env.call(t, panelAuthor, http.MethodPost, fmt.Sprintf("/decks/%d/blocks", env.deckID),
		map[string]any{"content": "## Costs", "to_write": true}, http.StatusCreated)
	block, _ := out["block"].(map[string]any)
	if block["progress"] != "to_write" || block["announced_at"] == nil || block["writer"] != nil {
		t.Fatalf("announced panel: %v", block)
	}
	return int64(out["id"].(float64))
}

func TestPanelAnnouncedTakenReleasedAndWritten(t *testing.T) {
	env := newPanelEnv(t)
	id := env.announce(t)
	path := fmt.Sprintf("/blocks/%d", id)

	taken := env.call(t, panelAuthor, http.MethodPost, path+"/take", map[string]any{}, http.StatusOK)
	writer, _ := taken["writer"].(map[string]any)
	if taken["progress"] != "writing" || taken["writing_since"] == nil || writer["session_code"] != panelAuthor || writer["session_id"] != nil {
		t.Fatalf("taken panel: %v", taken)
	}
	if taken["version"] != float64(1) {
		t.Errorf("taking changed the version: %v", taken["version"])
	}
	released := env.call(t, panelAuthor, http.MethodPost, path+"/release", map[string]any{}, http.StatusOK)
	if released["progress"] != "to_write" || released["writer"] != nil || released["writing_since"] != nil {
		t.Fatalf("released panel never written: %v", released)
	}

	env.call(t, panelAuthor, http.MethodPost, path+"/take", map[string]any{}, http.StatusOK)
	kept := env.call(t, panelAuthor, http.MethodPatch, path, map[string]any{"version": 1, "content": "## Costs\nFirst", "keep": true}, http.StatusOK)
	if kept["progress"] != "writing" || kept["announced_at"] != nil {
		t.Fatalf("kept after an edit: %v", kept)
	}
	warned := env.call(t, panelOther, http.MethodPatch, path, map[string]any{"version": 2, "content": "## Costs\nOther"}, http.StatusOK)
	warnings, _ := warned["warnings"].([]any)
	if warned["progress"] != "writing" || !hasWarning(warnings, "panel_being_written") {
		t.Fatalf("edit by another session: %v", warned)
	}
	done := env.call(t, panelAuthor, http.MethodPatch, path, map[string]any{"version": 3, "content": "## Costs\nDone"}, http.StatusOK)
	if done["progress"] != "written" || done["writer"] != nil {
		t.Fatalf("edit by the writer releases: %v", done)
	}
}

func hasWarning(warnings []any, code string) bool {
	for _, item := range warnings {
		if m, ok := item.(map[string]any); ok && m["code"] == code {
			return true
		}
	}
	return false
}

func TestPanelTakenIsRefusedUntilConfirmedOrTheWriterIsGone(t *testing.T) {
	env := newPanelEnv(t)
	id := env.announce(t)
	path := fmt.Sprintf("/blocks/%d", id)
	env.call(t, panelAuthor, http.MethodPost, path+"/take", map[string]any{}, http.StatusOK)

	for _, verb := range []string{"/take", "/release"} {
		refused := env.call(t, panelOther, http.MethodPost, path+verb, map[string]any{}, http.StatusConflict)
		if refused["error"] != "panel_taken" {
			t.Fatalf("%s: %v", verb, refused)
		}
	}
	over := env.call(t, panelOther, http.MethodPost, path+"/take", map[string]any{"confirm": true}, http.StatusOK)
	if writer, _ := over["writer"].(map[string]any); writer["session_code"] != panelOther {
		t.Fatalf("taken over: %v", over)
	}

	if _, err := env.pool.Exec(context.Background(), `UPDATE sessions SET ended_at = $1, end_reason = 'detached' WHERE id = $2`, env.now, env.otherID); err != nil {
		t.Fatalf("end session: %v", err)
	}
	read := env.call(t, panelAuthor, http.MethodGet, fmt.Sprintf("/decks/%d", env.deckID), nil, http.StatusOK)
	blocks, _ := read["blocks"].([]any)
	if block, _ := blocks[0].(map[string]any); block["progress"] != "to_write" || block["writer"] != nil {
		t.Fatalf("writer ended: %v", block)
	}
	env.call(t, panelAuthor, http.MethodPost, path+"/take", map[string]any{}, http.StatusOK)

	env.clock.Set(env.now.Add(2 * time.Hour))
	late := env.call(t, panelAuthor, http.MethodGet, fmt.Sprintf("/decks/%d", env.deckID), nil, http.StatusOK)
	blocks, _ = late["blocks"].([]any)
	if block, _ := blocks[0].(map[string]any); block["progress"] != "to_write" {
		t.Fatalf("after two hours: %v", block)
	}
}

func TestPanelKeptWritesRenewTheClaim(t *testing.T) {
	env := newPanelEnv(t)
	id := env.announce(t)
	path := fmt.Sprintf("/blocks/%d", id)
	blocks := fmt.Sprintf("/decks/%d/blocks", env.deckID)
	env.call(t, panelAuthor, http.MethodPost, path+"/take", map[string]any{}, http.StatusOK)

	env.clock.Set(env.now.Add(110 * time.Minute))
	env.call(t, panelAuthor, http.MethodPost, blocks, map[string]any{"content": "More", "panel": id, "keep": true}, http.StatusCreated)
	env.clock.Set(env.now.Add(125 * time.Minute))
	deck := env.call(t, panelAuthor, http.MethodGet, fmt.Sprintf("/decks/%d", env.deckID), nil, http.StatusOK)
	list, _ := deck["blocks"].([]any)
	if block, _ := list[0].(map[string]any); block["progress"] != "writing" {
		t.Fatalf("after a kept content: %v", block)
	}

	env.clock.Set(env.now.Add(220 * time.Minute))
	env.call(t, panelAuthor, http.MethodPatch, path, map[string]any{"version": 1, "content": "## Costs\nFirst", "keep": true}, http.StatusOK)
	env.clock.Set(env.now.Add(235 * time.Minute))
	warned := env.call(t, panelOther, http.MethodPatch, path, map[string]any{"version": 2, "content": "## Costs\nOther"}, http.StatusOK)
	warnings, _ := warned["warnings"].([]any)
	if warned["progress"] != "writing" || !hasWarning(warnings, "panel_being_written") {
		t.Fatalf("edit by another after a kept write: %v", warned)
	}
}

func TestPanelConcurrentTakesGiveOneWriter(t *testing.T) {
	env := newPanelEnv(t)
	path := fmt.Sprintf("/blocks/%d/take", env.announce(t))
	sessions := []string{panelAuthor, panelOther}
	codes := make([]int, len(sessions))
	bodies := make([]map[string]any, len(sessions))
	var wg sync.WaitGroup
	for i, session := range sessions {
		wg.Add(1)
		go func() {
			defer wg.Done()
			codes[i], bodies[i] = env.as(session, http.MethodPost, path, map[string]any{})
		}()
	}
	wg.Wait()
	if codes[0]+codes[1] != http.StatusOK+http.StatusConflict {
		t.Fatalf("concurrent takes: %v %v", codes, bodies)
	}
}

func TestPanelRefusals(t *testing.T) {
	env := newPanelEnv(t)
	blocks := fmt.Sprintf("/decks/%d/blocks", env.deckID)
	for _, body := range []map[string]any{
		{"content": "## Costs\nWith text", "to_write": true},
		{"content": "Costs", "to_write": true},
	} {
		env.call(t, panelAuthor, http.MethodPost, blocks, body, http.StatusUnprocessableEntity)
	}
	opening := env.announce(t)
	content := env.call(t, panelAuthor, http.MethodPost, blocks, map[string]any{"content": "More", "panel": opening}, http.StatusCreated)
	if block, _ := content["block"].(map[string]any); block["progress"] != nil {
		t.Errorf("a content has no progress of its own: %v", block)
	}
	env.call(t, panelAuthor, http.MethodPost, fmt.Sprintf("/blocks/%d/take", int64(content["id"].(float64))), map[string]any{}, http.StatusUnprocessableEntity)
	code, out := env.do(t, http.MethodPost, fmt.Sprintf("%s/blocks/%d/take", env.base, opening), map[string]any{})
	if code != http.StatusForbidden || out["error"] != "sessions_only" {
		t.Errorf("a human takes a panel: %d %v", code, out)
	}
}
