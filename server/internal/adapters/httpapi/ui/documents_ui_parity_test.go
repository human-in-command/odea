package ui

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
)

func strPtr(s string) *string        { return &s }
func timePtr(t time.Time) *time.Time { return &t }

func readerOfRow(row DeckInboxRow, news DeckNews, now time.Time) domain.DeckReader {
	return domain.DeckReaderOf(DeckInboxItem{row: row, news: news}.readerInput(), now)
}

func readerWithComment(comment *string) domain.DeckReader {
	reader := domain.DeckReader{Inbox: domain.ForYouItemStateOpen}
	if comment != nil {
		reader.Filing = domain.DeckInboxComment(*comment)
	}
	return reader
}

func TestInboxStateOfARow(t *testing.T) {
	now := time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)
	opened := now.Add(-2 * time.Hour)
	filed := now.Add(-1 * time.Hour)
	readyAfterFiled := now.Add(-30 * time.Minute)
	readyBeforeFiled := now.Add(-90 * time.Minute)
	closedOld := now.Add(-5 * 24 * time.Hour)
	closedRecent := now.Add(-12 * time.Hour)
	dismissedAfter := closedOld.Add(time.Hour)
	dismissedBefore := closedOld.Add(-time.Hour)

	tests := []struct {
		name        string
		row         DeckInboxRow
		news        DeckNews
		wantState   string
		wantComment string
	}{
		{
			name:      "never opened on open thread is new",
			row:       DeckInboxRow{Audience: "human", ThreadState: "open"},
			news:      DeckNews{Added: 2},
			wantState: "new",
		},
		{
			name:      "opened with no news is open",
			row:       DeckInboxRow{Audience: "human", ThreadState: "open", OpenedAt: &opened},
			news:      DeckNews{},
			wantState: "open",
		},
		{
			name:      "opened with news is modified",
			row:       DeckInboxRow{Audience: "human", ThreadState: "open", OpenedAt: &opened},
			news:      DeckNews{Modified: 1},
			wantState: "modified",
		},
		{
			name:        "filed explicitly with no news stays filed with comment",
			row:         DeckInboxRow{Audience: "human", ThreadState: "open", OpenedAt: &opened, FiledAt: &filed, FiledComment: strPtr("read")},
			news:        DeckNews{},
			wantState:   "filed",
			wantComment: "read",
		},
		{
			name:        "filed unopened stays filed with unopened comment",
			row:         DeckInboxRow{Audience: "human", ThreadState: "open", FiledAt: &filed, FiledComment: strPtr("unopened")},
			news:        DeckNews{},
			wantState:   "filed",
			wantComment: "unopened",
		},
		{
			name:      "filed document with new activity comes back as modified",
			row:       DeckInboxRow{Audience: "human", ThreadState: "open", OpenedAt: &opened, FiledAt: &filed, FiledComment: strPtr("read")},
			news:      DeckNews{Replies: 1},
			wantState: "modified",
		},
		{
			name:      "filed deck re-delivered as ready after filed_at comes back as modified",
			row:       DeckInboxRow{Audience: "human", ThreadState: "open", DeckState: "ready", ReadyAt: &readyAfterFiled, OpenedAt: &opened, FiledAt: &filed, FiledComment: strPtr("decided")},
			news:      DeckNews{},
			wantState: "modified",
		},
		{
			name:        "filed deck with ready_at before filed_at stays filed",
			row:         DeckInboxRow{Audience: "human", ThreadState: "open", DeckState: "ready", ReadyAt: &readyBeforeFiled, OpenedAt: &opened, FiledAt: &filed, FiledComment: strPtr("decided")},
			news:        DeckNews{},
			wantState:   "filed",
			wantComment: "decided",
		},
		{
			name:        "filed reviewed deck stays filed even if ready_at is after filed_at",
			row:         DeckInboxRow{Audience: "human", ThreadState: "open", DeckState: "reviewed", ReadyAt: &readyAfterFiled, OpenedAt: &opened, FiledAt: &filed, FiledComment: strPtr("decided")},
			news:        DeckNews{},
			wantState:   "filed",
			wantComment: "decided",
		},
		{
			name:        "human document in thread closed over 3 days ago is auto-filed",
			row:         DeckInboxRow{Audience: "human", ThreadState: "closed", ThreadClosedAt: &closedOld},
			news:        DeckNews{Added: 3},
			wantState:   "filed",
			wantComment: "automatic",
		},
		{
			name:      "human document in thread closed under 3 days ago is not auto-filed",
			row:       DeckInboxRow{Audience: "human", ThreadState: "closed", ThreadClosedAt: &closedRecent},
			news:      DeckNews{},
			wantState: "new",
		},
		{
			name:      "agent note in old closed thread is not auto-filed",
			row:       DeckInboxRow{Audience: "agents", ThreadState: "closed", ThreadClosedAt: &closedOld},
			news:      DeckNews{},
			wantState: "new",
		},
		{
			name:      "dismissed after close prevents auto-filing",
			row:       DeckInboxRow{Audience: "human", ThreadState: "closed", ThreadClosedAt: &closedOld, DismissedAt: &dismissedAfter},
			news:      DeckNews{},
			wantState: "new",
		},
		{
			name:        "dismissed before close still auto-files",
			row:         DeckInboxRow{Audience: "human", ThreadState: "closed", ThreadClosedAt: &closedOld, DismissedAt: &dismissedBefore},
			news:        DeckNews{},
			wantState:   "filed",
			wantComment: "automatic",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			reader := readerOfRow(tc.row, tc.news, now)
			gotState := string(reader.Inbox)
			if gotState != tc.wantState {
				t.Fatalf("state = %q, want %q", gotState, tc.wantState)
			}
			gotCommentStr := string(reader.Filing)
			if gotCommentStr != tc.wantComment {
				t.Fatalf("comment = %q, want %q", gotCommentStr, tc.wantComment)
			}
		})
	}
}

