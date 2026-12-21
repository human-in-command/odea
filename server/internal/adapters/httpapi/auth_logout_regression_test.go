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

	// HTTP request sets odea_interface without Secure.
	recHTTP := httptest.NewRecorder()
	reqHTTP := httptest.NewRequest(http.MethodPost, "http://192.0.2.10:8080/api/v3/ui/login", nil)
	httpx.SetInterfaceCookie(recHTTP, reqHTTP, "tok-http", exp)
	cookiesHTTP := recHTTP.Result().Cookies()
	if len(cookiesHTTP) != 1 || cookiesHTTP[0].Name != "odea_interface" || cookiesHTTP[0].Secure {
		t.Fatalf("unexpected HTTP cookies: %+v", cookiesHTTP)
	}

	// HTTPS (via X-Forwarded-Proto) sets __Host-odea_interface with Secure=true.
	recHTTPS := httptest.NewRecorder()
	reqHTTPS := httptest.NewRequest(http.MethodPost, "http://odea.example.com/api/v3/ui/login", nil)
	reqHTTPS.Header.Set("X-Forwarded-Proto", "https")
	httpx.SetInterfaceCookie(recHTTPS, reqHTTPS, "tok-https", exp)
	cookiesHTTPS := recHTTPS.Result().Cookies()
	if len(cookiesHTTPS) != 1 || cookiesHTTPS[0].Name != "__Host-odea_interface" || !cookiesHTTPS[0].Secure || cookiesHTTPS[0].Path != "/" {
		t.Fatalf("unexpected HTTPS cookies: %+v", cookiesHTTPS)
	}
}

func TestHandleUILogout_CSRFAndSecureHostCookieClear(t *testing.T) {
	rt := &Router{deps: Dependencies{Clock: ports.RealClock{}}}

	// Missing X-Odea-Interface header must be rejected with 403.
	recNoHdr := httptest.NewRecorder()
	reqNoHdr := httptest.NewRequest(http.MethodPost, "https://odea.example.com/api/v3/ui/logout", nil)
	rt.handleUILogout(recNoHdr, reqNoHdr)
	if recNoHdr.Code != http.StatusForbidden {
		t.Fatalf("expected 403 without X-Odea-Interface header, got %d", recNoHdr.Code)
	}

	// With X-Odea-Interface: 1, __Host-odea_interface must be cleared with Secure=true.
	recOK := httptest.NewRecorder()
	reqOK := httptest.NewRequest(http.MethodPost, "https://odea.example.com/api/v3/ui/logout", nil)
	reqOK.Header.Set("X-Odea-Interface", "1")
	rt.handleUILogout(recOK, reqOK)
	if recOK.Code != http.StatusOK {
		t.Fatalf("expected 200 on logout, got %d", recOK.Code)
	}
	var hostCookie, plainCookie *http.Cookie
	for _, c := range recOK.Result().Cookies() {
		switch c.Name {
		case "__Host-odea_interface":
			hostCookie = c
		case "odea_interface":
			plainCookie = c
		}
	}
	if hostCookie == nil || !hostCookie.Secure || hostCookie.MaxAge >= 0 {
		t.Fatalf("expected __Host-odea_interface clear cookie with Secure=true and MaxAge<0, got %+v", hostCookie)
	}
	if plainCookie == nil || plainCookie.Secure || plainCookie.MaxAge >= 0 {
		t.Fatalf("expected odea_interface clear cookie with Secure=false and MaxAge<0, got %+v", plainCookie)
	}
}
