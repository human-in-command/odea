package postgres_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"odea/server/internal/adapters/postgres"
	"odea/server/internal/domain"
)

func TestAuthRepoSoleActivePersonCountsOnlyPersonalAccounts(t *testing.T) {
	pool, _ := startTestPostgres(t)
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()

	if err := postgres.Migrate(ctx, pool); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	repo := postgres.NewAuthRepo(pool)
	create := func(login, state string, kind domain.AccountKind) domain.User {
		t.Helper()
		user, err := repo.CreateUser(ctx, domain.User{
			Login: login, DisplayName: login, Email: login + "@example.test", State: state, Kind: kind,
		})
		if err != nil {
			t.Fatalf("create %s: %v", login, err)
		}
		return user
	}
	assertNoSolePerson := func(step string) {
		t.Helper()
		if _, err := repo.GetSoleActivePerson(ctx); !errors.Is(err, domain.ErrNotFound) {
			t.Fatalf("%s: err = %v, want not found", step, err)
		}
	}

	create("admin-sole", "active", domain.AccountKindAdministration)
	assertNoSolePerson("administration account only")

	person := create("alice-sole", "active", domain.AccountKindPerson)
	create("carol-sole", "suspended", domain.AccountKindPerson)
	got, err := repo.GetSoleActivePerson(ctx)
	if err != nil || got.ID != person.ID {
		t.Fatalf("one active person beside an administration account = %+v, %v", got, err)
	}

	create("bob-sole", "active", domain.AccountKindPerson)
	assertNoSolePerson("two active persons")
}
