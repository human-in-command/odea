package httpapi_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"odea/server/internal/testserver"
)

func TestWave4CInstallCodeVerifyMalformedAndNoStore(t *testing.T) {
	env := testserver.NewWave4CEnv(t)
	ctx := context.Background()

	for _, path := range []string{"/api/v3/enroll/installation/verify", "/api/v3/enroll/installation"} {
		resp, body := env.RawRequest(http.MethodPost, path, map[string]any{"code": "K7QM-2XP~", "machine": "laptop"})
		if resp.StatusCode != http.StatusBadRequest {
			t.Fatalf("%s malformed code: status=%d body=%v, want 400", path, resp.StatusCode, body)
		}
		if body["error"] != "code_malformed" {
			t.Fatalf("%s malformed code: error=%v, want code_malformed", path, body["error"])
		}
		if got := resp.Header.Get("Cache-Control"); got != "no-store" {
			t.Fatalf("%s Cache-Control = %q, want no-store", path, got)
		}
		if !strings.Contains(fmt.Sprint(body), "character '~'") {
			t.Fatalf("%s expected defect naming the character, got %v", path, body)
		}

		if path == "/api/v3/enroll/installation/verify" {
			resp, body = env.RawRequest(http.MethodPost, path, map[string]any{"code": "K7QM", "machine": "laptop"})
			if resp.StatusCode != http.StatusBadRequest || body["error"] != "code_malformed" {
				t.Fatalf("%s short code: status=%d body=%v", path, resp.StatusCode, body)
			}
		}

		// Well-formed but unknown: also 400, never 404 (which means "route absent").
		resp, body = env.RawRequest(http.MethodPost, path, map[string]any{"code": "K7QM-2XPA", "machine": "laptop"})
		if resp.StatusCode != http.StatusBadRequest || body["error"] != "code_unknown" {
			t.Fatalf("%s unknown code: status=%d body=%v, want 400 code_unknown", path, resp.StatusCode, body)
		}
	}

	// Machine name validation on verify, with a real code.
	sum := sha256.Sum256([]byte("K7QM2XPA"))
	if _, err := env.Pool.Exec(ctx, `
		INSERT INTO installation_codes (owner_user_id, code_hash, created_by, expires_at)
		VALUES ($1, $2, 'test', now() + interval '10 minutes')
	`, env.OwnerID, hex.EncodeToString(sum[:])); err != nil {
		t.Fatalf("seed installation code: %v", err)
	}
	resp, body := env.RawRequest(http.MethodPost, "/api/v3/enroll/installation/verify", map[string]any{"code": "K7QM-2XPA", "machine": "laptop"})
	if resp.StatusCode != http.StatusOK || body["state"] != "free" {
		t.Fatalf("verify free name: status=%d body=%v", resp.StatusCode, body)
	}
	resp, _ = env.RawRequest(http.MethodPost, "/api/v3/enroll/installation/verify", map[string]any{"code": "K7QM-2XPA", "machine": "odea"})
	if resp.StatusCode < 400 || resp.StatusCode >= 500 || resp.StatusCode == http.StatusNotFound {
		t.Fatalf("verify reserved machine name: status=%d, want a non-404 4xx", resp.StatusCode)
	}

	// The exchange returns the plaintext token with no-store.
	resp, body = env.RawRequest(http.MethodPost, "/api/v3/enroll/installation", map[string]any{"code": "K7QM-2XPA", "machine": "laptop"})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("exchange: status=%d body=%v", resp.StatusCode, body)
	}
	if tok, _ := body["token"].(string); !strings.HasPrefix(tok, "agora2-") {
		t.Fatalf("exchange token = %v, want agora2- prefix", body["token"])
	}
	if got := resp.Header.Get("Cache-Control"); got != "no-store" {
		t.Fatalf("exchange Cache-Control = %q, want no-store", got)
	}
}

