package postgres_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"odea/server/internal/adapters/postgres"
	"odea/server/internal/domain"
	"odea/server/internal/testpg"
)

type actionScopePGFixture struct {
	alice, bobAdmin, carolAdmin, daveGuest int64
	teamID, aliceSess, launchAct           int64
	thPersonal, thTeamOpen, thTeamParts    int64
	annMsg                                 int64
}

func seedActionScopePGFixture(ctx context.Context, t *testing.T, pool *pgxpool.Pool, now time.Time) actionScopePGFixture {
	t.Helper()
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, query, args...); err != nil {
			t.Fatalf("seed exec: %v\n%s", err, query)
		}
	}
	insert := func(query string, args ...any) int64 {
		t.Helper()
		var id int64
		if err := pool.QueryRow(ctx, query, args...).Scan(&id); err != nil {
			t.Fatalf("seed insert: %v\n%s", err, query)
		}
		return id
	}

	alice := insert(`INSERT INTO users (login, display_name, email, platform_admin, state, created_at)
		VALUES ('alice-as', 'Alice', 'alice-as@example.test', FALSE, 'active', $1) RETURNING id`, now)
	bobAdmin := insert(`INSERT INTO users (login, display_name, email, platform_admin, state, created_at)
		VALUES ('bob-adm', 'Bob Admin', 'bob-adm@example.test', TRUE, 'active', $1) RETURNING id`, now)
	carolAdmin := insert(`INSERT INTO users (login, display_name, email, platform_admin, state, created_at)
		VALUES ('carol-adm', 'Carol Member Admin', 'carol-adm@example.test', TRUE, 'active', $1) RETURNING id`, now)
	daveGuest := insert(`INSERT INTO users (login, display_name, email, platform_admin, state, created_at)
		VALUES ('dave-gst', 'Dave Guest', 'dave-gst@example.test', FALSE, 'active', $1) RETURNING id`, now)

	orgID := insert(`INSERT INTO organizations (name, created_at) VALUES ('org-as', $1) RETURNING id`, now)
	teamID := insert(`INSERT INTO teams (organization_id, name, is_default, created_at)
		VALUES ($1, 'team-action', TRUE, $2) RETURNING id`, orgID, now)
	exec(`INSERT INTO memberships (organization_id, user_id, role, created_at) VALUES
		($1, $2, 'owner', $5), ($1, $3, 'member', $5), ($1, $4, 'guest', $5)`,
		orgID, alice, carolAdmin, daveGuest, now)
	exec(`INSERT INTO team_members (team_id, user_id, created_at) VALUES
		($1, $2, $5), ($1, $3, $5), ($1, $4, $5)`,
		teamID, alice, carolAdmin, daveGuest, now)

	aliceMach := insert(`INSERT INTO machines (owner_user_id, name, kind, created_at)
		VALUES ($1, 'alice-box', 'machine', $2) RETURNING id`, alice, now)
	aliceAgent := insert(`INSERT INTO agents (machine_id, agent_type, name, repo, created_at, last_seen_at)
		VALUES ($1, 'codex', 'alice-dev', 'repo-a', $2, $2) RETURNING id`, aliceMach, now)
	aliceSess := insert(`INSERT INTO sessions (agent_id, code, role, adapter, wake_mode, started_at, last_seen_at)
		VALUES ($1, 'as101', 'lead', 'codex', 'push', $2, $2) RETURNING id`, aliceAgent, now)
	launchAct := insert(`INSERT INTO actions (type, target_session_id, requester_kind, requester_agent_id, requester_session_id, requester_handle, depth, state, requested_at)
		VALUES ('session.spawn', $1, 'operator', $2, $1, 'alice@odea', 1, 'requested', $3) RETURNING id`, aliceSess, aliceAgent, now)

	thPersonal := insert(`INSERT INTO threads (subject, created_by, created_at, state, scope, owner_user_id, last_activity_at)
		VALUES ('Alice personal', $1, $2, 'open', 'personal', $3, $2) RETURNING id`, aliceAgent, now, alice)
	thTeamOpen := insert(`INSERT INTO threads (subject, created_by, created_at, state, scope, team_id, team_visibility, last_activity_at)
		VALUES ('Team open', $1, $2, 'open', 'team', $3, 'team', $2) RETURNING id`, aliceAgent, now, teamID)
	thTeamParts := insert(`INSERT INTO threads (subject, created_by, created_at, state, scope, team_id, team_visibility, last_activity_at)
		VALUES ('Team private', $1, $2, 'open', 'team', $3, 'participants', $2) RETURNING id`, aliceAgent, now, teamID)
	exec(`INSERT INTO thread_participants (thread_id, agent_id, session_id, role, joined_at)
		VALUES ($1, $2, $3, 'creator', $4)`, thTeamParts, aliceAgent, aliceSess, now)

	annMsg := insert(`INSERT INTO messages (thread_id, team_id, kind, author_agent, author_session, content, created_at)
		VALUES ($1, $2, 'request', $3, $4, 'Announcement', $5) RETURNING id`, thTeamOpen, teamID, aliceAgent, aliceSess, now)
	exec(`INSERT INTO announcements (message_id, team_id, created_at) VALUES ($1, $2, $3)`, annMsg, teamID, now)

	return actionScopePGFixture{
		alice: alice, bobAdmin: bobAdmin, carolAdmin: carolAdmin, daveGuest: daveGuest,
		teamID: teamID, aliceSess: aliceSess, launchAct: launchAct,
		thPersonal: thPersonal, thTeamOpen: thTeamOpen, thTeamParts: thTeamParts,
		annMsg: annMsg,
	}
}

