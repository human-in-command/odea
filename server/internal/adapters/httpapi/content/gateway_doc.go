package content

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"html"
	"net/http"
	"strings"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

//go:embed gateway_doc.md
var gatewayDocTemplate string

func (h *Handler) registerGatewayDocRoutes(mux *http.ServeMux) {
	// In Go's net/http ServeMux, a GET pattern matches both GET and HEAD.
	mux.HandleFunc("GET /gateway/doc", h.handleGatewayDoc)
	mux.HandleFunc("GET /gateway/doc.md", h.handleGatewayDocMarkdown)
	mux.HandleFunc("GET /passerelle/doc", h.handleGatewayDoc)
	mux.HandleFunc("GET /passerelle/doc.md", h.handleGatewayDocMarkdown)
}

// The address handed to a guest: the configured public address when there is one, else the
// request's address.
func (h *Handler) entryBaseURL(r *http.Request) string {
	host := ""
	if r != nil {
		host = r.Host
	}
	return domain.EntryBaseURL(h.deps.PublicURL, httpx.IsHTTPSRequest(r), host)
}

func wantsHTMLDoc(r *http.Request) bool {
	if r == nil {
		return false
	}
	accept := strings.ToLower(strings.TrimSpace(r.Header.Get("Accept")))
	if accept == "" {
		return false
	}
	if strings.Contains(accept, "text/markdown") || strings.Contains(accept, "text/x-markdown") {
		return false
	}
	return strings.Contains(accept, "text/html")
}

func (h *Handler) handleGatewayDocMarkdown(w http.ResponseWriter, r *http.Request) {
	md := renderGatewayDocMarkdown(h.entryBaseURL(r))
	w.Header().Set("Content-Type", "text/markdown; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("X-Robots-Tag", "noindex, nofollow")
	w.WriteHeader(http.StatusOK)
	if r.Method == http.MethodHead {
		return
	}
	_, _ = w.Write([]byte(md))
}

func (h *Handler) handleGatewayDoc(w http.ResponseWriter, r *http.Request) {
	baseURL := h.entryBaseURL(r)
	md := renderGatewayDocMarkdown(baseURL)
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("X-Robots-Tag", "noindex, nofollow")
	w.Header().Set("Vary", "Accept")

	if wantsHTMLDoc(r) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.WriteHeader(http.StatusOK)
		if r.Method == http.MethodHead {
			return
		}
		_, _ = w.Write([]byte(renderGatewayDocHTML(baseURL, md)))
		return
	}

	w.Header().Set("Content-Type", "text/markdown; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	if r.Method == http.MethodHead {
		return
	}
	_, _ = w.Write([]byte(md))
}

func renderGatewayDocHTML(baseURL, markdown string) string {
	mdURL := html.EscapeString(baseURL + "/gateway/doc.md")
	escapedMD := html.EscapeString(markdown)
	return fmt.Sprintf(`<!doctype html>
<html lang="en">
<head>
  <meta charset="utf-8">
  <meta name="viewport" content="width=device-width, initial-scale=1">
  <meta name="robots" content="noindex, nofollow">
  <title>Odea Guest Gateway API Guide</title>
  <style>
    :root { color-scheme: light dark; }
    body { font-family: system-ui, -apple-system, sans-serif; max-width: 56rem; margin: 2rem auto; padding: 0 1.25rem; line-height: 1.55; }
    header { display: flex; justify-content: space-between; align-items: baseline; gap: 1rem; border-bottom: 1px solid color-mix(in srgb, currentColor 18%%, transparent); padding-bottom: 0.75rem; margin-bottom: 1.25rem; }
    a { color: inherit; }
    pre { white-space: pre-wrap; word-break: break-word; font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace; font-size: 0.92rem; background: color-mix(in srgb, currentColor 6%%, transparent); padding: 1.25rem; border-radius: 0.5rem; overflow-x: auto; }
  </style>
</head>
<body>
  <header>
    <strong>Odea Guest Gateway API</strong>
    <a href="%s">Raw Markdown (/gateway/doc.md)</a>
  </header>
  <pre>%s</pre>
</body>
</html>
`, mdURL, escapedMD)
}

func renderGatewayDocMarkdown(baseURL string) string {
	base := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if base == "" {
		base = "https://odea.example"
	}
	return strings.NewReplacer("{{base}}", base, "{{error_example}}", gatewayErrorExample()).Replace(gatewayDocTemplate)
}

// Marshalled from apiv3.ErrorResponse, so the guide cannot drift from the wire shape.
func gatewayErrorExample() string {
	env := apiv3.NewErrorResponse(
		apiv3.CodeInvalidField,
		"The message is empty.",
		"Send a message of 1 to 32,000 characters.",
	)
	b, err := json.MarshalIndent(env, "", "  ")
	if err != nil {
		return "{}"
	}
	return string(b)
}
