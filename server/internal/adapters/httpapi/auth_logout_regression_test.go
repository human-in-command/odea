package httpapi

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/ports"
)

func TestSetInterfaceCookie_HTTPSAndHTTP(t *testing.T) {
	exp := time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC)

	rec := httptest.NewRecorder()
	httpx.SetInterfaceCookie(rec, "tok-secure", exp)
	cookies := rec.Result().Cookies()
	if len(cookies) != 1 {
		t.Fatalf("expected 1 cookie, got %+v", cookies)
	}
	c := cookies[0]
	if c.Name != "__Host-odea_interface" || c.Value != "tok-secure" || !c.Secure || !c.HttpOnly || c.Path != "/" || c.SameSite != http.SameSiteLaxMode {
		t.Fatalf("unexpected interface cookie: %+v", c)
	}
}

func TestHandleUILogout_CSRFAndSecureHostCookieClear(t *testing.T) {
	rt := &Router{deps: Dependencies{Clock: ports.RealClock{}}}

	// Missing X-Odea-Interface header must be rejected with 403.
	recNoHdr := httptest.NewRecorder()
	reqNoHdr := httptest.NewRequest(http.MethodPost, "https://odea.example.com/api/v3/ui/logout", nil)
	rt.ui().HandleUILogout(recNoHdr, reqNoHdr)
	if recNoHdr.Code != http.StatusForbidden {
		t.Fatalf("expected 403 without X-Odea-Interface header, got %d", recNoHdr.Code)
	}

	// With X-Odea-Interface: 1, only __Host-odea_interface must be cleared with Secure=true.
	recOK := httptest.NewRecorder()
	reqOK := httptest.NewRequest(http.MethodPost, "https://odea.example.com/api/v3/ui/logout", nil)
	reqOK.Header.Set("X-Odea-Interface", "1")
	rt.ui().HandleUILogout(recOK, reqOK)
	if recOK.Code != http.StatusOK {
		t.Fatalf("expected 200 on logout, got %d", recOK.Code)
	}
	cookies := recOK.Result().Cookies()
	if len(cookies) != 1 {
		t.Fatalf("expected exactly 1 clear cookie, got %+v", cookies)
	}
	hostCookie := cookies[0]
	if hostCookie.Name != "__Host-odea_interface" || !hostCookie.Secure || !hostCookie.HttpOnly || hostCookie.Path != "/" || hostCookie.MaxAge >= 0 || hostCookie.SameSite != http.SameSiteLaxMode {
		t.Fatalf("expected __Host-odea_interface clear cookie with Secure=true and MaxAge<0, got %+v", hostCookie)
	}
}
