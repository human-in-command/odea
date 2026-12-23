package auth

import (
	"context"
	"errors"
	"testing"
	"time"

	"odea/server/internal/domain"
	authports "odea/server/internal/ports/auth"
)

type sessionLookupStub struct {
	authports.Sessions
	sess  domain.UISession
	state string
	err   error
}

func (s sessionLookupStub) GetUISessionByTokenHash(context.Context, string) (domain.UISession, domain.User, error) {
	return s.sess, domain.User{State: s.state}, s.err
}

func TestBrowserSessionEnded(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)
	live := domain.UISession{ExpiresAt: now.Add(time.Hour)}
	for name, tc := range map[string]struct {
		stub sessionLookupStub
		want bool
	}{
		"live":             {sessionLookupStub{sess: live, state: "active"}, false},
		"closed":           {sessionLookupStub{err: domain.ErrNotFound}, true},
		"expired":          {sessionLookupStub{sess: domain.UISession{ExpiresAt: now}, state: "active"}, true},
		"account disabled": {sessionLookupStub{sess: live, state: "suspended"}, true},
		"lookup failed":    {sessionLookupStub{err: errors.New("database unreachable")}, false},
	} {
		svc := NewService(passkeyFakeTx{}, Stores{Sessions: tc.stub}, passkeyFakeClock{now: now})
		if got := svc.BrowserSessionEnded(context.Background(), "cookie"); got != tc.want {
			t.Errorf("%s: ended = %v, want %v", name, got, tc.want)
		}
	}
}
