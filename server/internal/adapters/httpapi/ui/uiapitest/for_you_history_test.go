package uiapitest

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"testing"

	"odea/server/internal/domain"
	"odea/server/internal/testhttp"
	"odea/server/internal/testserver"
)

// TestForYouHistorySpaceFilterAndVisibilityPG17 reads GET /api/v3/ui/for-you/history:
// only the caller's questions, under the space filter of For You, whatever became of
// them, and the same rules for a page asked around one question.
func TestForYouHistorySpaceFilterAndVisibilityPG17(t *testing.T) {
	h := testserver.SetupW3Harness(t)
	ctx := context.Background()
	now := h.Clk.Now()

	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := h.Pool.Exec(ctx, q, args...); err != nil {
			t.Fatalf("exec %q: %v", q, err)
		}
	}
	insert := func(q string, args ...any) int64 {
		t.Helper()
		var id int64
		if err := h.Pool.QueryRow(ctx, q, args...).Scan(&id); err != nil {
			t.Fatalf("insert %q: %v", q, err)
		}
		return id
	}
	sessionIn := func(name, space string) (int64, int64) {
		t.Helper()
		sid, _, agent := h.DeclareSession(t, name)
		repo := insert(`INSERT INTO repositories (owner_user_id, canonical_key, display_name)
			VALUES ($1, $2, $3) RETURNING id`, h.OwnerUserID, "forge.test/"+name, name)
		spaceID := insert(`INSERT INTO spaces (owner_user_id, key, label, is_default) VALUES ($1, $2, $2, FALSE)
			ON CONFLICT (owner_user_id, key) DO UPDATE SET key = EXCLUDED.key RETURNING id`, h.OwnerUserID, space)
		exec(`INSERT INTO repository_spaces (repository_id, space_id) VALUES ($1, $2)`, repo, spaceID)
		exec(`UPDATE sessions SET repository_id = $2 WHERE id = $1`, sid, repo)
		return sid, agent
	}
	sWork, aWork := sessionIn("history-work", "work")
	sPerso, aPerso := sessionIn("history-perso", "personal")

	exec(`UPDATE agents SET repo = 'history-work' WHERE id = $1`, aWork)
	exec(`INSERT INTO repo_colors (owner_user_id, repo, slot, color)
		VALUES ($1, 'history-work', 5, '#336699')`, h.OwnerUserID)

	workThread := h.OpenThread(t, "Work questions", 0)
	persoThread := h.OpenThread(t, "Personal questions", 0)
	human := insert(`INSERT INTO agents (name, machine_id, agent_type, repo, user_id)
		VALUES ('history-human', $1, 'human', 'aucun', $2) RETURNING id`, h.MachineID, h.OwnerUserID)

	ask := func(thread, agent, session, owner, recipient int64, content string) int64 {
		t.Helper()
		id := insert(`INSERT INTO messages (thread_id, owner_user_id, kind, author_agent, author_session, content)
			VALUES ($1, $2, 'request', $3, $4, $5) RETURNING id`, thread, owner, agent, session, content)
		exec(`INSERT INTO request_statuses (message_id, agent_id) VALUES ($1, $2)`, id, recipient)
		return id
	}
	corrected := ask(workThread, aWork, sWork, h.OwnerUserID, human, "corrected")
	perso := ask(persoThread, aPerso, sPerso, h.OwnerUserID, human, "personal")
	withdrawn := ask(workThread, aWork, sWork, h.OwnerUserID, human, "withdrawn")
	deleted := ask(workThread, aWork, sWork, h.OwnerUserID, human, "deleted")
	waiting := ask(workThread, aWork, sWork, h.OwnerUserID, human, "waiting")

	exec(`UPDATE messages SET answer_options = '[1]', answered_at = $2, answered_by = $3 WHERE id = $1`, corrected, now, human)
	exec(`UPDATE request_statuses SET done_at = $2, result = 'ok' WHERE message_id = $1`, corrected, now)
	exec(`INSERT INTO auto_answers (message_id, status, option, planned_at, sent_at, corrected_at)
		VALUES ($1, 'corrected', 1, $2, $2, $2)`, corrected, now)
	exec(`INSERT INTO messages (thread_id, owner_user_id, kind, author_agent, content, reply_to, event)
		VALUES ($1, $2, 'message', $3, $4, $5, 'answer_corrected')`,
		workThread, h.OwnerUserID, human, domain.AutoAnswerCorrectionText(corrected, "B", "A"), corrected)
	exec(`UPDATE messages SET withdrawn_at = $2, withdrawn_by = $3, withdrawn_reason = 'not needed' WHERE id = $1`, withdrawn, now, human)
	exec(`UPDATE messages SET deleted_at = $2, deleted_reason = 'test' WHERE id = $1`, deleted, now)

	// Another person's question, in their own thread.
	other := insert(`INSERT INTO users (login, display_name, email) VALUES ('other', 'Other', 'other@example.test') RETURNING id`)
	otherHuman := insert(`INSERT INTO agents (name, machine_id, agent_type, repo, user_id)
		VALUES ('other-human', $1, 'human', 'aucun', $2) RETURNING id`, h.MachineID, other)
	otherThread := insert(`INSERT INTO threads (subject, created_by, scope, owner_user_id)
		VALUES ('Theirs', $1, 'personal', $2) RETURNING id`, otherHuman, other)
	foreign := ask(otherThread, aWork, sWork, other, otherHuman, "theirs")
	// Asked to the caller, in a thread they may not see.
	hidden := ask(otherThread, aWork, sWork, other, human, "hidden thread")

	type page struct {
		Items []struct {
			RequestID int64    `json:"request_id"`
			Waiting   bool     `json:"waiting"`
			Spaces    []string `json:"spaces"`
			ColorSlot *int     `json:"color_slot"`
			ColorHex  string   `json:"color_hex"`
			Auto      *struct {
				Correction string `json:"correction"`
			} `json:"auto"`
		} `json:"items"`
		NextCursor     *string `json:"next_cursor"`
		PreviousCursor *string `json:"previous_cursor"`
	}
	read := func(query string, status int) (page, []int64) {
		t.Helper()
		resp, raw := testhttp.RtJSON(t, h.Srv, http.MethodGet, "/api/v3/ui/for-you/history?"+query, nil, h.OpHeaders)
		testhttp.MustStatus(t, resp, raw, status)
		var out page
		var ids []int64
		if status == http.StatusOK {
			if err := json.Unmarshal(raw, &out); err != nil {
				t.Fatalf("decode %q: %v", query, err)
			}
			for _, item := range out.Items {
				ids = append(ids, item.RequestID)
			}
		}
		return out, ids
	}

	all, ids := read("", http.StatusOK)
	if want := []int64{waiting, withdrawn, perso, corrected}; !slices.Equal(ids, want) {
		t.Fatalf("history = %v, want %v", ids, want)
	}
	if !all.Items[0].Waiting || all.Items[1].Waiting || all.Items[3].Waiting {
		t.Errorf("waiting flags = %+v", all.Items)
	}
	if auto := all.Items[3].Auto; auto == nil || auto.Correction != "A" {
		t.Errorf("correction = %+v, want A", auto)
	}

	if first := all.Items[0]; first.ColorSlot == nil || *first.ColorSlot != 5 || first.ColorHex != "#336699" {
		t.Errorf("history colour = %v %q, want the recorded one", first.ColorSlot, first.ColorHex)
	}
	resp, raw := testhttp.RtJSON(t, h.Srv, http.MethodGet, "/api/v3/ui/for-you", nil, h.OpHeaders)
	testhttp.MustStatus(t, resp, raw, http.StatusOK)
	type question struct {
		RequestID int64  `json:"request_id"`
		ColorSlot *int   `json:"color_slot"`
		ColorHex  string `json:"color_hex"`
	}
	var forYou struct {
		Questions []question `json:"questions"`
	}
	if err := json.Unmarshal(raw, &forYou); err != nil {
		t.Fatalf("decode for-you: %v", err)
	}
	i := slices.IndexFunc(forYou.Questions, func(q question) bool { return q.RequestID == waiting })
	if i < 0 {
		t.Fatalf("waiting question absent from For You: %s", raw)
	}
	if q := forYou.Questions[i]; q.ColorSlot == nil || *q.ColorSlot != 5 || q.ColorHex != "#336699" {
		t.Errorf("For You colour = %v %q, want the recorded one", q.ColorSlot, q.ColorHex)
	}

	work, ids := read("context=work&limit=2", http.StatusOK)
	if want := []int64{waiting, withdrawn}; !slices.Equal(ids, want) || work.NextCursor == nil {
		t.Fatalf("work page = %v (next %v), want %v and a cursor", ids, work.NextCursor, want)
	}
	if _, ids = read("context=work&limit=2&after="+*work.NextCursor, http.StatusOK); !slices.Equal(ids, []int64{corrected}) {
		t.Errorf("next work page = %v, want [%d]", ids, corrected)
	}
	if _, ids = read(fmt.Sprintf("context=work&before=%d", corrected), http.StatusOK); !slices.Equal(ids, []int64{waiting, withdrawn}) {
		t.Errorf("newer work page = %v", ids)
	}

	if _, ids = read(fmt.Sprintf("around=%d&limit=3", perso), http.StatusOK); !slices.Equal(ids, []int64{withdrawn, perso, corrected}) {
		t.Errorf("around %d = %v", perso, ids)
	}
	// Visible, but outside the chosen space: as if it did not exist.
	read(fmt.Sprintf("context=work&around=%d", perso), http.StatusNotFound)
	read(fmt.Sprintf("around=%d", deleted), http.StatusNotFound)
	read(fmt.Sprintf("around=%d", foreign), http.StatusNotFound)
	read(fmt.Sprintf("around=%d", hidden), http.StatusNotFound)
	read(fmt.Sprintf("after=%d&before=%d", waiting, perso), http.StatusBadRequest)
}
