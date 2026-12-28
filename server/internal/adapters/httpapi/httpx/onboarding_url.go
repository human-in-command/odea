package httpx

import (
	"html"
	"net/http"
	"strings"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

func FirstForwardedValue(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if first, _, ok := strings.Cut(trimmed, ","); ok {
		return strings.TrimSpace(first)
	}
	return trimmed
}

func isValidOnboardingBaseURL(raw string) bool {
	rest, ok := strings.CutPrefix(raw, "https://")
	if !ok {
		rest, ok = strings.CutPrefix(raw, "http://")
	}
	if !ok || rest == "" {
		return false
	}
	host := rest
	if hostPart, port, hasColon := strings.Cut(rest, ":"); hasColon {
		if len(port) < 1 || len(port) > 5 {
			return false
		}
		for idx := 0; idx < len(port); idx++ {
			if port[idx] < '0' || port[idx] > '9' {
				return false
			}
		}
		host = hostPart
	}
	if host == "" {
		return false
	}
	for idx := 0; idx < len(host); idx++ {
		ch := host[idx]
		isAlphaNum := (ch >= 'A' && ch <= 'Z') || (ch >= 'a' && ch <= 'z') || (ch >= '0' && ch <= '9')
		if !isAlphaNum && ch != '.' && ch != '-' {
			return false
		}
	}
	return true
}

func ResolveOnboardingBaseURL(publicURL string, req *http.Request) (string, error) {
	if origin, ok := domain.PublicOrigin(publicURL); ok && isValidOnboardingBaseURL(origin) {
		return html.EscapeString(origin), nil
	}
	scheme := "http"
	if req != nil && req.TLS != nil {
		scheme = "https"
	}
	host := ""
	if req != nil {
		host = strings.TrimSpace(req.Host)
	}
	if IsTrustedProxyPeer(req) {
		xfp := FirstForwardedValue(req.Header.Get("X-Forwarded-Proto"))
		if strings.EqualFold(xfp, "https") {
			scheme = "https"
		} else if strings.EqualFold(xfp, "http") {
			scheme = "http"
		}
		if xfh := FirstForwardedValue(req.Header.Get("X-Forwarded-Host")); xfh != "" {
			host = xfh
		}
	}
	base := strings.TrimRight(scheme+"://"+host, "/")
	if !isValidOnboardingBaseURL(base) {
		return "", domain.NewRefusal(
			http.StatusBadRequest,
			apiv3.CodeUnreadableAddress,
			"The instance address cannot be used in a script.",
			"Reach Odea by its hostname or IP address, e.g. https://odea.example.com or http://localhost:7820.",
		)
	}
	return html.EscapeString(base), nil
}