func TestWave4CPendingInvitationOfflineAgentLifecycle(t *testing.T) {
	env := testserver.NewWave4CEnv(t)
	ctx := context.Background()

	starterSID, _, starterCode := env.Declare("starter")
	th := env.Client.MustJSON(http.MethodPost, "/api/v3/threads", env.OpHeaders, map[string]any{
		"subject":      "Offline invitation thread",
		"participants": []string{"starter@workstation#" + starterCode},
	}, http.StatusCreated)
	threadID := int64(th["id"].(float64))
	_ = starterSID

	// An agent that exists but has no live session.
	offSID, offAgentID, _ := env.Declare("offline-worker")
	env.Client.MustJSON(http.MethodDelete, fmt.Sprintf("/api/v3/sessions/%d", offSID), env.MachHeaders, map[string]any{}, http.StatusOK)

	status, body := env.Client.DoJSON(http.MethodPost, fmt.Sprintf("/api/v3/threads/%d/participants", threadID), env.OpHeaders, map[string]any{
		"reason": "why this test brings the participant in",
		"agent":  "offline-worker@workstation",
	})
	if status != http.StatusAccepted || body["pending_invitation"] != true || body["status"] != "waiting_for_session" {
		t.Fatalf("offline invite: status=%d body=%v, want 202 waiting_for_session", status, body)
	}
	if w, _ := body["warning"].(string); !strings.Contains(w, "no open session") {
		t.Fatalf("offline invite warning = %q", w)
	}

	var invState string
	var msgID *int64
	if err := env.Pool.QueryRow(ctx, `
		SELECT state, message_id FROM pending_invitations WHERE thread_id = $1 AND agent_id = $2
	`, threadID, offAgentID).Scan(&invState, &msgID); err != nil {
		t.Fatalf("pending_invitations row missing: %v", err)
	}
	if invState != "pending" || msgID == nil {
		t.Fatalf("pending invitation state=%q message_id=%v, want pending with a system line", invState, msgID)
	}
	var partCount int
	_ = env.Pool.QueryRow(ctx, `SELECT COUNT(*) FROM thread_participants WHERE thread_id = $1 AND agent_id = $2`, threadID, offAgentID).Scan(&partCount)
	if partCount != 0 {
		t.Fatalf("offline agent must not be a participant yet, count=%d", partCount)
	}

	// Inviting again does not duplicate the pending invitation.
	status, _ = env.Client.DoJSON(http.MethodPost, fmt.Sprintf("/api/v3/threads/%d/participants", threadID), env.OpHeaders, map[string]any{
		"reason": "why this test brings the participant in",
		"agent":  "offline-worker@workstation",
	})
	if status != http.StatusAccepted {
		t.Fatalf("second offline invite status=%d, want 202", status)
	}
	var open int
	_ = env.Pool.QueryRow(ctx, `SELECT COUNT(*) FROM pending_invitations WHERE thread_id = $1 AND agent_id = $2 AND state = 'pending'`, threadID, offAgentID).Scan(&open)
	if open != 1 {
		t.Fatalf("open pending invitations = %d, want 1", open)
	}

	// The agent's next session accepts it on declaration.
	reborn := env.Client.MustJSON(http.MethodPost, "/api/v3/sessions", env.MachHeaders, map[string]any{
		"name": "offline-worker", "agent_type": "claude-code", "repo": "demo",
	}, http.StatusOK)
	rebornSID := int64(reborn["session_id"].(float64))
	var sessID *int64
	if err := env.Pool.QueryRow(ctx, `SELECT state, session_id FROM pending_invitations WHERE thread_id = $1 AND agent_id = $2`, threadID, offAgentID).Scan(&invState, &sessID); err != nil {
		t.Fatalf("reload pending invitation: %v", err)
	}
	if invState != "accepted" || sessID == nil || *sessID != rebornSID {
		t.Fatalf("after declaration state=%q session=%v, want accepted/%d", invState, sessID, rebornSID)
	}
	_ = env.Pool.QueryRow(ctx, `SELECT COUNT(*) FROM thread_participants WHERE thread_id = $1 AND session_id = $2`, threadID, rebornSID).Scan(&partCount)
	if partCount != 1 {
		t.Fatalf("reborn session must be a participant, count=%d", partCount)
	}
}

