package orchestration

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestLevelsPanelRefusesUnknownProjectMarks(t *testing.T) {
	t.Parallel()
	h := &Handler{deps: Deps{Logger: slog.New(slog.NewTextHandler(io.Discard, nil))}}
	rec := httptest.NewRecorder()
	h.handleGetUILevelsPanel(rec, httptest.NewRequest(http.MethodGet, "/api/v3/ui/model-selection/panel?project_marks=client", nil))
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "project_marks") {
		t.Fatalf("status %d body %s, want 422 naming project_marks", rec.Code, rec.Body)
	}
}
