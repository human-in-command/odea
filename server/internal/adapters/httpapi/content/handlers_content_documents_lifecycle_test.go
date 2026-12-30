package content

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	contentapp "odea/server/internal/app/content"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
	contentports "odea/server/internal/ports/content"
	"odea/shared/apiv3"
)

type stubDocLifecycleTx struct{}

func (stubDocLifecycleTx) WithinTx(ctx context.Context, fn func(context.Context) error) error {
	return fn(ctx)
}

func (stubDocLifecycleTx) WithinTxOptions(ctx context.Context, _ ports.TxOptions, fn func(context.Context) error) error {
	return fn(ctx)
}

type stubDocLifecycleDocsRepo struct {
	contentports.DocumentRepository
	doc domain.Document
}

func (s *stubDocLifecycleDocsRepo) GetDocument(context.Context, int64, int64) (domain.Document, error) {
	return s.doc, nil
}

func (s *stubDocLifecycleDocsRepo) SetDocumentArchived(_ context.Context, _ int64, _ int64, archAt *time.Time, archBy *string) error {
	s.doc.ArchivedAt = archAt
	if archBy != nil {
		s.doc.ArchivedBy = *archBy
	} else {
		s.doc.ArchivedBy = ""
	}
	return nil
}

type stubDocLifecycleThreadsRepo struct {
	contentports.ThreadScopeRepository
	ownerUserID int64
}

func (r stubDocLifecycleThreadsRepo) GetThreadSummary(_ context.Context, threadID int64) (domain.ThreadSummary, error) {
	owner := r.ownerUserID
	return domain.ThreadSummary{ID: threadID, State: domain.ThreadStateOpen, OwnerUserID: &owner}, nil
}

func (stubDocLifecycleThreadsRepo) IsThreadParticipant(context.Context, int64, int64) (bool, error) {
	return true, nil
}

func (stubDocLifecycleThreadsRepo) IsUserThreadMember(context.Context, int64, int64) (bool, error) {
	return true, nil
}

type stubDocLifecycleMsgsRepo struct {
	contentports.ThreadMessageRepository
}

func (stubDocLifecycleMsgsRepo) AppendThreadSystemMessage(context.Context, domain.ThreadSummary, *int64, *int64, string, string, json.RawMessage, time.Time) (int64, error) {
	return 900, nil
}

type stubDocLifecycleDeckMetaRepo struct {
	contentports.DeckMetadataRepository
}

func (stubDocLifecycleDeckMetaRepo) SetDeckPinnedForThread(context.Context, int64, int64, *time.Time, *string) error {
	return nil
}

type stubDocLifecycleAgentsRepo struct {
	contentports.ThreadAgentRepository
	owners map[int64]int64
}

func (s *stubDocLifecycleAgentsRepo) GetAgentOwnerUserID(_ context.Context, agentID int64) (int64, error) {
	uid, ok := s.owners[agentID]
	if !ok {
		return 0, domain.ErrNotFound
	}
	return uid, nil
}