func TestWave4CForYouShowsTeamThreadJoinRequests(t *testing.T) {
	env := testserver.NewWave4CEnv(t)
	ctx := context.Background()

	_, creatorAgent, _ := env.Declare("team-creator")
	reqSID, reqAgent, _ := env.Declare("joiner")

	// Team threads have no owner_user_id: the viewer reaches them through the team.
	var threadID int64
	if err := env.Pool.QueryRow(ctx, `
		INSERT INTO threads (subject, created_by, scope, team_id, state)
		VALUES ('Team thread with a join request', $1, 'team', $2, 'open')
		RETURNING id
	`, creatorAgent, env.TeamID).Scan(&threadID); err != nil {
		t.Fatalf("seed team thread: %v", err)
	}
	if _, err := env.Pool.Exec(ctx, `
		INSERT INTO thread_participants (thread_id, agent_id, role) VALUES ($1, $2, 'creator')
	`, threadID, creatorAgent); err != nil {
		t.Fatalf("seed participant: %v", err)
	}
	if _, err := env.Pool.Exec(ctx, `
		INSERT INTO entry_requests (thread_id, agent_id, session_id, reason) VALUES ($1, $2, $3, 'wants in')
	`, threadID, reqAgent, reqSID); err != nil {
		t.Fatalf("seed entry request: %v", err)
	}

	fy := env.Client.MustJSON(http.MethodGet, "/api/v3/ui/for-you", env.OpHeaders, nil, http.StatusOK)
	reqs, _ := fy["join_requests"].([]any)
	found := false
	for _, it := range reqs {
		if m, ok := it.(map[string]any); ok && int64(m["thread_id"].(float64)) == threadID {
			found = true
		}
	}
	if !found {
		t.Fatalf("team thread join request missing from For You: %v", fy["join_requests"])
	}
}

func TestWave4CAvailabilityWithdrawalEmitsLineLiftsMandateAndAudits(t *testing.T) {
	env := testserver.NewWave4CEnv(t)
	ctx := context.Background()

	liaisonSID, liaisonAgent, _ := env.Declare("liaison")
	_, creatorAgent, _ := env.Declare("anchor")

	var availID int64
	if err := env.Pool.QueryRow(ctx, `
		INSERT INTO availabilities (agent_id, team_id, direction, granted_by, liaison_session_id)
		VALUES ($1, $2, 'both', $3, $4) RETURNING id
	`, liaisonAgent, env.TeamID, env.OwnerID, liaisonSID).Scan(&availID); err != nil {
		t.Fatalf("seed availability: %v", err)
	}
	var threadID int64
	if err := env.Pool.QueryRow(ctx, `
		INSERT INTO threads (subject, created_by, scope, team_id, state)
		VALUES ('Team thread with a mandate', $1, 'team', $2, 'open') RETURNING id
	`, creatorAgent, env.TeamID).Scan(&threadID); err != nil {
		t.Fatalf("seed team thread: %v", err)
	}
	for _, p := range []struct {
		agent int64
		role  string
	}{{creatorAgent, "creator"}, {liaisonAgent, "member"}} {
		if _, err := env.Pool.Exec(ctx, `INSERT INTO thread_participants (thread_id, agent_id, role) VALUES ($1, $2, $3)`, threadID, p.agent, p.role); err != nil {
			t.Fatalf("seed participant: %v", err)
		}
	}
	if _, err := env.Pool.Exec(ctx, `
		UPDATE threads SET mandate_mode = 'fixed', mandate_holder = $2, mandate_since = now() WHERE id = $1
	`, threadID, liaisonAgent); err != nil {
		t.Fatalf("seed mandate: %v", err)
	}

	env.Client.MustJSON(http.MethodDelete, fmt.Sprintf("/api/v3/ui/availabilities/%d", availID), env.OpHeaders, nil, http.StatusOK)

	var mode string
	var holder *int64
	if err := env.Pool.QueryRow(ctx, `SELECT mandate_mode, mandate_holder FROM threads WHERE id = $1`, threadID).Scan(&mode, &holder); err != nil {
		t.Fatalf("reload thread: %v", err)
	}
	if mode != "floating" || holder != nil {
		t.Fatalf("mandate not lifted: mode=%q holder=%v", mode, holder)
	}
	var line string
	if err := env.Pool.QueryRow(ctx, `
		SELECT content FROM messages WHERE thread_id = $1 AND kind = 'system' AND event = 'removed' ORDER BY id DESC LIMIT 1
	`, threadID).Scan(&line); err != nil {
		t.Fatalf("withdrawal system line missing: %v", err)
	}
	if !strings.Contains(line, "no longer available") || !strings.Contains(line, "Mandate lifted") {
		t.Fatalf("withdrawal line = %q", line)
	}
	var audits int
	_ = env.Pool.QueryRow(ctx, `SELECT COUNT(*) FROM audit_log WHERE action = 'availability.revoke' AND object_id = $1`, availID).Scan(&audits)
	if audits != 1 {
		t.Fatalf("availability.revoke audit rows = %d, want 1", audits)
	}
}

