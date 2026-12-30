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

type accessLinkFakeRepo struct {
	authports.Sessions
	authports.AccessLinks
	links    map[string]domain.AccessLink
	failures int
}

func (r *accessLinkFakeRepo) AccessLinkByHash(_ context.Context, hash string) (domain.AccessLink, error) {
	link, found := r.links[hash]
	if !found {
		return domain.AccessLink{}, domain.ErrNotFound
	}
	return link, nil
}

func (r *accessLinkFakeRepo) RecordUILogin(_ context.Context, _ *int64, ok bool, _, _, _, _ string) error {
	if !ok {
		r.failures++
	}
	return nil
}

func TestUnusableAccessLinksAnswerAlikeAndLockLikeSignIn(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)
	live := domain.AccessLink{ID: 1, UserID: 2, ExpiresAt: now.Add(time.Hour)}
	used, expired := live, live
	used.UsedAt = &now
	expired.ExpiresAt = now
	repo := &accessLinkFakeRepo{links: map[string]domain.AccessLink{
		shared.SHA256Hex("used"):    used,
		shared.SHA256Hex("expired"): expired,
		shared.SHA256Hex("revoked"): live.Closed(1, now),
	}}
	svc := NewService(nil, Stores{Sessions: repo, AccessLinks: repo}, passkeyFakeClock{now: now})

	var messages []string
	for _, token := range []string{"used", "expired", "revoked", "unknown", ""} {
		_, err := svc.RedeemAccessLink(context.Background(), AccessLinkRedemption{Token: token, NewCode: "a new personal code", RemoteIP: "203.0.113.7"})
		var refusal *domain.Refusal
		if !errors.As(err, &refusal) {
			t.Fatalf("%q: %v", token, err)
		}
		messages = append(messages, refusal.Error())
		want := apiv3.CodeInvalidAccessLink
		if len(messages) == loginMaxFailures {
			want = apiv3.CodeLocked
		}
		if refusal.Code != want {
			t.Errorf("%q: code %s, want %s", token, refusal.Code, want)
		}
	}
	for _, message := range messages[:loginMaxFailures-1] {
		if message != messages[0] {
			t.Errorf("answers differ: %q and %q", message, messages[0])
		}
	}
	if repo.failures != loginMaxFailures {
		t.Errorf("failures logged = %d, want %d", repo.failures, loginMaxFailures)
	}
	_, err := svc.Login(context.Background(), LoginInput{Login: "a", Code: "whatever code", RemoteIP: "203.0.113.7"})
	var refusal *domain.Refusal
	if !errors.As(err, &refusal) || refusal.Code != apiv3.CodeLocked {
		t.Errorf("sign-in after the failures: %v, want the shared lock", err)
	}
}

func TestAccessLinkCreationAsksForTheCreatorsCode(t *testing.T) {
	t.Parallel()
	svc, _ := newCodeTestService(t)
	_, err := svc.CreateAccessLink(context.Background(), AccessLinkRequest{
		ActorUserID: 3, ActorLogin: "admin-a", CurrentCode: "not the right code", TargetUserID: 4, RemoteIP: codeTestIP,
	})
	var refusal *domain.Refusal
	if !errors.As(err, &refusal) || refusal.Code != apiv3.CodeWrongInterfaceCode {
		t.Fatalf("err = %v, want %s", err, apiv3.CodeWrongInterfaceCode)
	}
}
