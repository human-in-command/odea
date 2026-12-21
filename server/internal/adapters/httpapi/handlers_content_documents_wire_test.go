package httpapi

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
		after := documentToJSON(doc, includeContent)
		before := struct {
			ID         int64                 `json:"id"`
			ThreadID   int64                 `json:"thread_id"`
			DeckID     *int64                `json:"deck_id"`
			Title      string                `json:"title"`
			Version    int                   `json:"version"`
			Author     actorIdentityResponse `json:"author"`
			Audience   string                `json:"audience"`
			Pinned     bool                  `json:"pinned"`
			PinnedAt   *string               `json:"pinned_at"`
			PinnedBy   *string               `json:"pinned_by"`
			CreatedAt  string                `json:"created_at"`
			ArchivedAt *string               `json:"archived_at"`
			ArchivedBy *string               `json:"archived_by"`
			SecretLike []any                 `json:"secret_like"`
			Content    *string               `json:"content,omitempty"`
		}{
			ID:         doc.ID,
			ThreadID:   doc.ThreadID,
			DeckID:     doc.DeckID,
			Title:      doc.Title,
			Version:    doc.Version,
			Author:     actorIdentityToJSON(doc.Author),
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
		assertSameWire(t, fmt.Sprintf("documentToJSON(includeContent=%v)", includeContent), before, after)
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

func TestDeckInboxItemToJSONCommentAndPinnedByUnchanged(t *testing.T) {
	t.Parallel()
	at := time.Date(2026, 12, 19, 10, 0, 0, 0, time.UTC)
	empty := ""
	decided := "decided"
	pinnedBy := "louis"

	for _, tc := range []struct {
		name     string
		comment  *string
		pinnedBy *string
	}{
		{"both_nil", nil, nil},
		{"both_empty", &empty, &empty},
		{"both_set", &decided, &pinnedBy},
	} {
		it := deckInboxItem{
			row: deckInboxRow{
				ID:            1,
				ThreadID:      2,
				ThreadSubject: "Sub",
				Title:         "Doc",
				Nature:        "read",
				Audience:      "human",
				DeckState:     "open",
				Round:         1,
				PinnedBy:      tc.pinnedBy,
				Author:        "agent",
				ThreadState:   "open",
				CreatedAt:     at,
			},
			state:      "open",
			comment:    tc.comment,
			activityAt: at,
		}
		after := it.toJSON()
		var bComment, bPinnedBy any
		if tc.comment != nil && *tc.comment != "" {
			bComment = *tc.comment
		}
		if tc.pinnedBy != nil && *tc.pinnedBy != "" {
			bPinnedBy = *tc.pinnedBy
		}
		before := struct {
			ID                   int64        `json:"id"`
			ThreadID             int64        `json:"thread_id"`
			ThreadSubject        string       `json:"thread_subject"`
			OriginThreadID       int64        `json:"origin_thread_id"`
			OriginThreadSubject  string       `json:"origin_thread_subject"`
			IsOrigin             bool         `json:"is_origin"`
			AccessMode           string       `json:"access_mode"`
			AttachedThreads      any          `json:"attached_threads"`
			AttachedCount        int          `json:"attached_count"`
			Title                string       `json:"title"`
			Nature               string       `json:"nature"`
			Audience             string       `json:"audience"`
			DeckState            string       `json:"deck_state"`
			Round                int          `json:"round"`
			ToReview             int          `json:"to_review"`
			Blocks               int          `json:"blocks"`
			ActivityAt           string       `json:"activity_at"`
			SeenAt               any          `json:"seen_at"`
			News                 deckNewsJSON `json:"news"`
			State                string       `json:"state"`
			Comment              any          `json:"comment"`
			OpenedAt             any          `json:"opened_at"`
			FiledAt              any          `json:"filed_at"`
			ArchivedAt           any          `json:"archived_at"`
			Pinned               bool         `json:"pinned"`
			PinnedAt             any          `json:"pinned_at"`
			PinnedBy             any          `json:"pinned_by"`
			Author               string       `json:"author"`
			AuthorRole           any          `json:"author_role"`
			ThreadState          string       `json:"thread_state"`
			CreatedAt            string       `json:"created_at"`
			VersionMax           int          `json:"version_max"`
			Resuming             bool         `json:"resuming"`
			PreviewAttachmentIDs []int64      `json:"preview_attachment_ids"`
			Excerpt              string       `json:"excerpt"`
			HasImages            bool         `json:"has_images"`
			HasText              bool         `json:"has_text"`
			HasFiles             bool         `json:"has_files"`
			Spaces               *[]string    `json:"spaces,omitempty"`
			AllSpaces            *bool        `json:"all_spaces,omitempty"`
			ContextProjects      *[]string    `json:"context_projects,omitempty"`
		}{
			ID:                   after.ID,
			ThreadID:             after.ThreadID,
			ThreadSubject:        after.ThreadSubject,
			OriginThreadID:       after.OriginThreadID,
			OriginThreadSubject:  after.OriginThreadSubject,
			IsOrigin:             after.IsOrigin,
			AccessMode:           string(after.AccessMode),
			AttachedThreads:      after.AttachedThreads,
			AttachedCount:        after.AttachedCount,
			Title:                after.Title,
			Nature:               string(after.Nature),
			Audience:             string(after.Audience),
			DeckState:            after.DeckState,
			Round:                after.Round,
			ToReview:             after.ToReview,
			Blocks:               after.Blocks,
			ActivityAt:           after.ActivityAt,
			SeenAt:               after.SeenAt,
			News:                 after.News,
			State:                string(after.State),
			Comment:              bComment,
			OpenedAt:             after.OpenedAt,
			FiledAt:              after.FiledAt,
			ArchivedAt:           after.ArchivedAt,
			Pinned:               after.Pinned,
			PinnedAt:             after.PinnedAt,
			PinnedBy:             bPinnedBy,
			Author:               after.Author,
			AuthorRole:           after.AuthorRole,
			ThreadState:          string(after.ThreadState),
			CreatedAt:            after.CreatedAt,
			VersionMax:           after.VersionMax,
			Resuming:             after.Resuming,
			PreviewAttachmentIDs: after.PreviewAttachmentIDs,
			Excerpt:              after.Excerpt,
			HasImages:            after.HasImages,
			HasText:              after.HasText,
			HasFiles:             after.HasFiles,
			Spaces:               after.Spaces,
			AllSpaces:            after.AllSpaces,
			ContextProjects:      after.ContextProjects,
		}
		assertSameWire(t, "deckInboxItem.toJSON/"+tc.name, before, after)
	}
}
