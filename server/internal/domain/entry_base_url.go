package domain

import (
	"net/url"
	"strconv"
	"strings"
)

const fallbackEntryHost = "odea.example"

// A mistyped public address is ignored, so it never produces a broken link: the request address is used instead.
func EntryBaseURL(publicURL string, requestSecure bool, requestHost string) string {
	if origin, ok := PublicOrigin(publicURL); ok {
		return origin
	}
	scheme := "http"
	if requestSecure {
		scheme = "https"
	}
	host := strings.TrimSpace(requestHost)
	if host == "" {
		host = fallbackEntryHost
	}
	return scheme + "://" + host
}

func PublicOrigin(raw string) (string, bool) {
	raw = strings.TrimRight(strings.TrimSpace(raw), "/")
	if raw == "" {
		return "", false
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || u.Hostname() == "" {
		return "", false
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" {
		return "", false
	}
	if u.User != nil || u.Path != "" || u.RawQuery != "" || u.Fragment != "" || u.Opaque != "" {
		return "", false
	}
	if !validOriginPort(u) {
		return "", false
	}
	return scheme + "://" + strings.ToLower(u.Host), true
}

func validOriginPort(u *url.URL) bool {
	if strings.HasSuffix(u.Host, ":") {
		return false
	}
	port := u.Port()
	if port == "" {
		return true
	}
	n, err := strconv.Atoi(port)
	return err == nil && n >= 1 && n <= 65535
}