func TestDocumentLifecycleRoutesEnforceCanEditDeck(t *testing.T) {
	t.Parallel()

	const (
		threadID     = int64(10)
		docID        = int64(20)
		ownerAgentID = int64(101)
		peerAgentID  = int64(102)
		otherAgentID = int64(201)
		ownerUserID  = int64(1)
		otherUserID  = int64(2)
	)
	var deckID int64 = 30

	routes := []string{
		"/api/v3/threads/10/documents/20/archive",
		"/api/v3/threads/10/documents/20/restore",
		"/api/v3/threads/10/documents/20/pin",
		"/api/v3/threads/10/documents/20/unpin",
		"/api/v3/ui/threads/10/documents/20/archive",
		"/api/v3/ui/threads/10/documents/20/restore",
		"/api/v3/ui/threads/10/documents/20/pin",
		"/api/v3/ui/threads/10/documents/20/unpin",
	}

	newMux := func() *http.ServeMux {
		docsRepo := &stubDocLifecycleDocsRepo{
			doc: domain.Document{
				ID:        docID,
				ThreadID:  threadID,
				DeckID:    &deckID,
				Title:     "Spec",
				CreatedBy: ownerAgentID,
			},
		}
		agentsRepo := &stubDocLifecycleAgentsRepo{
			owners: map[int64]int64{
				ownerAgentID: ownerUserID,
				peerAgentID:  ownerUserID,
				otherAgentID: otherUserID,
			},
		}
		svc := contentapp.NewService(stubDocLifecycleTx{}, contentapp.Stores{
			Threads:        stubDocLifecycleThreadsRepo{ownerUserID: ownerUserID},
			ThreadAgents:   agentsRepo,
			ThreadMessages: stubDocLifecycleMsgsRepo{},
			Documents:      docsRepo,
			DeckMetadata:   stubDocLifecycleDeckMetaRepo{},
		}, nil, ports.NewFakeClock(time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)), domain.SecretKeyRing{})

		mux := http.NewServeMux()
		Register(mux, Deps{
			Clock:   ports.NewFakeClock(time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)),
			Logger:  slog.New(slog.NewTextHandler(io.Discard, nil)),
			Content: svc,
			LoadVisibleThread: func(context.Context, int64, int64) (domain.ThreadSummary, error) {
				return domain.ThreadSummary{ID: threadID, State: domain.ThreadStateOpen}, nil
			},
			EnsureHumanAgent: func(context.Context, domain.Actor) (int64, string, error) {
				return 1, "Operator", nil
			},
			LookupHumanDisplayName:     func(context.Context, int64) string { return "Operator" },
			PublishThreadMessageWakeup: func(context.Context, int64, int64, string) {},
			WakeHibernatedThread:       func(context.Context, int64) {},
			WakeHibernatedLine:         func(context.Context, int64, int64) {},
			ListGuestMessageMeta:       func(context.Context, []int64) ([]GuestMessageMetaRow, error) { return nil, nil },
			LoadDeckReaders:            func(context.Context, int64, []int64) (map[int64]domain.DeckReader, error) { return nil, nil },
		})
		return mux
	}

	otherAccountActor := domain.Actor{Kind: domain.ActorSession, AgentID: otherAgentID, AgentName: "other@box"}
	sameAccountActor := domain.Actor{Kind: domain.ActorSession, AgentID: peerAgentID, AgentName: "peer@box"}
	operatorActor := domain.Actor{Kind: domain.ActorOperator, UserID: ownerUserID}

	for _, path := range routes {
		t.Run("refuses_other_account_"+path, func(t *testing.T) {
			t.Parallel()
			mux := newMux()
			req := httptest.NewRequest(http.MethodPost, path, nil)
			req = req.WithContext(context.WithValue(req.Context(), httpx.ActorContextKey{}, otherAccountActor))
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, req)
			if rec.Code != http.StatusForbidden {
				t.Fatalf("POST %s as other account: status=%d, want 403 (%s)", path, rec.Code, rec.Body.String())
			}
			var errResp apiv3.ErrorResponse
			if err := json.Unmarshal(rec.Body.Bytes(), &errResp); err != nil {
				t.Fatalf("unmarshal: %v", err)
			}
			if errResp.Error != apiv3.CodeNotSameAccount {
				t.Fatalf("POST %s error=%q, want %q", path, errResp.Error, apiv3.CodeNotSameAccount)
			}
		})

		t.Run("allows_same_account_"+path, func(t *testing.T) {
			t.Parallel()
			mux := newMux()
			req := httptest.NewRequest(http.MethodPost, path, nil)
			req = req.WithContext(context.WithValue(req.Context(), httpx.ActorContextKey{}, sameAccountActor))
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, req)
			if rec.Code != http.StatusOK {
				t.Fatalf("POST %s as same account: status=%d, want 200 (%s)", path, rec.Code, rec.Body.String())
			}
		})

		t.Run("allows_operator_"+path, func(t *testing.T) {
			t.Parallel()
			mux := newMux()
			req := httptest.NewRequest(http.MethodPost, path, nil)
			req = req.WithContext(context.WithValue(req.Context(), httpx.ActorContextKey{}, operatorActor))
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, req)
			if rec.Code != http.StatusOK {
				t.Fatalf("POST %s as operator: status=%d, want 200 (%s)", path, rec.Code, rec.Body.String())
			}
		})
	}
}
