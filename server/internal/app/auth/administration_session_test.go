package auth

import (
	"context"
	"errors"
	"testing"
	"time"

	"odea/server/internal/app/shared"
	"odea/server/internal/domain"
	authports "odea/server/internal/ports/auth"
	"odea/shared/apiv3"
)

type administrationLoginRepo struct{ *codeFakeRepo }

func administrationUser() domain.User {
	return domain.User{ID: 3, Login: "admin-a", PlatformAdmin: true, State: "active", Kind: domain.AccountKindAdministration}
}

func (r administrationLoginRepo) GetUserByLogin(context.Context, string) (domain.User, error) {
	return administrationUser(), nil
}

func (r administrationLoginRepo) GetUISessionByTokenHash(_ context.Context, hash string) (domain.UISession, domain.User, error) {
	sess, ok := r.sessions[hash]
	if !ok {
		return domain.UISession{}, domain.User{}, domain.ErrNotFound
	}
	return sess, administrationUser(), nil
}

func TestAdministrationSessionLastsTwelveHours(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	start := time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)
	_, base := newCodeTestService(t)
	repo := administrationLoginRepo{base}
	at := func(now time.Time) *Service {
		return NewService(passkeyFakeTx{}, Stores{Sessions: repo, Users: repo, CodeChange: repo}, passkeyFakeClock{now: now})
	}

	byCode, err := at(start).Login(ctx, LoginInput{Login: "admin-a", Code: codeTestCurrent, RemoteIP: codeTestIP})
	if err != nil {
		t.Fatalf("login: %v", err)
	}
	byPasskey, err := at(start).IssueUISession(ctx, administrationUser(), codeTestIP, "", "passkey")
	if err != nil {
		t.Fatalf("issue session: %v", err)
	}
	for method, res := range map[string]LoginResult{"code": byCode, "passkey": byPasskey} {
		if want := start.Add(12 * time.Hour); !res.ExpiresAt.Equal(want) || !repo.sessions[shared.SHA256Hex(res.CookieToken)].ExpiresAt.Equal(want) {
			t.Errorf("%s: expires at %v, want %v", method, res.ExpiresAt, want)
		}
		creds := authports.NewAuthCredentials("", "", "", res.CookieToken, true, "", codeTestIP, "")
		actor, err := at(start.Add(12*time.Hour-time.Second)).ResolveActor(ctx, creds)
		if err != nil || actor.AccountKind != domain.AccountKindAdministration {
			t.Errorf("%s: before the end: kind %q, %v", method, actor.AccountKind, err)
		}
		_, err = at(start.Add(12*time.Hour)).ResolveActor(ctx, creds)
		var refusal *domain.Refusal
		if !errors.As(err, &refusal) || refusal.Code != apiv3.CodeExpiredToken {
			t.Errorf("%s: after 12 hours: %v, want %s", method, err, apiv3.CodeExpiredToken)
		}
	}
}
