package ui

import (
	"bytes"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

func TestParseUniqueDocumentIDsBodyLimit(t *testing.T) {
	t.Parallel()

	oversized := `{"ids":[1],"pad":"` + strings.Repeat("a", int(httpx.DefaultMaxJSONBytes)) + `"}`
	req := httptest.NewRequest(http.MethodPost, "/api/v3/ui/documents/file", bytes.NewBufferString(oversized))
	rec := httptest.NewRecorder()

	_, err := parseUniqueDocumentIDs(rec, req)
	var ref *domain.Refusal
	if !errors.As(err, &ref) {
		t.Fatalf("got err=%v, want *domain.Refusal", err)
	}
	if ref.Status != http.StatusRequestEntityTooLarge || ref.Code != apiv3.CodeAttachmentTooLarge {
		t.Fatalf("got status=%d code=%q, want 413 %q", ref.Status, ref.Code, apiv3.CodeAttachmentTooLarge)
	}
}