func TestKeepDeckViewAndCountViews(t *testing.T) {
	now := time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)
	items := []DeckInboxItem{
		{row: DeckInboxRow{ID: 1, Nature: "read", Audience: "human"}, reader: domain.DeckReader{Inbox: "new", State: domain.DeckReaderToRead, Unread: true}},
		{row: DeckInboxRow{ID: 2, Nature: "read", Audience: "human"}, reader: domain.DeckReader{Inbox: "open", State: domain.DeckReaderToRead}},
		{row: DeckInboxRow{ID: 3, Nature: "decide", Audience: "human"}, turn: domain.DeckTurnHuman, reader: domain.DeckReader{Inbox: "new", State: domain.DeckReaderToAnswer, Unread: true}},
		{row: DeckInboxRow{ID: 4, Nature: "read", Audience: "agents"}, reader: domain.DeckReader{Inbox: "new", State: domain.DeckReaderToRead, Unread: true}},
		{row: DeckInboxRow{ID: 5, Nature: "read", Audience: "human"}, reader: domain.DeckReader{Filing: "read", Inbox: "filed", State: domain.DeckReaderFiled}},
		{row: DeckInboxRow{ID: 6, Nature: "decide", Audience: "human"}, reader: domain.DeckReader{Filing: "decided", Inbox: "filed", State: domain.DeckReaderFiled}},
		{row: DeckInboxRow{ID: 7, Nature: "read", Audience: "human", ArchivedAt: timePtr(now)}, reader: domain.DeckReader{Inbox: "new", State: domain.DeckReaderToRead, Unread: true}},
	}

	counts := countDeckViews(items)
	// Item 3 waits for the human, so it is in For me too: 1, 2 and 3.
	if counts.ForMe != 3 {
		t.Fatalf("counts.ForMe = %d, want 3", counts.ForMe)
	}
	if counts.ToDecide != 1 {
		t.Fatalf("counts.ToDecide = %d, want 1", counts.ToDecide)
	}
	if counts.Notes != 1 {
		t.Fatalf("counts.Notes = %d, want 1", counts.Notes)
	}
	if counts.Filed != 2 {
		t.Fatalf("counts.Filed = %d, want 2", counts.Filed)
	}
	if counts.Archived != 1 {
		t.Fatalf("counts.Archived = %d, want 1", counts.Archived)
	}
	// Only live human items with state == "new" (IDs 1 and 3; excludes open, notes, filed, archived).
	if counts.New != 2 {
		t.Fatalf("counts.New = %d, want 2", counts.New)
	}

	// Default empty view excludes filed and archived.
	liveUnfiled := 0
	liveAll := 0
	for _, it := range items {
		if keepDeckView(it, "") {
			liveUnfiled++
		}
		if keepDeckView(it, "all") {
			liveAll++
		}
	}
	if liveUnfiled != 4 {
		t.Fatalf("empty view kept %d items, want 4", liveUnfiled)
	}
	if liveAll != 6 {
		t.Fatalf("all view kept %d items, want 6", liveAll)
	}
}

