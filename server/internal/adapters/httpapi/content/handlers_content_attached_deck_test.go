package content

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	contentapp "odea/server/internal/app/content"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
	contentports "odea/server/internal/ports/content"
	"odea/shared/apiv3"
)

type attachedDeckStub struct {
	contentports.ThreadScopeRepository
	contentports.DeckReadRepository
	contentports.DeckThreadPolicyRepository
}

// Thread 20 is the origin of the deck and belongs to user 1; thread 10 does not.
func (attachedDeckStub) GetThreadSummary(_ context.Context, threadID int64) (domain.ThreadSummary, error) {
	owner := int64(2)
	if threadID == 20 {
		owner = 1
	}
	return domain.ThreadSummary{ID: threadID, State: domain.ThreadStateOpen, OwnerUserID: &owner}, nil
}

func (attachedDeckStub) IsUserThreadMember(context.Context, int64, int64) (bool, error) {
	return true, nil
}

func (attachedDeckStub) GetDeck(context.Context, int64, int64, bool) (domain.Deck, error) {
	return domain.Deck{ID: 5, ThreadID: 20, AccessMode: domain.DeckAccessModeEdit}, nil
}

func (attachedDeckStub) GetThreadDeckPolicy(context.Context, int64, time.Time) (domain.ThreadDeckPolicy, error) {
	return domain.ThreadDeckPolicy{}, nil
}

func TestAdditionsToAnAttachedDeckFollowTheThreadOfTheRoute(t *testing.T) {
	t.Parallel()

	stub := attachedDeckStub{}
	clk := ports.NewFakeClock(time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC))
	mux := http.NewServeMux()
	Register(mux, Deps{
		Clock:   clk,
		Logger:  slog.New(slog.NewTextHandler(io.Discard, nil)),
		Content: contentapp.NewService(nil, contentapp.Stores{Threads: stub, Decks: stub, DeckThreadPolicies: stub}, nil, clk, domain.SecretKeyRing{}),
		EnsureHumanAgent: func(context.Context, domain.Actor) (int64, string, error) {
			return 1, "Operator", nil
		},
		LookupHumanDisplayName:     func(context.Context, int64) string { return "Operator" },
		PublishThreadMessageWakeup: func(context.Context, int64, int64, string) {},
		WakeHibernatedThread:       func(context.Context, int64) {},
		WakeHibernatedLine:         func(context.Context, int64, int64) {},
		ListGuestMessageMeta:       func(context.Context, []int64) ([]GuestMessageMetaRow, error) { return nil, nil },
		LoadDeckReaders:            func(context.Context, int64, []int64) (map[int64]domain.DeckReader, error) { return nil, nil },
		LoadVisibleThread: func(context.Context, int64, int64) (domain.ThreadSummary, error) {
			return domain.ThreadSummary{ID: 10, State: domain.ThreadStateOpen}, nil
		},
	})

	for _, path := range []string{
		"/api/v3/ui/threads/10/decks/5/sections",
		"/api/v3/ui/threads/10/decks/5/files",
	} {
		req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(`{"content":"More"}`))
		operator := domain.Actor{Kind: domain.ActorOperator, UserID: 1}
		req = req.WithContext(context.WithValue(req.Context(), httpx.ActorContextKey{}, operator))
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), string(apiv3.CodeThreadNotOperable)) {
			t.Errorf("POST %s: status=%d body=%s, want %s", path, rec.Code, rec.Body.String(), apiv3.CodeThreadNotOperable)
		}
	}
}
