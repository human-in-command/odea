package postgres_test

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"odea/server/internal/adapters/postgres"
	"odea/server/internal/domain"
	uiports "odea/server/internal/ports/ui"
	"odea/server/internal/testpg"
	"odea/shared/apiv3"
)

type roleRaceOrg struct {
	orgID  int64
	ownerA int64
	ownerB int64
}

func seedRoleRaceOrg(ctx context.Context, t *testing.T, pool *pgxpool.Pool, now time.Time, suffix string) roleRaceOrg {
	t.Helper()
	insert := func(query string, args ...any) int64 {
		t.Helper()
		var id int64
		if err := pool.QueryRow(ctx, query, args...).Scan(&id); err != nil {
			t.Fatalf("seed insert: %v\n%s", err, query)
		}
		return id
	}
	org := roleRaceOrg{}
	org.orgID = insert(`INSERT INTO organizations (name, created_at) VALUES ($1, $2) RETURNING id`, "org-role-"+suffix, now)
	org.ownerA = insert(`INSERT INTO users (login, display_name, email, platform_admin, state, created_at)
		VALUES ($1, 'Owner A', $2, FALSE, 'active', $3) RETURNING id`,
		"owner-a-"+suffix, "owner-a-"+suffix+"@example.test", now)
	org.ownerB = insert(`INSERT INTO users (login, display_name, email, platform_admin, state, created_at)
		VALUES ($1, 'Owner B', $2, FALSE, 'active', $3) RETURNING id`,
		"owner-b-"+suffix, "owner-b-"+suffix+"@example.test", now)
	for _, uid := range []int64{org.ownerA, org.ownerB} {
		if _, err := pool.Exec(ctx, `INSERT INTO memberships (organization_id, user_id, role, created_at) VALUES ($1, $2, 'owner', $3)`,
			org.orgID, uid, now); err != nil {
			t.Fatalf("seed owner membership: %v", err)
		}
	}
	return org
}

func raceRoleChanges(ctx context.Context, repo *postgres.UIRepo, params ...uiports.ChangeOrgMemberRoleTxParams) []error {
	var wg sync.WaitGroup
	start := make(chan struct{})
	errs := make([]error, len(params))
	for i, change := range params {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			errs[i] = repo.ChangeOrgMemberRoleTx(ctx, change)
		}()
	}
	close(start)
	wg.Wait()
	return errs
}

func countOwners(ctx context.Context, t *testing.T, pool *pgxpool.Pool, orgID int64) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM memberships WHERE organization_id = $1 AND role = 'owner'`, orgID).Scan(&n); err != nil {
		t.Fatalf("count owners: %v", err)
	}
	return n
}

func TestChangeOrgMemberRoleRacingOwnersKeepAnOwner(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	pool := testpg.NewDatabase(t)
	repo := postgres.NewUIRepo(pool)
	now := time.Date(2026, 12, 30, 9, 0, 0, 0, time.UTC)

	for i := range 5 {
		org := seedRoleRaceOrg(ctx, t, pool, now, fmt.Sprintf("self-%d", i))
		errs := raceRoleChanges(ctx, repo,
			uiports.ChangeOrgMemberRoleTxParams{ActorUserID: org.ownerA, OrgID: org.orgID, TargetUserID: org.ownerA, TargetLogin: "owner-a", Role: domain.OrgRoleMember, Now: now},
			uiports.ChangeOrgMemberRoleTxParams{ActorUserID: org.ownerB, OrgID: org.orgID, TargetUserID: org.ownerB, TargetLogin: "owner-b", Role: domain.OrgRoleMember, Now: now},
		)
		succeeded, refused := 0, 0
		for _, err := range errs {
			if err == nil {
				succeeded++
				continue
			}
			var refusal *domain.Refusal
			if !errors.As(err, &refusal) || refusal.Code != apiv3.CodeLastOwner {
				t.Fatalf("iteration %d: refusal = %v, want %s", i, err, apiv3.CodeLastOwner)
			}
			refused++
		}
		if succeeded != 1 || refused != 1 {
			t.Fatalf("iteration %d: succeeded=%d refused=%d, want one of each", i, succeeded, refused)
		}
		if n := countOwners(ctx, t, pool, org.orgID); n != 1 {
			t.Fatalf("iteration %d: owners left = %d, want 1", i, n)
		}
	}
}

func TestChangeOrgMemberRoleOwnersDemotingEachOtherKeepAnOwner(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	pool := testpg.NewDatabase(t)
	repo := postgres.NewUIRepo(pool)
	now := time.Date(2026, 12, 30, 9, 0, 0, 0, time.UTC)

	for i := range 5 {
		org := seedRoleRaceOrg(ctx, t, pool, now, fmt.Sprintf("cross-%d", i))
		errs := raceRoleChanges(ctx, repo,
			uiports.ChangeOrgMemberRoleTxParams{ActorUserID: org.ownerA, OrgID: org.orgID, TargetUserID: org.ownerB, TargetLogin: "owner-b", Role: domain.OrgRoleMember, Now: now},
			uiports.ChangeOrgMemberRoleTxParams{ActorUserID: org.ownerB, OrgID: org.orgID, TargetUserID: org.ownerA, TargetLogin: "owner-a", Role: domain.OrgRoleMember, Now: now},
		)
		succeeded := 0
		for _, err := range errs {
			if err == nil {
				succeeded++
				continue
			}
			var refusal *domain.Refusal
			if !errors.As(err, &refusal) {
				t.Fatalf("iteration %d: unexpected error %v", i, err)
			}
		}
		if succeeded != 1 {
			t.Fatalf("iteration %d: succeeded=%d, want exactly one", i, succeeded)
		}
		if n := countOwners(ctx, t, pool, org.orgID); n != 1 {
			t.Fatalf("iteration %d: owners left = %d, want 1", i, n)
		}
	}
}