func TestKeepDeckFiltersAndSorting(t *testing.T) {
	loc, err := time.LoadLocation("Europe/Paris")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 2, 10, 0, 0, 0, loc)
	yesterday := time.Date(2026, 12, 1, 22, 30, 0, 0, loc)
	twoDaysAgo := time.Date(2026, 11, 30, 15, 0, 0, 0, loc)

	a := DeckInboxItem{
		row:        DeckInboxRow{ID: 10, Nature: "decide"},
		toReview:   2,
		news:       DeckNews{Added: 1},
		activityAt: yesterday,
		turn:       domain.DeckTurnHuman,
		reader:     domain.DeckReader{State: domain.DeckReaderToAnswer},
	}
	b := DeckInboxItem{
		row:        DeckInboxRow{ID: 20, Nature: "decide"},
		toReview:   0,
		news:       DeckNews{},
		activityAt: yesterday,
	}
	c := DeckInboxItem{
		row:        DeckInboxRow{ID: 30, Nature: "read"},
		toReview:   1,
		news:       DeckNews{Modified: 1},
		activityAt: twoDaysAgo,
	}

	if !keepDeckFilters(a, now, true, true, true, loc) {
		t.Fatalf("expected item a to match all filters")
	}
	if keepDeckFilters(b, now, true, false, false, loc) {
		t.Fatalf("expected item b with to_review=0 to fail to_decide filter")
	}
	if keepDeckFilters(c, now, true, false, false, loc) {
		t.Fatalf("expected read item c to fail to_decide filter")
	}
	if keepDeckFilters(c, now, false, true, true, loc) {
		t.Fatalf("expected item from two days ago to fail yesterday filter")
	}

	list := []DeckInboxItem{c, a, b}
	sortDeckInboxItems(list)
	if list[0].row.ID != 20 || list[1].row.ID != 10 || list[2].row.ID != 30 {
		t.Fatalf("unexpected sort order: got [%d, %d, %d], want [20, 10, 30]",
			list[0].row.ID, list[1].row.ID, list[2].row.ID)
	}
}

func TestParseOffsetCursor(t *testing.T) {
	if n, err := parseOffsetCursor(""); err != nil || n != 0 {
		t.Fatalf("empty cursor = (%d, %v), want (0, nil)", n, err)
	}
	if n, err := parseOffsetCursor("o40"); err != nil || n != 40 {
		t.Fatalf("o40 cursor = (%d, %v), want (40, nil)", n, err)
	}
	if n, err := parseOffsetCursor("15"); err != nil || n != 15 {
		t.Fatalf("15 cursor = (%d, %v), want (15, nil)", n, err)
	}
	if _, err := parseOffsetCursor("bad"); err == nil {
		t.Fatalf("expected error for malformed cursor")
	}
}

