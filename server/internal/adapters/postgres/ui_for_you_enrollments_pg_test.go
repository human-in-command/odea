package postgres_test

import (
	"context"
	"testing"
	"time"

	"odea/server/internal/adapters/postgres"
	"odea/server/internal/domain"
	"odea/server/internal/testpg"
)

func TestEnrollmentsBelongToTheTargetedAccount(t *testing.T) {
	pool := testpg.NewDatabase(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	now := time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)

	account := func(login string, admin bool) int64 {
		t.Helper()
		var id int64
		if err := pool.QueryRow(ctx, `INSERT INTO users (login, display_name, email, state, platform_admin)
			VALUES ($1, $1, $1 || '@example.test', 'active', $2) RETURNING id`, login, admin).Scan(&id); err != nil {
			t.Fatalf("seed account %s: %v", login, err)
		}
		return id
	}
	request := func(code string, owner int64, expires time.Time) {
		t.Helper()
		if _, err := pool.Exec(ctx, `INSERT INTO enrollments (owner_user_id, device_code_hash, user_code, machine_name, account, kind, state, requested_at, expires_at, interval_seconds)
			VALUES ($1, $2, $2, 'box', 'alice', 'machine', 'pending', $3, $4, 5)`, owner, code, now.Add(-time.Minute), expires); err != nil {
			t.Fatalf("seed enrollment %s: %v", code, err)
		}
	}

	admin := account("admin-alice", true)
	member := account("member-bob", false)
	other := account("member-carol", false)
	request("ADMIN2", admin, now.Add(time.Minute))
	request("MEMBER", member, now.Add(time.Minute))
	request("EXPIRD", member, now.Add(-time.Second))

	repo := postgres.NewUIRepo(pool)
	for userID, want := range map[int64]string{admin: "ADMIN2", member: "MEMBER", other: ""} {
		data, err := repo.GetForYouWithoutAlerts(ctx, userID, now)
		if err != nil {
			t.Fatalf("GetForYouWithoutAlerts(%d): %v", userID, err)
		}
		assertEnrollmentCodes(t, "for you", data.PendingEnrollments, want)
		listed, err := repo.ListAdminEnrollments(ctx, userID, "pending", 50, now)
		if err != nil {
			t.Fatalf("ListAdminEnrollments(%d): %v", userID, err)
		}
		assertEnrollmentCodes(t, "list", listed, want)
	}

	if _, err := pool.Exec(ctx, `UPDATE enrollments SET state = 'rejected', decided_at = $1 WHERE user_code = 'MEMBER'`, now); err != nil {
		t.Fatalf("decide the enrollment: %v", err)
	}
	for userID, want := range map[int64]int{admin: 0, member: 1, other: 0} {
		history, err := repo.ListForYouHistoryEntries(ctx, userID, 50, now)
		if err != nil {
			t.Fatalf("ListForYouHistoryEntries(%d): %v", userID, err)
		}
		if len(history) != want {
			t.Errorf("history of account %d = %+v, want %d entries", userID, history, want)
		}
	}
}

func assertEnrollmentCodes(t *testing.T, place string, got []domain.Enrollment, want string) {
	t.Helper()
	if want == "" {
		if len(got) != 0 {
			t.Errorf("%s = %+v, want none", place, got)
		}
		return
	}
	if len(got) != 1 || got[0].UserCode != want {
		t.Errorf("%s = %+v, want only %s", place, got, want)
	}
}
