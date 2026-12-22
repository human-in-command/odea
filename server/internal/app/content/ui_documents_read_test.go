package content

import (
	"context"
	"testing"

	"odea/server/internal/domain"
	contentports "odea/server/internal/ports/content"
)

type uiDocsReadTestRepo struct {
	selfIDsCalls      int
	toReviewCalls     int
	newsCalls         int
	previewCalls      int
	attParentCalls    int
	inboxRows         []contentports.DeckInboxQueryRow
	toReviewBlocks    []contentports.DeckToReviewBlockRow
	newsRefs          []contentports.DeckNewsRef
	previewBlocks     []contentports.DeckPreviewBlockRow
	attachmentParents map[int64]contentports.AttachmentDeckInfo
}

func (r *uiDocsReadTestRepo) ListHumanSelfAgentIDs(_ context.Context, _ int64) (map[int64]struct{}, error) {
	r.selfIDsCalls++
	return map[int64]struct{}{10: {}}, nil
}

func (r *uiDocsReadTestRepo) ListDeckInboxRows(_ context.Context, _ int64, _ *int64, _ []int64, _ domain.DeckInboxScope) ([]contentports.DeckInboxQueryRow, error) {
	return r.inboxRows, nil
}

func (r *uiDocsReadTestRepo) ListDeckToReviewBlocks(_ context.Context, _ []int64) ([]contentports.DeckToReviewBlockRow, error) {
	r.toReviewCalls++
	return r.toReviewBlocks, nil
}

func (r *uiDocsReadTestRepo) ListDeckNewsRefs(_ context.Context, _ int64, _ []int64) ([]contentports.DeckNewsRef, error) {
	r.newsCalls++
	return r.newsRefs, nil
}

func (r *uiDocsReadTestRepo) ListDeckPreviewBlocks(_ context.Context, _ []int64) ([]contentports.DeckPreviewBlockRow, error) {
	r.previewCalls++
	return r.previewBlocks, nil
}

func (r *uiDocsReadTestRepo) ListAttachmentParentDecks(_ context.Context, _ []int64) (map[int64]contentports.AttachmentDeckInfo, error) {
	r.attParentCalls++
	return r.attachmentParents, nil
}

func TestUIDocumentsReadEmptyGuards(t *testing.T) {
	repo := &uiDocsReadTestRepo{}
	svc := NewService(uiDocsTestTx{}, Stores{UIDocReads: repo}, nil, nil, domain.SecretKeyRing{})
	ctx := context.Background()

	selfIDs, err := svc.ListHumanSelfAgentIDs(ctx, 0)
	if err != nil || len(selfIDs) != 0 || repo.selfIDsCalls != 0 {
		t.Fatalf("expected empty self IDs without repo call, got %v err=%v calls=%d", selfIDs, err, repo.selfIDsCalls)
	}

	toReview, err := svc.ListDeckToReviewCounts(ctx, nil)
	if err != nil || len(toReview) != 0 || repo.toReviewCalls != 0 {
		t.Fatalf("expected empty toReview without repo call, got %v err=%v calls=%d", toReview, err, repo.toReviewCalls)
	}

	news, err := svc.LoadDeckNewsBulk(ctx, 1, nil, nil)
	if err != nil || len(news) != 0 || repo.newsCalls != 0 {
		t.Fatalf("expected empty news without repo calls, got %v err=%v calls=%d", news, err, repo.newsCalls)
	}

	previews, err := svc.ListDeckPreviewBlocks(ctx, nil)
	if err != nil || previews != nil || repo.previewCalls != 0 {
		t.Fatalf("expected nil previews without repo call, got %v err=%v calls=%d", previews, err, repo.previewCalls)
	}

	parents, err := svc.ListAttachmentParentDecks(ctx, nil)
	if err != nil || len(parents) != 0 || repo.attParentCalls != 0 {
		t.Fatalf("expected empty attachment parents without repo call, got %v err=%v calls=%d", parents, err, repo.attParentCalls)
	}
}

func TestListDeckInboxRowsNormalization(t *testing.T) {
	repo := &uiDocsReadTestRepo{
		inboxRows: []contentports.DeckInboxQueryRow{
			{ID: 1, Nature: "decide", Audience: "agents", AccessMode: "read"},
			{ID: 2, Nature: "other", Audience: "other", AccessMode: "invalid_mode"},
		},
	}
	svc := NewService(uiDocsTestTx{}, Stores{UIDocReads: repo}, nil, nil, domain.SecretKeyRing{})

	rows, err := svc.ListDeckInboxRows(context.Background(), 7, nil, nil, domain.DeckInboxScopeAll)
	if err != nil {
		t.Fatalf("ListDeckInboxRows failed: %v", err)
	}
	if len(rows) != 2 {
		t.Fatalf("expected 2 rows, got %d", len(rows))
	}
	if rows[0].Nature != "decide" || rows[0].Audience != "agents" || rows[0].AccessMode != domain.DeckAccessModeRead {
		t.Fatalf("unexpected row[0]: %+v", rows[0])
	}
	if rows[1].Nature != "read" || rows[1].Audience != "human" || rows[1].AccessMode != domain.DeckAccessModeEdit {
		t.Fatalf("unexpected normalized row[1]: %+v", rows[1])
	}
}