func verifySessionActionScopePG(ctx context.Context, t *testing.T, pool *pgxpool.Pool, fx actionScopePGFixture) {
	t.Helper()
	orchRepo := postgres.NewOrchestrationRepo(pool)
	sessRepo := postgres.NewSessionRepo(pool)
	uiRepo := postgres.NewUIRepo(pool)

	for _, ref := range []string{"as101", "lead"} {
		cands, err := orchRepo.ListSessionPathCandidates(ctx, fx.alice, ref, "")
		if err != nil || len(cands) != 1 || cands[0].ID != fx.aliceSess {
			t.Fatalf("ListSessionPathCandidates(owner, %q) = (%+v, %v)", ref, cands, err)
		}
		adminCands, err := orchRepo.ListSessionPathCandidates(ctx, fx.bobAdmin, ref, "")
		if err != nil || len(adminCands) != 0 {
			t.Fatalf("ListSessionPathCandidates(bobAdmin, %q) = (%+v, %v), want empty", ref, adminCands, err)
		}
	}
	if _, actOwner, err := orchRepo.GetActionOwnership(ctx, fx.launchAct); err != nil || actOwner != fx.alice {
		t.Fatalf("GetActionOwnership = (%d, %v), want owner %d", actOwner, err, fx.alice)
	}
	if sessDetail, err := sessRepo.GetSessionByID(ctx, fx.aliceSess); err != nil || sessDetail.OwnerUserID != fx.alice {
		t.Fatalf("GetSessionByID owner = (%d, %v), want %d", sessDetail.OwnerUserID, err, fx.alice)
	}
	if compactRow, err := uiRepo.GetSessionForCompact(ctx, fx.aliceSess); err != nil || compactRow.OwnerUserID != fx.alice {
		t.Fatalf("GetSessionForCompact owner = (%d, %v), want %d", compactRow.OwnerUserID, err, fx.alice)
	}
	if _, err := uiRepo.UpdateUISessionRole(ctx, fx.aliceSess, fx.bobAdmin, "hijacked"); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("UpdateUISessionRole(bobAdmin) = %v, want ErrNotFound", err)
	}
	if code, err := uiRepo.UpdateUISessionRole(ctx, fx.aliceSess, fx.alice, "reviewer"); err != nil || code != "as101" {
		t.Fatalf("UpdateUISessionRole(alice) = (%q, %v), want as101", code, err)
	}
}

func verifyThreadActionScopePG(ctx context.Context, t *testing.T, pool *pgxpool.Pool, fx actionScopePGFixture) {
	t.Helper()
	uiRepo := postgres.NewUIRepo(pool)
	msgRepo := postgres.NewMessagingRepo(pool)

	if _, err := uiRepo.GetUIThreadForAdmin(ctx, fx.bobAdmin, fx.thPersonal); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("GetUIThreadForAdmin(bobAdmin, personal) = %v, want ErrNotFound", err)
	}
	if _, err := uiRepo.GetUIThreadForAdmin(ctx, fx.bobAdmin, fx.thTeamOpen); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("GetUIThreadForAdmin(bobAdmin, teamOpen) = %v, want ErrNotFound", err)
	}
	if _, err := uiRepo.GetUIThreadForAdmin(ctx, fx.carolAdmin, fx.thTeamParts); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("GetUIThreadForAdmin(carolAdmin, teamParts) = %v, want ErrNotFound", err)
	}
	if meta, err := uiRepo.GetUIThreadForAdmin(ctx, fx.carolAdmin, fx.thTeamOpen); err != nil || meta.ID != fx.thTeamOpen {
		t.Fatalf("GetUIThreadForAdmin(carolAdmin, teamOpen) = (%+v, %v)", meta, err)
	}
	if meta, err := uiRepo.GetUIThreadForAdmin(ctx, fx.alice, fx.thPersonal); err != nil || meta.ID != fx.thPersonal {
		t.Fatalf("GetUIThreadForAdmin(alice, personal) = (%+v, %v)", meta, err)
	}

	for userID, want := range map[int64]bool{fx.alice: true, fx.carolAdmin: true, fx.bobAdmin: false, fx.daveGuest: false} {
		if gotUI, err := uiRepo.IsUIThreadTeamOperable(ctx, fx.teamID, userID); err != nil || gotUI != want {
			t.Fatalf("IsUIThreadTeamOperable(user=%d) = (%v, %v), want %v", userID, gotUI, err, want)
		}
		if gotMsg, err := msgRepo.IsTeamMember(ctx, fx.teamID, userID); err != nil || gotMsg != want {
			t.Fatalf("IsTeamMember(user=%d) = (%v, %v), want %v", userID, gotMsg, err, want)
		}
	}

	if gotTeam, err := msgRepo.GetAnnouncementTeamID(ctx, fx.annMsg); err != nil || gotTeam != fx.teamID {
		t.Fatalf("GetAnnouncementTeamID = (%d, %v), want %d", gotTeam, err, fx.teamID)
	}
	if _, err := msgRepo.LoadVisibleThread(ctx, fx.thTeamOpen, fx.bobAdmin); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("LoadVisibleThread(bobAdmin, teamOpen) = %v, want ErrNotFound", err)
	}
	if _, err := msgRepo.LoadVisibleThread(ctx, fx.thTeamOpen, fx.carolAdmin); err != nil {
		t.Fatalf("LoadVisibleThread(carolAdmin, teamOpen) = %v, want nil", err)
	}
}

func TestActionScopeQueriesPG17(t *testing.T) {
	pool := testpg.NewDatabase(t)
	ctx := context.Background()
	now := time.Date(2026, 12, 26, 14, 0, 0, 0, time.UTC)
	fx := seedActionScopePGFixture(ctx, t, pool, now)
	verifySessionActionScopePG(ctx, t, pool, fx)
	verifyThreadActionScopePG(ctx, t, pool, fx)
}
