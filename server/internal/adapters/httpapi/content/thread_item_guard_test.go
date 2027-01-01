package content

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"odea/server/internal/adapters/httpapi/httpx"
	contentapp "odea/server/internal/app/content"
	"odea/server/internal/domain"
	contentports "odea/server/internal/ports/content"
)

func TestEveryRouteThatNamesAnItemOfAThreadIsGuarded(t *testing.T) {
	t.Parallel()
	for path, want := range map[string]domain.ThreadItemRef{
		"/api/v3/threads/10/decks/5":                    {ThreadID: 10, Kind: domain.ThreadItemDeck, ID: 5},
		"/api/v3/ui/threads/10/documents/5/pin":         {ThreadID: 10, Kind: domain.ThreadItemDocument, ID: 5},
		"/api/v3/threads/10/blocks/5/move":              {ThreadID: 10, Kind: domain.ThreadItemPanel, ID: 5},
		"/api/v3/threads/10/remarks/5/resolve":          {ThreadID: 10, Kind: domain.ThreadItemRemark, ID: 5},
		"/api/v3/threads/10/proposals/5":                {ThreadID: 10, Kind: domain.ThreadItemProposal, ID: 5},
		"/api/v3/threads/10/attachments/+5":             {ThreadID: 10, Kind: domain.ThreadItemFile, ID: 5},
		"/api/v3/threads/ 10/attachments/5 /thumbnails": {ThreadID: 10, Kind: domain.ThreadItemFile, ID: 5},
	} {
		if got, isItem := threadItemOf(path); !isItem || got != want {
			t.Errorf("%s names %+v (%v), want %+v", path, got, isItem, want)
		}
	}
	for _, path := range []string{"/api/v3/threads/10", "/api/v3/threads/10/decks", "/api/v3/threads/10/messages/5", "/api/v3/threads/x/decks/5", "/api/v3/decks/5"} {
		if got, isItem := threadItemOf(path); isItem {
			t.Errorf("%s names %+v", path, got)
		}
	}
}

type closedThread struct {
	contentports.ThreadItemRepository
}

func (closedThread) FindThreadItemBound(context.Context, int64, int64, int64) (domain.ThreadItemBound, error) {
	return domain.ThreadItemBound{IsClosed: true}, nil
}

func (closedThread) ListThreadItems(context.Context, int64, domain.ThreadItemKind, []int64) (map[int64]domain.ThreadItem, error) {
	return map[int64]domain.ThreadItem{5: {}}, nil
}

func TestARefusedItemNeverReachesItsRoute(t *testing.T) {
	t.Parallel()
	svc := contentapp.NewService(nil, contentapp.Stores{ThreadItems: closedThread{}}, nil, nil, domain.SecretKeyRing{})
	guard := NewHandler(Deps{Content: svc, Logger: slog.New(slog.NewTextHandler(io.Discard, nil))})
	agent, owner := domain.Actor{Kind: domain.ActorSession, AgentID: 3, SessionID: 4}, domain.Actor{Kind: domain.ActorOperator, UserID: 1}
	for name, tc := range map[string]struct {
		handler *Handler
		actor   domain.Actor
		path    string
		want    int
	}{
		"an agent out of the thread": {guard, agent, "/api/v3/threads/10/documents/5", http.StatusNotFound},
		"the owner":                  {guard, owner, "/api/v3/threads/10/documents/5", http.StatusNoContent},
		"a route without an item":    {guard, agent, "/api/v3/threads/10/messages", http.StatusNoContent},
		"no content service":         {nil, agent, "/api/v3/threads/10/documents/5", http.StatusNoContent},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			route := http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) { writer.WriteHeader(http.StatusNoContent) })
			request := httptest.NewRequest(http.MethodGet, tc.path, http.NoBody)
			request = request.WithContext(context.WithValue(request.Context(), httpx.ActorContextKey{}, tc.actor))
			recorder := httptest.NewRecorder()
			tc.handler.ServeThreadItem(route, recorder, request)
			if recorder.Code != tc.want {
				t.Fatalf("status = %d, want %d", recorder.Code, tc.want)
			}
		})
	}
}
