package auth

import (
	"context"
	"testing"
	"time"

	"odea/server/internal/domain"
)

type codeOnlyRepo struct {
	*codeFakeRepo
	users []domain.User
}

func (r codeOnlyRepo) CountUsers(context.Context) (int64, error) { return int64(len(r.users)), nil }

func (r codeOnlyRepo) GetSoleActivePerson(context.Context) (domain.User, error) {
	var persons []domain.User
	for _, u := range r.users {
		if u.State == "active" && u.Kind == domain.AccountKindPerson {
			persons = append(persons, u)
		}
	}
	if len(persons) != 1 {
		return domain.User{}, domain.ErrNotFound
	}
	return persons[0], nil
}

func (r codeOnlyRepo) GetUserByLogin(_ context.Context, login string) (domain.User, error) {
	for _, u := range r.users {
		if u.Login == login {
			return u, nil
		}
	}
	return domain.User{}, domain.ErrNotFound
}

func TestCodeOnlySignInCountsPersonalAccounts(t *testing.T) {
	t.Parallel()
	alice := domain.User{ID: 1, Login: "alice", State: "active", Kind: domain.AccountKindPerson}
	bob := domain.User{ID: 2, Login: "bob", State: "active", Kind: domain.AccountKindPerson}
	admin := domain.User{ID: 3, Login: "admin-a", State: "active", Kind: domain.AccountKindAdministration}

	cases := []struct {
		name          string
		users         []domain.User
		loginRequired bool
	}{
		{"one personal account", []domain.User{alice}, false},
		{"one personal and one administration account", []domain.User{admin, alice}, false},
		{"two personal accounts", []domain.User{alice, bob, admin}, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			_, base := newCodeTestService(t)
			repo := codeOnlyRepo{codeFakeRepo: base, users: tc.users}
			svc := NewService(passkeyFakeTx{}, Stores{Sessions: repo, Users: repo, CodeChange: repo},
				passkeyFakeClock{now: time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)})

			state, err := svc.SessionState(ctx, "")
			if err != nil || state.LoginRequired != tc.loginRequired {
				t.Fatalf("login required = %v, %v, want %v", state.LoginRequired, err, tc.loginRequired)
			}
			res, err := svc.Login(ctx, LoginInput{Code: codeTestCurrent, RemoteIP: codeTestIP})
			if tc.loginRequired {
				if err == nil {
					t.Fatalf("code alone signed in %q", res.User.Login)
				}
			} else if err != nil || res.User.ID != alice.ID {
				t.Fatalf("code alone = %q, %v, want alice", res.User.Login, err)
			}
			for _, u := range tc.users {
				res, err := svc.Login(ctx, LoginInput{Login: u.Login, Code: codeTestCurrent, RemoteIP: codeTestIP})
				if err != nil || res.User.ID != u.ID {
					t.Fatalf("login %q = %q, %v", u.Login, res.User.Login, err)
				}
			}
		})
	}
}
