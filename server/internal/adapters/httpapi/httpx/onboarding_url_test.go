package httpx

import (
	"crypto/tls"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

func TestResolveOnboardingBaseURL(t *testing.T) {
	t.Parallel()

	t.Run("prefers valid public URL over request headers", func(t *testing.T) {
		t.Parallel()
		req := httptest.NewRequest(http.MethodGet, "http://internal.local:7820/api/v3/installer", nil)
		req.RemoteAddr = "127.0.0.1:41234"
		req.Header.Set("X-Forwarded-Proto", "http")
		req.Header.Set("X-Forwarded-Host", "forged.example.com")

		got, err := ResolveOnboardingBaseURL("https://odea.example.com:8443/", req)
		if err != nil {
			t.Fatalf("ResolveOnboardingBaseURL: %v", err)
		}
		if got != "https://odea.example.com:8443" {
			t.Fatalf("got %q, want %q", got, "https://odea.example.com:8443")
		}
	})

	t.Run("ignores forwarded headers from untrusted peer", func(t *testing.T) {
		t.Parallel()
		req := httptest.NewRequest(http.MethodGet, "http://odea.local:7820/api/v3/installer", nil)
		req.RemoteAddr = "198.51.100.42:41234"
		req.Header.Set("X-Forwarded-Proto", "https")
		req.Header.Set("X-Forwarded-Host", "other.example.com")

		got, err := ResolveOnboardingBaseURL("", req)
		if err != nil {
			t.Fatalf("ResolveOnboardingBaseURL: %v", err)
		}
		if got != "http://odea.local:7820" {
			t.Fatalf("got %q, want %q", got, "http://odea.local:7820")
		}
	})

	t.Run("honors first forwarded proto and host from trusted proxy peer", func(t *testing.T) {
		t.Parallel()
		req := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:7820/api/v3/installer", nil)
		req.RemoteAddr = "127.0.0.1:41234"
		req.Header.Set("X-Forwarded-Proto", "https, http")
		req.Header.Set("X-Forwarded-Host", "odea.example.com, proxy.internal")

		got, err := ResolveOnboardingBaseURL("", req)
		if err != nil {
			t.Fatalf("ResolveOnboardingBaseURL: %v", err)
		}
		if got != "https://odea.example.com" {
			t.Fatalf("got %q, want %q", got, "https://odea.example.com")
		}
	})

	t.Run("uses https when TLS is present on direct request", func(t *testing.T) {
		t.Parallel()
		req := httptest.NewRequest(http.MethodGet, "https://odea.local/api/v3/installer", nil)
		req.RemoteAddr = "198.51.100.42:41234"
		req.TLS = &tls.ConnectionState{}

		got, err := ResolveOnboardingBaseURL("", req)
		if err != nil {
			t.Fatalf("ResolveOnboardingBaseURL: %v", err)
		}
		if got != "https://odea.local" {
			t.Fatalf("got %q, want %q", got, "https://odea.local")
		}
	})

	t.Run("rejects invalid host with unreadable_address", func(t *testing.T) {
		t.Parallel()
		req := httptest.NewRequest(http.MethodGet, "http://localhost/api/v3/installer", nil)
		req.Host = "bad host/path"

		_, err := ResolveOnboardingBaseURL("", req)
		var ref *domain.Refusal
		if !errors.As(err, &ref) || ref.Status != http.StatusBadRequest || ref.Code != apiv3.CodeUnreadableAddress {
			t.Fatalf("got err=%v, want 400 %s", err, apiv3.CodeUnreadableAddress)
		}
	})
}
