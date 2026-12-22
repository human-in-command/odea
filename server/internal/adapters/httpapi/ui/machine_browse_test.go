package ui

import (
	"bytes"
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"odea/server/internal/adapters/httpapi/httpx"
	uiapp "odea/server/internal/app/ui"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
	uiports "odea/server/internal/ports/ui"
)

// silentHostRepo stands for a host that never takes the browse action.
type silentHostRepo struct{ uiports.UIBrowseRepository }

func (silentHostRepo) GetBrowseActionState(context.Context, int64) (string, []byte, error) {
	return domain.ActionStateRequested, nil, nil
}

func TestAwaitBrowseActionIsNotReportedSlow(t *testing.T) {
	t.Parallel()

	clk := ports.RealClock{}
	h := &Handler{deps: Deps{UI: uiapp.NewService(uiapp.Stores{Browse: silentHostRepo{}}, clk, "test")}}
	var logs bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&logs, nil))
	chain := httpx.ObservabilityMiddleware(logger, nil, nil, nil)(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			// The wait itself reaches the slow threshold.
			if _, _, _, err := h.awaitBrowseAction(r.Context(), w, 1, httpx.SlowRequestThreshold); err != nil {
				t.Error(err)
			}
		}))
	chain.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, "/api/v3/ui/machines/browse", nil))

	if logs.Len() != 0 {
		t.Fatalf("waiting for the host was reported: %s", logs.String())
	}
}
