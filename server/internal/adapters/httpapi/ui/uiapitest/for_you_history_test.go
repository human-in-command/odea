package uiapitest

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"testing"
	"time"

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

func TestForYouHistoryUnifiedNonQuestionEntriesPG17(t *testing.T) {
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

	sidWork, _, aWork := h.DeclareSession(t, "unified-work")
	sidPerso, codePerso, aPerso := h.DeclareSession(t, "unified-perso")
	repoWork := insert(`INSERT INTO repositories (owner_user_id, canonical_key, display_name)
		VALUES ($1, 'forge.test/unified-work', 'unified-work') RETURNING id`, h.OwnerUserID)
	repoPerso := insert(`INSERT INTO repositories (owner_user_id, canonical_key, display_name)
		VALUES ($1, 'forge.test/unified-perso', 'unified-perso') RETURNING id`, h.OwnerUserID)
	spaceWork := insert(`INSERT INTO spaces (owner_user_id, key, label, is_default) VALUES ($1, 'work', 'Work', FALSE)
		ON CONFLICT (owner_user_id, key) DO UPDATE SET key = EXCLUDED.key RETURNING id`, h.OwnerUserID)
	spacePerso := insert(`INSERT INTO spaces (owner_user_id, key, label, is_default) VALUES ($1, 'personal', 'Personal', FALSE)
		ON CONFLICT (owner_user_id, key) DO UPDATE SET key = EXCLUDED.key RETURNING id`, h.OwnerUserID)
	exec(`INSERT INTO repository_spaces (repository_id, space_id) VALUES ($1, $2), ($3, $4)`,
		repoWork, spaceWork, repoPerso, spacePerso)
	exec(`UPDATE sessions SET repository_id = $2 WHERE id = $1`, sidWork, repoWork)
	exec(`UPDATE sessions SET repository_id = $2 WHERE id = $1`, sidPerso, repoPerso)

	workThread := h.OpenThread(t, "Unified work", 0)
	persoThread := h.OpenThread(t, "Unified perso", 0)
	exec(`INSERT INTO thread_participants (thread_id, agent_id, session_id, role) VALUES ($1, $2, $3, 'member'), ($4, $5, $6, 'member')`,
		workThread, aWork, sidWork, persoThread, aPerso, sidPerso)
	teammate := insert(`INSERT INTO users (login, display_name, email) VALUES ('teammate-u', 'Teammate', 'teammate@example.test') RETURNING id`)
	teamID := insert(`INSERT INTO teams (organization_id, name, created_at)
		SELECT organization_id, 'Unified Team', $2 FROM memberships WHERE user_id = $1 LIMIT 1 RETURNING id`, h.OwnerUserID, now)
	exec(`INSERT INTO team_members (team_id, user_id) VALUES ($1, $2), ($1, $3)`, teamID, h.OwnerUserID, teammate)

	deckID := insert(`INSERT INTO decks (thread_id, title, nature, audience, owner_agent, created_session, state, round, answered_round, ready_at, reviewed_at, created_at)
		VALUES ($1, 'Architecture deck', 'decide', 'human', $2, $3, 'reviewed', 1, 1, $4, $5, $4) RETURNING id`,
		workThread, aWork, sidWork, now.Add(-10*time.Minute), now.Add(-1*time.Minute))
	exec(`INSERT INTO blocks (deck_id, thread_id, position, type, content, status, version, created_by, owner_agent, updated_by)
		VALUES ($1, $2, 1, 'text', 'Decision panel', 'kept', 1, $3, $3, $3)`, deckID, workThread, aWork)
	exec(`INSERT INTO deck_reads (user_id, deck_id, seen_at, opened_at, filed_at, filed_comment)
		VALUES ($1, $2, $3, $3, $3, 'decided')`, h.OwnerUserID, deckID, now.Add(-1*time.Minute))

	exec(`UPDATE threads SET state = 'closed', closed_at = $2 WHERE id = $1`, persoThread, now.Add(-15*time.Minute))
	insert(`INSERT INTO decks (thread_id, title, nature, audience, owner_agent, created_session, state, round, ready_at, reviewed_at, created_at)
		VALUES ($1, 'Perso closed reviewed', 'read', 'human', $2, $3, 'reviewed', 1, $4, $5, $4) RETURNING id`,
		persoThread, aPerso, sidPerso, now.Add(-20*time.Minute), now.Add(-12*time.Minute))

	exec(`INSERT INTO permission_requests (request_id, machine_id, session_id, kind, tool, state, decision, reason, decided_by, since, expires_on, decided_at, created_at, updated_at)
		VALUES ('perm-w', $1, $2, 'tool', 'Bash', 'allowed', 'allow', NULL, 'owner', $4, $5, $6, $4, $6),
		       ('perm-p', $1, $3, 'tool', 'Edit', 'denied', 'deny', 'risky', 'owner', $4, $5, $7, $4, $7)`,
		h.MachineID, sidWork, sidPerso, now.Add(-10*time.Minute), now.Add(time.Hour),
		now.Add(-2*time.Minute), now.Add(-3*time.Minute))

	instID := insert(`INSERT INTO installations (machine_id, tool) VALUES ($1, 'codex')
		ON CONFLICT (machine_id, tool) DO UPDATE SET tool = EXCLUDED.tool RETURNING id`, h.MachineID)
	exec(`INSERT INTO actions (type, target_installation_id, requester_kind, requester_handle, depth, state, parameters, requested_at, finished_at)
		VALUES ('odea/host.consent.give', $1, 'operator', 'owner@odea', 1, 'done', '{"tool":"codex"}', $2, $3)`,
		instID, now.Add(-10*time.Minute), now.Add(-4*time.Minute))

	joinID := insert(`INSERT INTO entry_requests (thread_id, agent_id, session_id, reason, created_at)
		VALUES ($1, $2, $3, 'need context', $4) RETURNING id`,
		workThread, aWork, sidWork, now.Add(-10*time.Minute))
	exec(`UPDATE entry_requests SET state = 'rejected', resolved_at = $2, decided_by = $3, decision_note = 'later' WHERE id = $1`,
		joinID, now.Add(-5*time.Minute), teammate)

	exec(`UPDATE enrollments SET state = 'pending' WHERE owner_user_id = $1`, h.OwnerUserID)
	exec(`INSERT INTO enrollments (owner_user_id, device_code_hash, user_code, machine_name, kind, state, requested_at, expires_at, interval_seconds, decided_at, decided_by)
		VALUES ($1, 'devhash-1', '123456', 'workstation', 'machine', 'approved', $2, $3, 5, $4, 'owner')`,
		h.OwnerUserID, now.Add(-10*time.Minute), now.Add(time.Hour), now.Add(-6*time.Minute))

	exec(`INSERT INTO pending_agent_invites (thread_id, team_id, target_agent_id, target_session_id, owner_user_id, requester_handle, reason, state, created_at, decided_at, decided_by)
		VALUES ($1, $2, $3, $4, $5, 'peer@box', 'help needed', 'approved_thread', $6, $7, $5)`,
		workThread, teamID, aWork, sidWork, h.OwnerUserID, now.Add(-10*time.Minute), now.Add(-7*time.Minute))

	exec(`INSERT INTO gateway_proposals (thread_id, name, duration_h, include_history, requester_handle, state, reason, action, permissions, created_at, decided_at, decided_by)
		VALUES ($1, 'guest-gw', 24, TRUE, 'agent@box', 'approved', 'share status', 'create', 'read_only', $2, $3, $4)`,
		workThread, now.Add(-10*time.Minute), now.Add(-8*time.Minute), h.OwnerUserID)

	exec(`INSERT INTO repository_alerts (owner_user_id, repository_id, kind, base_version, new_version, actor_label, reason, created_at, resolved_at, resolved_by, resolution)
		VALUES ($1, $2, 'human_version_modified', 1, 2, 'agent@box', 'updated readme', $3, $4, 'owner', 'kept')`,
		h.OwnerUserID, repoWork, now.Add(-10*time.Minute), now.Add(-9*time.Minute))

	otherUser := insert(`INSERT INTO users (login, display_name, email) VALUES ('other-u', 'Other U', 'other-u@example.test') RETURNING id`)
	otherMach := insert(`INSERT INTO machines (name, owner_user_id, kind) VALUES ('other-m', $1, 'machine') RETURNING id`, otherUser)
	otherAgent := insert(`INSERT INTO agents (machine_id, agent_type, name, repo) VALUES ($1, 'claude-code', 'oa', 'r') RETURNING id`, otherMach)
	otherSess := insert(`INSERT INTO sessions (agent_id, code, adapter, wake_mode) VALUES ($1, 'other', 'claude-code', 'push') RETURNING id`, otherAgent)
	exec(`INSERT INTO permission_requests (request_id, machine_id, session_id, kind, tool, state, since, expires_on, decided_at)
		VALUES ('perm-foreign', $1, $2, 'tool', 'Bash', 'allowed', $3, $4, $3)`,
		otherMach, otherSess, now, now.Add(time.Hour))

	type entry struct {
		Kind        string `json:"kind"`
		ID          int64  `json:"id"`
		Outcome     string `json:"outcome"`
		Title       string `json:"title"`
		DecidedBy   string `json:"decided_by"`
		DecidedByMe bool   `json:"decided_by_me"`
	}
	type payload struct {
		Entries []entry `json:"entries"`
	}
	readEntries := func(query string) []entry {
		t.Helper()
		resp, raw := testhttp.RtJSON(t, h.Srv, http.MethodGet, "/api/v3/ui/for-you/history?"+query, nil, h.OpHeaders)
		testhttp.MustStatus(t, resp, raw, http.StatusOK)
		var out payload
		if err := json.Unmarshal(raw, &out); err != nil {
			t.Fatalf("decode %q: %v", query, err)
		}
		return out.Entries
	}

	all := readEntries("")
	wantKinds := []string{"deck", "permission", "permission", "launch_consent", "join_request", "enrollment", "agent_invite", "gateway_proposal", "project_alert", "deck"}
	gotKinds := make([]string, len(all))
	for i, e := range all {
		gotKinds[i] = e.Kind
	}
	if !slices.Equal(gotKinds, wantKinds) {
		t.Fatalf("all entries kinds = %v, want %v", gotKinds, wantKinds)
	}
	if all[0].Outcome != "answered" || !all[0].DecidedByMe || all[1].Outcome != "approved" || all[2].Outcome != "denied" || all[4].Outcome != "denied" || all[4].DecidedByMe || all[4].DecidedBy != "Teammate" || all[8].Outcome != "kept" || all[9].Outcome != "seen" {
		t.Fatalf("unexpected outcomes/deciders: %+v", all)
	}

	work := readEntries("context=work")
	workKinds := make([]string, len(work))
	for i, e := range work {
		workKinds[i] = e.Kind
	}
	wantWork := []string{"deck", "permission", "launch_consent", "join_request", "enrollment", "agent_invite", "gateway_proposal", "project_alert"}
	if !slices.Equal(workKinds, wantWork) {
		t.Fatalf("work entries kinds = %v, want %v", workKinds, wantWork)
	}

	retryThread := h.OpenThread(t, "Retry join", 0)
	exec(`UPDATE threads SET access = 'invitation' WHERE id = $1`, retryThread)
	resp, raw := testhttp.RtJSON(t, h.Srv, http.MethodPost, fmt.Sprintf("/api/v3/threads/%d/join-requests", retryThread),
		map[string]any{"reason": "first attempt"}, h.SessionHeaders(codePerso))
	testhttp.MustStatus(t, resp, raw, http.StatusCreated)
	var jr struct {
		ID int64 `json:"id"`
	}
	if err := json.Unmarshal(raw, &jr); err != nil || jr.ID <= 0 {
		t.Fatalf("decode join request: %v (%s)", err, raw)
	}
	resp, raw = testhttp.RtJSON(t, h.Srv, http.MethodPost, fmt.Sprintf("/api/v3/ui/join-requests/%d/reject", jr.ID),
		map[string]any{"reason": "try again later"}, h.OpHeaders)
	testhttp.MustStatus(t, resp, raw, http.StatusOK)
	resp, raw = testhttp.RtJSON(t, h.Srv, http.MethodPost, fmt.Sprintf("/api/v3/threads/%d/join-requests", retryThread),
		map[string]any{"reason": "second attempt"}, h.SessionHeaders(codePerso))
	testhttp.MustStatus(t, resp, raw, http.StatusCreated)
	var jr2 struct {
		ID int64 `json:"id"`
	}
	if err := json.Unmarshal(raw, &jr2); err != nil || jr2.ID <= 0 {
		t.Fatalf("decode retry join request: %v (%s)", err, raw)
	}
	var persoHandle string
	if err := h.Pool.QueryRow(ctx, `
		SELECT a.name || '@' || m.name || '#' || s.code
		FROM sessions s JOIN agents a ON a.id = s.agent_id JOIN machines m ON m.id = a.machine_id
		WHERE s.id = $1`, sidPerso).Scan(&persoHandle); err != nil {
		t.Fatalf("perso handle: %v", err)
	}
	resp, raw = testhttp.RtJSON(t, h.Srv, http.MethodPost, fmt.Sprintf("/api/v3/ui/threads/%d/participants", retryThread),
		map[string]any{"participant": persoHandle, "history": true, "reason": "human admit"}, h.OpHeaders)
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusCreated {
		t.Fatalf("human admit status=%d raw=%s", resp.StatusCode, string(raw))
	}

	nullJoinThread := h.OpenThread(t, "Null join", 0)
	sidNullJoin, _, agentNullJoin := h.DeclareSession(t, "null-join")
	nullJoinID := insert(`INSERT INTO entry_requests (thread_id, agent_id, session_id, reason, created_at)
		VALUES ($1, $2, $3, 'auto admit', $4) RETURNING id`, nullJoinThread, agentNullJoin, sidNullJoin, now)
	exec(`INSERT INTO thread_participants (thread_id, agent_id, session_id, role) VALUES ($1, $2, $3, 'member')`,
		nullJoinThread, agentNullJoin, sidNullJoin)

	closeThread := h.OpenThread(t, "Close join", 0)
	exec(`UPDATE threads SET access = 'invitation' WHERE id = $1`, closeThread)
	sidClose, codeClose, _ := h.DeclareSession(t, "closable-jr")
	resp, raw = testhttp.RtJSON(t, h.Srv, http.MethodPost, fmt.Sprintf("/api/v3/threads/%d/join-requests", closeThread),
		map[string]any{"reason": "before close"}, h.SessionHeaders(codeClose))
	testhttp.MustStatus(t, resp, raw, http.StatusCreated)
	var jrClose struct {
		ID int64 `json:"id"`
	}
	if err := json.Unmarshal(raw, &jrClose); err != nil || jrClose.ID <= 0 {
		t.Fatalf("decode close join request: %v (%s)", err, raw)
	}
	resp, raw = testhttp.RtJSON(t, h.Srv, http.MethodDelete, fmt.Sprintf("/api/v3/sessions/%d", sidClose),
		map[string]any{}, h.MachHeaders)
	testhttp.MustStatus(t, resp, raw, http.StatusOK)

	cancelledInviteID := insert(`INSERT INTO pending_agent_invites (thread_id, team_id, target_agent_id, target_session_id, owner_user_id, requester_handle, reason, state, created_at, decided_at)
		VALUES ($1, $2, $3, $4, $5, 'peer@box', 'no longer needed', 'cancelled', $6, $7) RETURNING id`,
		persoThread, teamID, aPerso, sidPerso, h.OwnerUserID, now.Add(-11*time.Minute), now.Add(-10*time.Minute))

	afterEntries := readEntries("limit=50")
	findEntry := func(kind string, id int64) entry {
		t.Helper()
		for _, e := range afterEntries {
			if e.Kind == kind && e.ID == id {
				return e
			}
		}
		t.Fatalf("missing history entry (%s, %d) in %+v", kind, id, afterEntries)
		return entry{}
	}
	if got := findEntry("join_request", jr2.ID); got.Outcome != "approved" || !got.DecidedByMe {
		t.Fatalf("human-admitted join = %+v, want outcome=approved decided_by_me=true", got)
	}
	if got := findEntry("join_request", nullJoinID); got.Outcome != "approved" || got.DecidedByMe || got.DecidedBy != "" {
		t.Fatalf("null-decider join = %+v, want outcome=approved decided_by_me=false decided_by=''", got)
	}
	if got := findEntry("join_request", jrClose.ID); got.Outcome != "expired" || got.DecidedByMe || got.DecidedBy != "" {
		t.Fatalf("closed-session join = %+v, want outcome=expired decided_by_me=false decided_by=''", got)
	}
	if got := findEntry("agent_invite", cancelledInviteID); got.Outcome != "withdrawn" || got.DecidedByMe || got.DecidedBy != "" {
		t.Fatalf("cancelled invite = %+v, want outcome=withdrawn decided_by_me=false decided_by=''", got)
	}
}
