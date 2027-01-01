package content

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/adapters/s3"
	contentapp "odea/server/internal/app/content"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
)

func TestJSONFileSentFromAScreenIsStoredAsItIs(t *testing.T) {
	t.Parallel()
	repo := &httpEncAttStubRepo{nextID: 1, nextMsgID: 10, attachments: make(map[int64]domain.Attachment)}
	clk := ports.NewFakeClock(time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC))
	stores := contentapp.Stores{Threads: repo, ThreadAgents: repo, ThreadMessages: repo, Attachments: repo, UIDocReads: repo}
	mux := http.NewServeMux()
	NewHandler(Deps{
		Clock:                      clk,
		Logger:                     slog.New(slog.NewTextHandler(io.Discard, nil)),
		DBReady:                    true,
		Content:                    contentapp.NewService(repo, stores, s3.NewMemoryObjectStore(), clk, domain.SecretKeyRing{}),
		LoadVisibleThread:          func(context.Context, int64, int64) (domain.ThreadSummary, error) { return domain.ThreadSummary{}, nil },
		EnsureHumanAgent:           func(context.Context, domain.Actor) (int64, string, error) { return 7, "alice", nil },
		LookupHumanDisplayName:     func(context.Context, int64) string { return "Alice" },
		PublishThreadMessageWakeup: func(context.Context, int64, int64, string) {},
		WakeHibernatedThread:       func(context.Context, int64) {},
		WakeHibernatedLine:         func(context.Context, int64, int64) {},
		ListGuestMessageMeta:       func(context.Context, []int64) ([]GuestMessageMetaRow, error) { return nil, nil },
		LoadDeckReaders:            func(context.Context, int64, []int64) (map[int64]domain.DeckReader, error) { return nil, nil },
	}).registerDocumentAndAttachmentRoutes(mux)

	serve := func(req *http.Request) *httptest.ResponseRecorder {
		actor := domain.Actor{Kind: domain.ActorOperator, UserID: 2, UserLogin: "alice"}
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req.WithContext(context.WithValue(req.Context(), httpx.ActorContextKey{}, actor)))
		return rec
	}

	for index, sent := range []string{`{"port":8080}`, `[1,2]`, `{"name":"x","data_base64":"aGk="}`} {
		upload := httptest.NewRequest(http.MethodPost, "/api/v3/ui/threads/12/attachments?name=config.json", strings.NewReader(sent))
		upload.Header.Set("Content-Type", "application/json")
		if rec := serve(upload); rec.Code != http.StatusCreated {
			t.Fatalf("%s: upload status=%d body=%s", sent, rec.Code, rec.Body.String())
		}
		stored := repo.attachments[int64(index+1)]
		if stored.Name != "config.json" {
			t.Fatalf("%s: stored name=%q", sent, stored.Name)
		}
		got := serve(httptest.NewRequest(http.MethodGet, "/api/v3/ui/threads/12/attachments/"+strconv.Itoa(index+1), nil))
		if got.Code != http.StatusOK || got.Body.String() != sent {
			t.Fatalf("%s: download status=%d body=%q", sent, got.Code, got.Body.String())
		}
	}
}
