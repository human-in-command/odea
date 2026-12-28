package httpx

import (
	"fmt"
	"net/http"
	"strings"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

const catalogCacheControl = "private, no-cache"

func BuildCatalogResponse(cat *domain.ModelCatalog) apiv3.ModelCatalogResponse {
	return cat.ToAPIV3()
}

func CatalogETag(cat *domain.ModelCatalog) string {
	if cat == nil || cat.Version == "" {
		return ""
	}
	return fmt.Sprintf("%q", cat.Version)
}

func ETagMatches(ifNoneMatch, etag string) bool {
	if etag == "" {
		return false
	}
	header := strings.TrimSpace(ifNoneMatch)
	if header == "" {
		return false
	}
	if header == "*" {
		return true
	}
	target := strings.TrimPrefix(etag, "W/")
	for len(header) > 0 {
		token, rest := nextETagToken(header)
		if token != "" && strings.TrimPrefix(token, "W/") == target {
			return true
		}
		header = rest
	}
	return false
}

func nextETagToken(raw string) (string, string) {
	raw = strings.TrimSpace(raw)
	inQuotes := false
	escaped := false
	for i := 0; i < len(raw); i++ {
		char := raw[i]
		if escaped {
			escaped = false
			continue
		}
		if char == '\\' && inQuotes {
			escaped = true
			continue
		}
		if char == '"' {
			inQuotes = !inQuotes
			continue
		}
		if char == ',' && !inQuotes {
			return strings.TrimSpace(raw[:i]), strings.TrimSpace(raw[i+1:])
		}
	}
	return raw, ""
}

func WriteCatalogResponse(w http.ResponseWriter, r *http.Request, cat *domain.ModelCatalog) {
	etag := CatalogETag(cat)
	if etag != "" {
		w.Header().Set("ETag", etag)
	}
	w.Header().Set("Cache-Control", catalogCacheControl)
	if ETagMatches(r.Header.Get("If-None-Match"), etag) {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	WriteJSON(w, http.StatusOK, BuildCatalogResponse(cat))
}