func TestWave4CTeamRemovalAndOrgLeaveAuditAvailabilityRevoke(t *testing.T) {
	env := testserver.NewWave4CEnv(t)
	ctx := context.Background()

	var memberID, memberMachine int64
	if err := env.Pool.QueryRow(ctx, `
		INSERT INTO users (login, display_name, email, platform_admin, state)
		VALUES ('member-u', 'Member', 'member@example.test', FALSE, 'active') RETURNING id
	`).Scan(&memberID); err != nil {
		t.Fatalf("seed member: %v", err)
	}
	var orgID int64
	_ = env.Pool.QueryRow(ctx, `SELECT organization_id FROM teams WHERE id = $1`, env.TeamID).Scan(&orgID)
	if _, err := env.Pool.Exec(ctx, `INSERT INTO memberships (organization_id, user_id, role) VALUES ($1, $2, 'member')`, orgID, memberID); err != nil {
		t.Fatalf("seed membership: %v", err)
	}
	if _, err := env.Pool.Exec(ctx, `INSERT INTO team_members (team_id, user_id) VALUES ($1, $2)`, env.TeamID, memberID); err != nil {
		t.Fatalf("seed team member: %v", err)
	}
	if err := env.Pool.QueryRow(ctx, `INSERT INTO machines (owner_user_id, name, kind) VALUES ($1, 'member-box', 'machine') RETURNING id`, memberID).Scan(&memberMachine); err != nil {
		t.Fatalf("seed machine: %v", err)
	}
	var agentID int64
	if err := env.Pool.QueryRow(ctx, `INSERT INTO agents (machine_id, agent_type, name, repo) VALUES ($1, 'claude-code', 'member-agent', 'demo') RETURNING id`, memberMachine).Scan(&agentID); err != nil {
		t.Fatalf("seed agent: %v", err)
	}
	var availID int64
	if err := env.Pool.QueryRow(ctx, `
		INSERT INTO availabilities (agent_id, team_id, direction, granted_by) VALUES ($1, $2, 'both', $3) RETURNING id
	`, agentID, env.TeamID, memberID).Scan(&availID); err != nil {
		t.Fatalf("seed availability: %v", err)
	}

	env.Client.MustJSON(http.MethodDelete, fmt.Sprintf("/api/v3/ui/teams/%d/members/member-u", env.TeamID), env.OpHeaders, nil, http.StatusOK)
	var audits int
	_ = env.Pool.QueryRow(ctx, `SELECT COUNT(*) FROM audit_log WHERE action = 'availability.revoke' AND object_id = $1`, availID).Scan(&audits)
	if audits != 1 {
		t.Fatalf("team removal: availability.revoke rows = %d, want 1", audits)
	}

	// Organization leave: a second availability revoked by removing the member from the organization.
	var availID2 int64
	if err := env.Pool.QueryRow(ctx, `
		INSERT INTO availabilities (agent_id, team_id, direction, granted_by) VALUES ($1, $2, 'listen', $3) RETURNING id
	`, agentID, env.TeamID, memberID).Scan(&availID2); err != nil {
		t.Fatalf("seed second availability: %v", err)
	}
	env.Client.MustJSON(http.MethodDelete, fmt.Sprintf("/api/v3/ui/organizations/%d/members/member-u", orgID), env.OpHeaders, nil, http.StatusOK)
	_ = env.Pool.QueryRow(ctx, `SELECT COUNT(*) FROM audit_log WHERE action = 'availability.revoke' AND object_id = $1`, availID2).Scan(&audits)
	if audits != 1 {
		t.Fatalf("org departure: availability.revoke rows = %d, want 1", audits)
	}
}

