package gitremote

import (
	"net/url"
	"strings"
)

func Parse(raw string) (host, path string, ok bool) {
	text := strings.TrimSpace(raw)
	if text == "" {
		return "", "", false
	}
	if strings.HasPrefix(text, "/") || strings.HasPrefix(text, "~") || strings.HasPrefix(text, ".") {
		return "", "", false
	}
	if isDrivePath(text) {
		return "", "", false
	}

	if strings.Contains(text, "://") {
		parsed, err := url.Parse(text)
		if err != nil || strings.EqualFold(parsed.Scheme, "file") {
			return "", "", false
		}
		host = parsed.Hostname()
		path = parsed.Path
	} else if h, p, isSCP := parseSCP(text); isSCP {
		host = h
		path = p
	} else if idx := strings.IndexByte(text, '/'); idx > 0 {
		first, rest := text[:idx], text[idx+1:]
		if strings.ContainsAny(first, ".:") {
			if at := strings.LastIndexByte(first, '@'); at >= 0 {
				first = first[at+1:]
			}
			host = stripHostPort(first)
			path = rest
		}
	}

	host = strings.TrimRight(strings.ToLower(strings.TrimSpace(host)), ".")
	cleanPath := cleanRemotePath(path)
	if host == "" || cleanPath == "" {
		return "", "", false
	}
	return host, cleanPath, true
}

func Key(host, path string) string {
	return host + "/" + path
}

func Normalize(raw string) string {
	host, path, ok := Parse(raw)
	if !ok {
		return ""
	}
	return Key(host, path)
}

func isDrivePath(text string) bool {
	if len(text) < 2 || text[1] != ':' {
		return false
	}
	c := text[0]
	if (c < 'a' || c > 'z') && (c < 'A' || c > 'Z') {
		return false
	}
	return len(text) == 2 || text[2] == '\\' || text[2] == '/'
}

func parseSCP(text string) (host, path string, ok bool) {
	colon := strings.IndexByte(text, ':')
	if colon <= 0 || colon >= len(text)-1 {
		return "", "", false
	}
	before := text[:colon]
	after := text[colon+1:]
	if strings.ContainsAny(before, "/\\ \t") || strings.ContainsAny(after, " \t") {
		return "", "", false
	}
	if at := strings.LastIndexByte(before, '@'); at >= 0 {
		before = before[at+1:]
	}
	if before == "" {
		return "", "", false
	}
	return before, after, true
}

func stripHostPort(hostPort string) string {
	if strings.HasPrefix(hostPort, "[") {
		if end := strings.IndexByte(hostPort, ']'); end > 1 {
			return hostPort[1:end]
		}
	}
	if c := strings.IndexByte(hostPort, ':'); c >= 0 {
		return hostPort[:c]
	}
	return hostPort
}

func cleanRemotePath(rawPath string) string {
	rawPath = strings.ReplaceAll(strings.TrimSpace(rawPath), "\\", "/")
	parts := strings.Split(rawPath, "/")
	var kept []string
	for _, part := range parts {
		if part != "" {
			kept = append(kept, part)
		}
	}
	joined := strings.Join(kept, "/")
	if strings.HasSuffix(strings.ToLower(joined), ".git") {
		joined = joined[:len(joined)-4]
	}
	joined = strings.Trim(joined, "/")
	return strings.ToLower(joined)
}
