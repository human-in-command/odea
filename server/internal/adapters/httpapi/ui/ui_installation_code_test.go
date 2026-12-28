package ui

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	uiapp "odea/server/internal/app/ui"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
	uiports "odea/server/internal/ports/ui"
	"odea/shared/apiv3"
)

type stubInstallCodeMachinesRepo struct {
	uiports.UIMachinesRepository
}

func (s *stubInstallCodeMachinesRepo) CreateInstallationCode(context.Context, int64, string, *int64, time.Time, string, time.Time) error {
	return nil
}

func TestHandleUICreateInstallationCodeBaseURL(t *testing.T) {
	t.Parallel()

	clk := ports.NewFakeClock(time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC))
	logger := slog.New(slog.NewTextHandler(&bytes.Buffer{}, nil))
	operator := domain.Actor{Kind: domain.ActorOperator, UserID: 1}

	newMux := func(publicURL string) *http.ServeMux {
		mux := http.NewServeMux()
		Register(mux, Deps{
			Clock:     clk,
			Logger:    logger,
			Metrics:   httpx.NewMetrics(nil),
			PublicURL: publicURL,
			UI:        uiapp.NewService(uiapp.Stores{Machines: &stubInstallCodeMachinesRepo{}}, clk, "test"),
		})
		return mux
	}

	t.Run("prefers configured PublicURL", func(t *testing.T) {
		t.Parallel()
		mux := newMux("https://odea.example.com")
		req := withActor(httptest.NewRequest(http.MethodPost, "/api/v3/ui/installations", strings.NewReader(`{}`)), operator)
		req.RemoteAddr = "127.0.0.1:41000"
		req.Header.Set("X-Forwarded-Proto", "http")
		req.Header.Set("X-Forwarded-Host", "other.example.com")
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		if rec.Code != http.StatusCreated {
			t.Fatalf("status = %d: %s", rec.Code, rec.Body.String())
		}
		var resp InstallationCodeResponse
		if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
			t.Fatalf("unmarshal: %v", err)
		}
		if !strings.Contains(resp.Commands["unix"], "https://odea.example.com/api/v3/installer") {
			t.Fatalf("unix command = %q, want PublicURL base", resp.Commands["unix"])
		}
	})

	t.Run("ignores forwarded headers from untrusted peer", func(t *testing.T) {
		t.Parallel()
		mux := newMux("")
		req := withActor(httptest.NewRequest(http.MethodPost, "/api/v3/ui/installations", strings.NewReader(`{}`)), operator)
		req.Host = "direct.example.local:7820"
		req.RemoteAddr = "198.51.100.10:41000"
		req.Header.Set("X-Forwarded-Proto", "https")
		req.Header.Set("X-Forwarded-Host", "proxy.example.com")
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		if rec.Code != http.StatusCreated {
			t.Fatalf("status = %d: %s", rec.Code, rec.Body.String())
		}
		var resp InstallationCodeResponse
		if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
			t.Fatalf("unmarshal: %v", err)
		}
		if !strings.Contains(resp.Commands["unix"], "http://direct.example.local:7820/api/v3/installer") {
			t.Fatalf("unix command = %q, want direct request base", resp.Commands["unix"])
		}
	})

	t.Run("honors forwarded headers from trusted proxy peer", func(t *testing.T) {
		t.Parallel()
		mux := newMux("")
		req := withActor(httptest.NewRequest(http.MethodPost, "/api/v3/ui/installations", strings.NewReader(`{}`)), operator)
		req.Host = "127.0.0.1:7820"
		req.RemoteAddr = "127.0.0.1:41000"
		req.Header.Set("X-Forwarded-Proto", "https, http")
		req.Header.Set("X-Forwarded-Host", "odea.example.com, internal.local")
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		if rec.Code != http.StatusCreated {
			t.Fatalf("status = %d: %s", rec.Code, rec.Body.String())
		}
		var resp InstallationCodeResponse
		if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
			t.Fatalf("unmarshal: %v", err)
		}
		if !strings.Contains(resp.Commands["unix"], "https://odea.example.com/api/v3/installer") {
			t.Fatalf("unix command = %q, want trusted proxy base", resp.Commands["unix"])
		}
	})

	t.Run("rejects unreadable request host", func(t *testing.T) {
		t.Parallel()
		mux := newMux("")
		req := withActor(httptest.NewRequest(http.MethodPost, "/api/v3/ui/installations", strings.NewReader(`{}`)), operator)
		req.Host = "bad host/path"
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("status = %d, want 400: %s", rec.Code, rec.Body.String())
		}
		var errResp apiv3.ErrorResponse
		if err := json.Unmarshal(rec.Body.Bytes(), &errResp); err != nil {
			t.Fatalf("unmarshal: %v", err)
		}
		if errResp.Error != apiv3.CodeUnreadableAddress {
			t.Fatalf("error code = %q, want %q", errResp.Error, apiv3.CodeUnreadableAddress)
		}
	})
}