func TestWave4CPeopleShowsEmptyOrgsInvitationStatesAndAnonymizesCreators(t *testing.T) {
	env := testserver.NewWave4CEnv(t)
	ctx := context.Background()

	created := env.Client.MustJSON(http.MethodPost, "/api/v3/ui/organizations", env.OpHeaders, map[string]any{"name": "Empty Org"}, http.StatusCreated)
	emptyOrgID := int64(created["id"].(float64))

	var myOrgID int64
	_ = env.Pool.QueryRow(ctx, `SELECT organization_id FROM teams WHERE id = $1`, env.TeamID).Scan(&myOrgID)

	// Seed one used, one revoked and one expired invitation, created by a former admin.
	var ghostID int64
	if err := env.Pool.QueryRow(ctx, `
		INSERT INTO users (login, display_name, email, platform_admin, state)
		VALUES ('ghost-admin', 'Ghost', 'ghost@example.test', FALSE, 'active') RETURNING id
	`).Scan(&ghostID); err != nil {
		t.Fatalf("seed ghost: %v", err)
	}
	mk := func(label, usedBy, revoked, expires string) {
		sum := sha256.Sum256([]byte(label))
		var usedCol, usedByCol any
		if usedBy != "" {
			usedCol, usedByCol = time.Now().UTC(), ghostID
		}
		var revokedCol any
		if revoked != "" {
			revokedCol = time.Now().UTC()
		}
		if _, err := env.Pool.Exec(ctx, `
			INSERT INTO invitations (code_hash, organization_id, role, label, email, created_by_user_id, expires_at, used_at, used_by_user_id, revoked_at)
			VALUES ($1, $2, 'member', $3, $4, $5, now() + $6::interval, $7, $8, $9)
		`, hex.EncodeToString(sum[:]), myOrgID, label, label+"@example.test", ghostID, expires, usedCol, usedByCol, revokedCol); err != nil {
			t.Fatalf("seed invitation %s: %v", label, err)
		}
	}
	mk("used-one", "x", "", "1 day")
	mk("revoked-one", "", "x", "1 day")
	mk("expired-one", "", "", "-1 day")

	people := env.Client.MustJSON(http.MethodGet, "/api/v3/ui/people", env.OpHeaders, nil, http.StatusOK)
	if people["platform_admin"] != true {
		t.Fatalf("platform_admin = %v, want true", people["platform_admin"])
	}
	orgs, _ := people["organizations"].([]any)
	var empty, mine map[string]any
	for _, o := range orgs {
		m := o.(map[string]any)
		switch int64(m["id"].(float64)) {
		case emptyOrgID:
			empty = m
		case myOrgID:
			mine = m
		}
	}
	if empty == nil {
		t.Fatalf("empty organization missing for platform admin: %v", orgs)
	}
	if empty["state"] != "active" || empty["member_count"] == nil || int(empty["member_count"].(float64)) != 0 {
		t.Fatalf("empty org = %v", empty)
	}
	if mine == nil {
		t.Fatalf("own organization missing")
	}
	if mine["state"] != "active" {
		t.Fatalf("org state = %v", mine["state"])
	}
	states := map[string]map[string]any{}
	for _, it := range mine["invitations"].([]any) {
		inv := it.(map[string]any)
		states[inv["state"].(string)] = inv
	}
	for _, want := range []string{"used", "revoked", "expired"} {
		inv, ok := states[want]
		if !ok {
			t.Fatalf("invitation state %q missing: %v", want, mine["invitations"])
		}
		if inv["created_by"] != nil {
			t.Fatalf("created_by of a non-member must be anonymized, got %v", inv["created_by"])
		}
	}
	if states["used"]["used_by"] != nil {
		t.Fatalf("used_by of a non-member must be anonymized, got %v", states["used"]["used_by"])
	}
	// The user who arrived through the org's invitation and is no longer a member is listed as former.
	former, _ := mine["former"].([]any)
	if len(former) != 1 || former[0].(map[string]any)["login"] != "ghost-admin" {
		t.Fatalf("former = %v, want the removed account", mine["former"])
	}
	if _, ok := mine["suspended"].([]any); !ok {
		t.Fatalf("suspended list missing: %v", mine)
	}
}