func TestListDeckToReviewCounts(t *testing.T) {
	statusToReview := "to_review"
	statusApproved := "approved"
	headingContent := "# Heading"
	repo := &uiDocsReadTestRepo{
		toReviewBlocks: []contentports.DeckToReviewBlockRow{
			{
				DeckID:      10,
				BlockType:   "panel",
				Status:      &statusToReview,
				ChoicesJSON: []byte(`[{"key":"approve","label":"Approve"}]`),
			},
			{
				DeckID:      10,
				BlockType:   "panel",
				Status:      &statusApproved,
				ChoicesJSON: []byte(`[{"key":"approve","label":"Approve"}]`),
			},
			{
				DeckID:          20,
				BlockType:       "text",
				Status:          nil,
				Content:         nil,
				DeckNature:      "decide",
				DeckChoicesJSON: []byte(`[{"key":"ok","label":"OK"}]`),
			},
			{
				DeckID:          20,
				BlockType:       "text",
				Status:          nil,
				Content:         &headingContent,
				DeckNature:      "decide",
				DeckChoicesJSON: []byte(`[{"key":"ok","label":"OK"}]`),
			},
		},
	}
	svc := NewService(uiDocsTestTx{}, Stores{UIDocReads: repo}, nil, nil, domain.SecretKeyRing{})

	counts, err := svc.ListDeckToReviewCounts(context.Background(), []int64{10, 20})
	if err != nil {
		t.Fatalf("ListDeckToReviewCounts failed: %v", err)
	}
	if counts[10] != 1 {
		t.Fatalf("expected deck 10 count=1, got %d", counts[10])
	}
	if counts[20] != 1 {
		t.Fatalf("expected deck 20 count=1 (plain decide block counted, heading excluded), got %d", counts[20])
	}
}

func TestLoadDeckNewsBulkDeduplicationAndActors(t *testing.T) {
	repo := &uiDocsReadTestRepo{
		newsRefs: []contentports.DeckNewsRef{
			{Kind: contentports.DeckNewsAdd, BlockID: 100, DeckID: 1, ActorAgentID: 2},      // counted as added
			{Kind: contentports.DeckNewsAdd, BlockID: 101, DeckID: 1, ActorAgentID: 10},     // self-agent: ignored
			{Kind: contentports.DeckNewsMod, BlockID: 100, DeckID: 1, ActorAgentID: 2},      // already added in same window: not double-counted
			{Kind: contentports.DeckNewsMod, BlockID: 102, DeckID: 1, ActorAgentID: 3},      // counted as modified
			{Kind: contentports.DeckNewsMod, BlockID: 103, DeckID: 1, ActorAgentID: 10},     // self-agent: ignored
			{Kind: contentports.DeckNewsRemark, DeckID: 1, ActorAgentID: 10, IsHuman: true}, // self-agent: ignored
			{Kind: contentports.DeckNewsRemark, DeckID: 1, ActorAgentID: 4, IsHuman: true},  // human remark
			{Kind: contentports.DeckNewsRemark, DeckID: 1, ActorAgentID: 5, IsHuman: false}, // agent reply
			{Kind: contentports.DeckNewsRemark, DeckID: 1, ActorAgentID: 6, IsHuman: false}, // agent reply
		},
	}
	svc := NewService(uiDocsTestTx{}, Stores{UIDocReads: repo}, nil, nil, domain.SecretKeyRing{})
	selfIDs := map[int64]struct{}{10: {}}

	news, err := svc.LoadDeckNewsBulk(context.Background(), 7, []int64{1}, selfIDs)
	if err != nil {
		t.Fatalf("LoadDeckNewsBulk failed: %v", err)
	}
	if repo.newsCalls != 1 {
		t.Fatalf("expected 1 consolidated ListDeckNewsRefs call, got %d", repo.newsCalls)
	}
	got := news[1]
	if got.Added != 1 || got.Modified != 1 || got.Remarks != 1 || got.Replies != 2 {
		t.Fatalf("unexpected news for deck 1: %+v", got)
	}
}