func TestUIListDocumentsHandlerValidation(t *testing.T) {
	h := NewHandler(Deps{})
	operatorActor := domain.Actor{Kind: domain.ActorOperator, UserID: 1}
	withOp := func(req *http.Request) *http.Request {
		return req.WithContext(context.WithValue(req.Context(), httpx.ActorContextKey{}, operatorActor))
	}

	req := withOp(httptest.NewRequest(http.MethodGet, "/api/v3/ui/documents?view=bogus", nil))
	rec := httptest.NewRecorder()
	h.HandleUIListDocumentsParity(rec, req)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("unknown view status = %d, want 422", rec.Code)
	}

	req = withOp(httptest.NewRequest(http.MethodGet, "/api/v3/ui/documents?after=invalid", nil))
	rec = httptest.NewRecorder()
	h.HandleUIListDocumentsParity(rec, req)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("invalid cursor status = %d, want 422", rec.Code)
	}

	req = withOp(httptest.NewRequest(http.MethodGet, "/api/v3/ui/documents?view=for_me&limit=1", nil))
	rec = httptest.NewRecorder()
	h.HandleUIListDocumentsParity(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("valid empty-db request status = %d, want 200", rec.Code)
	}
	var payload map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	counts, ok := payload["counts"].(map[string]any)
	if !ok {
		t.Fatalf("missing counts object in response")
	}
	for _, k := range []string{"for_me", "to_decide", "notes", "filed", "archived", "new"} {
		if _, exists := counts[k]; !exists {
			t.Fatalf("missing count key %q", k)
		}
	}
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
		it := DeckInboxItem{
			row: DeckInboxRow{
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
			reader:     readerWithComment(tc.comment),
			activityAt: at,
		}
		after := it.ToJSON()
		var bComment, bPinnedBy any
		if tc.comment != nil && *tc.comment != "" {
			bComment = *tc.comment
		}
		if tc.pinnedBy != nil && *tc.pinnedBy != "" {
			bPinnedBy = *tc.pinnedBy
		}
		before := struct {
			ID                   int64              `json:"id"`
			ThreadID             int64              `json:"thread_id"`
			ThreadSubject        string             `json:"thread_subject"`
			OriginThreadID       int64              `json:"origin_thread_id"`
			OriginThreadSubject  string             `json:"origin_thread_subject"`
			IsOrigin             bool               `json:"is_origin"`
			AccessMode           string             `json:"access_mode"`
			AttachedThreads      any                `json:"attached_threads"`
			AttachedCount        int                `json:"attached_count"`
			Title                string             `json:"title"`
			Nature               string             `json:"nature"`
			Audience             string             `json:"audience"`
			DeckState            string             `json:"deck_state"`
			Round                int                `json:"round"`
			ToReview             int                `json:"to_review"`
			Blocks               int                `json:"blocks"`
			ActivityAt           string             `json:"activity_at"`
			SeenAt               any                `json:"seen_at"`
			News                 httpx.DeckNewsJSON `json:"news"`
			State                string             `json:"state"`
			Comment              any                `json:"comment"`
			OpenedAt             any                `json:"opened_at"`
			FiledAt              any                `json:"filed_at"`
			ArchivedAt           any                `json:"archived_at"`
			Pinned               bool               `json:"pinned"`
			PinnedAt             any                `json:"pinned_at"`
			PinnedBy             any                `json:"pinned_by"`
			Author               string             `json:"author"`
			AuthorRole           any                `json:"author_role"`
			ThreadState          string             `json:"thread_state"`
			CreatedAt            string             `json:"created_at"`
			VersionMax           int                `json:"version_max"`
			Resuming             bool               `json:"resuming"`
			Turn                 string             `json:"turn"`
			Question             *string            `json:"question"`
			Decisions            int                `json:"decisions"`
			ReadyAt              *string            `json:"ready_at"`
			PreviewAttachmentIDs []int64            `json:"preview_attachment_ids"`
			Excerpt              string             `json:"excerpt"`
			HasImages            bool               `json:"has_images"`
			HasText              bool               `json:"has_text"`
			HasFiles             bool               `json:"has_files"`
			Spaces               *[]string          `json:"spaces,omitempty"`
			AllSpaces            *bool              `json:"all_spaces,omitempty"`
			ContextProjects      *[]string          `json:"context_projects,omitempty"`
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
			Turn:                 "none", // added with the turn field: an item without a turn waits for nobody
			Question:             after.Question,
			Decisions:            after.Decisions,
			ReadyAt:              after.ReadyAt,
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
