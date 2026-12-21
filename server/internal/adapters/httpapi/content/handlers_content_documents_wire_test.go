package content

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

// The tests in this file prove that the typed responses, system events and
// helpers of the documents batch write the exact same JSON bytes and outputs as
// the untyped maps they replaced.

func TestDeckVisitAndDocumentWireUnchanged(t *testing.T) {
	t.Parallel()
	at := time.Date(2026, 12, 19, 10, 0, 0, 123, time.UTC)

	visitAfter := deckVisitResponse{
		OK:     true,
		SeenAt: at.Format(time.RFC3339Nano),
	}
	visitBefore := struct {
		OK     bool   `json:"ok"`
		SeenAt string `json:"seen_at"`
		News   any    `json:"news"`
	}{
		OK:     true,
		SeenAt: at.Format(time.RFC3339Nano),
	}
	assertSameWire(t, "deckVisitResponse", visitBefore, visitAfter)

	deckID := int64(42)
	pinnedBy := "louis"
	content := "Body with <tag> & ampersand"
	doc := domain.Document{
		ID:        7,
		ThreadID:  11,
		DeckID:    &deckID,
		Title:     "Spec <v1> & notes",
		Version:   2,
		Author:    goldenAuthor(),
		Audience:  "human",
		PinnedAt:  &at,
		PinnedBy:  pinnedBy,
		CreatedAt: at,
		Content:   content,
	}

	for _, includeContent := range []bool{false, true} {
		after := DocumentToJSON(doc, includeContent)
		before := struct {
			ID         int64                       `json:"id"`
			ThreadID   int64                       `json:"thread_id"`
			DeckID     *int64                      `json:"deck_id"`
			Title      string                      `json:"title"`
			Version    int                         `json:"version"`
			Author     httpx.ActorIdentityResponse `json:"author"`
			Audience   string                      `json:"audience"`
			Pinned     bool                        `json:"pinned"`
			PinnedAt   *string                     `json:"pinned_at"`
			PinnedBy   *string                     `json:"pinned_by"`
			CreatedAt  string                      `json:"created_at"`
			ArchivedAt *string                     `json:"archived_at"`
			ArchivedBy *string                     `json:"archived_by"`
			SecretLike []any                       `json:"secret_like"`
			Content    *string                     `json:"content,omitempty"`
		}{
			ID:         doc.ID,
			ThreadID:   doc.ThreadID,
			DeckID:     doc.DeckID,
			Title:      doc.Title,
			Version:    doc.Version,
			Author:     httpx.ActorIdentityToJSON(doc.Author),
			Audience:   doc.Audience,
			Pinned:     doc.PinnedAt != nil,
			PinnedAt:   httpx.OptionalTimeString(doc.PinnedAt),
			PinnedBy:   httpx.OptionalString(doc.PinnedBy),
			CreatedAt:  doc.CreatedAt.UTC().Format(time.RFC3339Nano),
			ArchivedAt: httpx.OptionalTimeString(doc.ArchivedAt),
			ArchivedBy: httpx.OptionalString(doc.ArchivedBy),
			SecretLike: []any{},
		}
		if includeContent {
			c := doc.Content
			before.Content = &c
		}
		assertSameWire(t, fmt.Sprintf("DocumentToJSON(includeContent=%v)", includeContent), before, after)
	}
}

func formerRemarkAnchorSuffix(anchor []byte) string {
	if len(anchor) == 0 {
		return ""
	}
	var anchorMap map[string]any
	if json.Unmarshal(anchor, &anchorMap) != nil {
		return ""
	}
	if q, ok := anchorMap["quote"].(string); ok && strings.TrimSpace(q) != "" {
		return fmt.Sprintf(" (\"*%s*\")", truncateText(q, 70))
	}
	if q, ok := anchorMap["citation"].(string); ok && strings.TrimSpace(q) != "" {
		return fmt.Sprintf(" (\"*%s*\")", truncateText(q, 70))
	}
	return ""
}

func TestRemarkAnchorSuffixUnchanged(t *testing.T) {
	t.Parallel()
	cases := []string{
		"", "null", "[]", "not-json", "{}",
		`{"quote":"a <b>&</b> c"}`,
		`{"Quote":"upper"}`,
		`{"quote":123,"citation":"fallback <q>"}`,
		`{"quote":null,"citation":"   "}`,
		`{"other":"x"}`,
	}
	for _, raw := range cases {
		if b, a := formerRemarkAnchorSuffix([]byte(raw)), remarkAnchorSuffix([]byte(raw)); b != a {
			t.Errorf("anchor %q: before=%q after=%q", raw, b, a)
		}
	}
}

func TestStaleBlockVersionRefusalUnchanged(t *testing.T) {
	t.Parallel()
	at := time.Date(2026, 12, 19, 10, 0, 0, 123, time.UTC)
	before := domain.Conflict(
		apiv3.CodeStaleVersion,
		"Block version mismatch.",
		"Reload the block and retry with its current version.",
	).WithDetails(map[string]any{
		"current_version": 4,
		"current_by":      "louis@sentinel",
		"current_at":      at.UTC().Format(time.RFC3339Nano),
	})
	after := domain.StaleBlockVersion(4, "louis@sentinel", at)
	bStatus, bResp := domain.ToErrorResponse(before)
	aStatus, aResp := domain.ToErrorResponse(after)
	if bStatus != aStatus {
		t.Fatalf("status mismatch: before=%d after=%d", bStatus, aStatus)
	}
	assertSameWire(t, "StaleBlockVersion", bResp, aResp)
}
