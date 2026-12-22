package content

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"odea/server/internal/adapters/httpapi/httpx"
	contentapp "odea/server/internal/app/content"
	"odea/server/internal/domain"
	contentports "odea/server/internal/ports/content"
)

type failingAudience struct{ contentports.WarningRepository }

func (failingAudience) GetBlockDeckAudience(context.Context, int64, int64) (string, error) {
	return "", errors.New("store down")
}

// The service has no write store: a handler that wrote before the check would panic.
func TestBlockWritesAreRefusedWhenTheDeckCannotBeRead(t *testing.T) {
	t.Parallel()
	svc := contentapp.NewService(nil, contentapp.Stores{Warnings: failingAudience{}}, nil, nil, domain.SecretKeyRing{})
	h := NewHandler(Deps{Content: svc, Logger: slog.New(slog.NewTextHandler(io.Discard, nil))})
	for name, tc := range map[string]struct {
		handle http.HandlerFunc
		body   string
	}{
		"status": {h.handleSetBlockStatus, `{"status":"ok","version":1}`},
		"remark": {h.handleAddBlockRemark, `{"body":"note"}`},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(tc.body))
			req.SetPathValue("thread_id", "10")
			req.SetPathValue("block_id", "20")
			req = req.WithContext(context.WithValue(req.Context(), httpx.ActorContextKey{}, domain.Actor{Kind: domain.ActorOperator, UserID: 1}))
			rec := httptest.NewRecorder()
			tc.handle(rec, req)
			if rec.Code != http.StatusServiceUnavailable {
				t.Fatalf("status = %d, body %s", rec.Code, rec.Body.String())
			}
		})
	}
}
