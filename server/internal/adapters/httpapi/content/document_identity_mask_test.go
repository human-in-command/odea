package content

import (
	"context"
	"encoding/json"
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
)

type runNow struct{ ports.TxManager }

func (runNow) WithinTx(ctx context.Context, fn func(context.Context) error) error { return fn(ctx) }

type foreignFileStore struct {
	contentports.ThreadScopeRepository
	contentports.ThreadAgentRepository
	contentports.ThreadMessageRepository
	contentports.DocumentRepository
	contentports.AttachmentRepository
	contentports.DeckThreadLinkRepository
	contentports.DeckThreadPolicyRepository
	contentports.UIDocumentsReadRepository
}

func (foreignFileStore) GetThreadSummary(_ context.Context, threadID int64) (domain.ThreadSummary, error) {
	owner := int64(1)
	return domain.ThreadSummary{ID: threadID, State: domain.ThreadStateOpen, OwnerUserID: &owner}, nil
}

func (foreignFileStore) IsUserThreadMember(context.Context, int64, int64) (bool, error) {
	return true, nil
}

func (foreignFileStore) IsThreadParticipant(context.Context, int64, int64) (bool, error) {
	return true, nil
}

func (foreignFileStore) GetAgentOwnerUserID(context.Context, int64) (int64, error) {
	return 1, nil
}

func (foreignFileStore) AppendThreadSystemMessage(context.Context, domain.ThreadSummary, *int64, *int64, string, string, json.RawMessage, time.Time) (int64, error) {
	return 3, nil
}

func (foreignFileStore) GetDocument(context.Context, int64, int64) (domain.Document, error) {
	deckID := int64(5)
	return domain.Document{ID: 8, ThreadID: 10, DeckID: &deckID, Title: "Plan", Content: "Text", Author: authoredBy(99, "builder", "bench", "forge")}, nil
}

func (foreignFileStore) SetDocumentArchived(context.Context, int64, int64, *time.Time, *string) error {
	return nil
}

func (foreignFileStore) ListAttachments(context.Context, int64, bool, int) ([]domain.Attachment, error) {
	return []domain.Attachment{{ID: 4, ThreadID: 10, Name: "plan.txt", Author: authoredBy(99, "builder", "bench", "forge")}}, nil
}

func (foreignFileStore) ListAttachmentParentDecks(context.Context, []int64) (map[int64]contentports.AttachmentDeckInfo, error) {
	return nil, nil
}

func (foreignFileStore) GetDeckThreadLink(context.Context, int64, int64) (domain.DeckThreadLink, error) {
	return domain.DeckThreadLink{IsOrigin: true}, nil
}

func (foreignFileStore) GetDeckThreadLinkForShare(context.Context, int64, int64) (domain.DeckThreadLink, error) {
	return domain.DeckThreadLink{IsOrigin: true}, nil
}

func (foreignFileStore) GetDeckPolicyInfo(context.Context, int64, time.Time) (contentports.DeckPolicyInfo, error) {
	return contentports.DeckPolicyInfo{OwnerAgent: 10}, nil
}

func serveForeignFiles(t *testing.T, actor domain.Actor, method, path, body string) string {
	t.Helper()
	clk := ports.NewFakeClock(time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC))
	store := foreignFileStore{}
	mux := http.NewServeMux()
	Register(mux, Deps{
		Clock:  clk,
		Logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
		Reads:  &httpx.ReadModel{Messaging: twoOwnerIdentities{}},
		Content: contentapp.NewService(runNow{}, contentapp.Stores{
			Threads: store, ThreadAgents: store, ThreadMessages: store, Documents: store, Attachments: store,
			DeckThreadLinks: store, DeckThreadPolicies: store, UIDocReads: store,
		}, nil, clk, domain.SecretKeyRing{}),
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
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req = req.WithContext(context.WithValue(req.Context(), httpx.ActorContextKey{}, actor))
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("%s %s: %d %s", method, path, rec.Code, rec.Body.String())
	}
	return rec.Body.String()
}

func TestDocumentChangeAnswersNameAuthorsAsTheReaderDoes(t *testing.T) {
	t.Parallel()
	session := domain.Actor{Kind: domain.ActorSession, UserID: 1, AgentID: 10, SessionID: 6}
	for name, tc := range map[string]struct {
		actor              domain.Actor
		method, path, body string
	}{
		"replace": {session, http.MethodPost, "/api/v3/threads/10/documents/8/version", `{"content":"Text"}`},
		"archive": {otherOwnerReader, http.MethodPost, "/api/v3/ui/threads/10/documents/8/archive", ""},
		"restore": {otherOwnerReader, http.MethodPost, "/api/v3/ui/threads/10/documents/8/restore", ""},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			assertAlignedIdentities(t, json.RawMessage(serveForeignFiles(t, tc.actor, tc.method, tc.path, tc.body)))
		})
	}
}

func TestFileListNamesAuthorsAsTheReaderDoes(t *testing.T) {
	t.Parallel()
	assertAlignedIdentities(t, json.RawMessage(serveForeignFiles(t, otherOwnerReader, http.MethodGet, "/api/v3/threads/10/attachments", "")))
}
