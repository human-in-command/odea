package postgres_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"odea/server/internal/adapters/postgres"
	"odea/server/internal/domain"
)

func TestAuthRepoUpdateUserProfile(t *testing.T) {
	pool, _ := startTestPostgres(t)
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()

	if err := postgres.Migrate(ctx, pool); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	var alice int64
	for _, login := range []string{"alice-profile", "bob-profile"} {
		var id int64
		if err := pool.QueryRow(ctx, `
			INSERT INTO users (login, display_name, email)
			VALUES ($1, $1, $2) RETURNING id
		`, login, login+"@example.test").Scan(&id); err != nil {
			t.Fatalf("seed user %s: %v", login, err)
		}
		if login == "alice-profile" {
			alice = id
		}
	}
	repo := postgres.NewAuthRepo(pool)

	name := "Alice Dana"
	got, err := repo.UpdateUserProfile(ctx, alice, &name, nil)
	if err != nil {
		t.Fatalf("name only: %v", err)
	}
	if got.DisplayName != name || got.Email != "alice-profile@example.test" || got.Login != "alice-profile" || got.Kind != domain.AccountKindPerson {
		t.Fatalf("name only stored %+v", got)
	}

	taken := "BOB-PROFILE@example.test"
	if _, err := repo.UpdateUserProfile(ctx, alice, nil, &taken); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("address held by another account = %v, want conflict", err)
	}

	fresh := "alice.dana@example.test"
	got, err = repo.UpdateUserProfile(ctx, alice, nil, &fresh)
	if err != nil {
		t.Fatalf("new address: %v", err)
	}
	if got.Email != fresh || got.DisplayName != name || got.Kind != domain.AccountKindPerson {
		t.Fatalf("address only stored %+v: the name must be kept", got)
	}

	admin, err := repo.CreateUser(ctx, domain.User{
		Login: "admin-profile", DisplayName: "Admin", PlatformAdmin: true, Kind: domain.AccountKindAdministration,
	})
	if err != nil {
		t.Fatalf("create administration account: %v", err)
	}
	adminName := "Platform Admin"
	updatedAdmin, err := repo.UpdateUserProfile(ctx, admin.ID, &adminName, nil)
	if err != nil {
		t.Fatalf("administration account name only: %v", err)
	}
	if updatedAdmin.DisplayName != adminName || updatedAdmin.Email != "" || updatedAdmin.Kind != domain.AccountKindAdministration {
		t.Fatalf("administration account stored %+v", updatedAdmin)
	}

	if _, err := repo.UpdateUserProfile(ctx, alice+1000000, &name, nil); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("unknown account = %v, want not found", err)
	}
}
