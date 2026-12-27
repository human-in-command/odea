package ui

import (
	"sort"
	"strconv"
	"strings"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

const (
	// DeckBatchIDsMax is the maximum number of document IDs accepted per batch request.
	DeckBatchIDsMax = 200
)

// DeckNews holds unread deck news counters for one deck.
type DeckNews struct {
	Added    int
	Modified int
	Remarks  int
	Replies  int
}

// HasAny reports whether any unread news counter is non-zero.
func (n DeckNews) HasAny() bool {
	return n.Added > 0 || n.Modified > 0 || n.Remarks > 0 || n.Replies > 0
}

// ToJSON converts DeckNews to its wire representation.
func (n DeckNews) ToJSON() httpx.DeckNewsJSON {
	return httpx.DeckNewsJSON(n)
}

// DeckInboxRow holds one raw deck inbox row inside the ui package.
type DeckInboxRow struct {
	ID                  int64
	ThreadID            int64
	ThreadSubject       string
	OriginThreadID      int64
	OriginThreadSubject string
	IsOrigin            bool
	AccessMode          string
	Title               string
	Nature              string
	Audience            string
	DeckState           string
	AnsweredRound       *int
	Round               int
	ReadyAt             *time.Time
	Question            *string
	CreatedAt           time.Time
	ArchivedAt          *time.Time
	PinnedAt            *time.Time
	PinnedBy            *string
	OwnerAgent          int64
	ThreadState         string
	ThreadClosedAt      *time.Time
	Author              string
	AuthorRole          string
	SeenAt              *time.Time
	MaxBlockID          int64
	MaxRemarkID         int64
	MaxVersionID        int64
	OpenedAt            *time.Time
	FiledAt             *time.Time
	FiledComment        *string
	DismissedAt         *time.Time
	LiveBlocks          int
	VersionMax          int
	WaitingAgent        bool
	BlockUpdatedAt      *time.Time
	RemarkAt            *time.Time
	ReviewedAt          *time.Time
	AnyThreadOpen       bool
	LastThreadClosedAt  *time.Time
}

func (r DeckInboxRow) threadsClosedAt() *time.Time {
	if r.AnyThreadOpen || r.ThreadState == string(domain.ThreadStateOpen) {
		return nil
	}
	if r.LastThreadClosedAt == nil && r.ThreadState == string(domain.ThreadStateClosed) {
		return r.ThreadClosedAt
	}
	return r.LastThreadClosedAt
}

func deckInboxRowFromPort(r httpx.DeckInboxQueryRow) DeckInboxRow {
	return DeckInboxRow{
		ID:                  r.ID,
		ThreadID:            r.ThreadID,
		ThreadSubject:       r.ThreadSubject,
		OriginThreadID:      r.OriginThreadID,
		OriginThreadSubject: r.OriginThreadSubject,
		IsOrigin:            r.IsOrigin,
		AccessMode:          r.AccessMode,
		Title:               r.Title,
		Nature:              r.Nature,
		Audience:            r.Audience,
		DeckState:           r.DeckState,
		AnsweredRound:       r.AnsweredRound,
		Round:               r.Round,
		ReadyAt:             r.ReadyAt,
		Question:            r.Question,
		CreatedAt:           r.CreatedAt,
		ArchivedAt:          r.ArchivedAt,
		PinnedAt:            r.PinnedAt,
		PinnedBy:            r.PinnedBy,
		OwnerAgent:          r.OwnerAgent,
		ThreadState:         r.ThreadState,
		ThreadClosedAt:      r.ThreadClosedAt,
		Author:              r.Author,
		AuthorRole:          r.AuthorRole,
		SeenAt:              r.SeenAt,
		MaxBlockID:          r.MaxBlockID,
		MaxRemarkID:         r.MaxRemarkID,
		MaxVersionID:        r.MaxVersionID,
		OpenedAt:            r.OpenedAt,
		FiledAt:             r.FiledAt,
		FiledComment:        r.FiledComment,
		DismissedAt:         r.DismissedAt,
		LiveBlocks:          r.LiveBlocks,
		VersionMax:          r.VersionMax,
		WaitingAgent:        r.WaitingAgent,
		BlockUpdatedAt:      r.BlockUpdatedAt,
		RemarkAt:            r.RemarkAt,
		ReviewedAt:          r.ReviewedAt,
		AnyThreadOpen:       r.AnyThreadOpen,
		LastThreadClosedAt:  r.LastThreadClosedAt,
	}
}

// DeckInboxItem bundles a deck inbox row with its computed review, news, and attachment state.
type DeckInboxItem struct {
	preview         *httpx.DeckPreview
	row             DeckInboxRow
	toReview        int
	news            DeckNews
	state           string
	comment         *string
	activityAt      time.Time
	resuming        bool
	turn            domain.DeckTurn
	reader          domain.DeckReader
	decisions       int
	attachedThreads []domain.DeckThreadLink
}

// DeckTurnValue returns whose move this inbox item waits for (human, agent or none).
func (it DeckInboxItem) DeckTurnValue() domain.DeckTurn { return it.turn }

func (it DeckInboxItem) readerInput() domain.DeckReaderInput {
	row := it.row
	return domain.DeckReaderInput{
		State: domain.DeckState(row.DeckState), Round: row.Round, Audience: row.Audience,
		Archived: row.ArchivedAt != nil, AnsweredRound: row.AnsweredRound,
		ReadyAt: row.ReadyAt, ReviewedAt: row.ReviewedAt,
		OpenedAt: row.OpenedAt, FiledAt: row.FiledAt, DismissedAt: row.DismissedAt,
		ThreadsClosedAt: row.threadsClosedAt(), News: it.news.HasAny(),
	}
}

func (it DeckInboxItem) takeOutState(resetToNew bool) string {
	if !resetToNew && it.reader.State == domain.DeckReaderFiled {
		return "filed"
	}
	return it.DeckStateValue()
}

// asksHuman tells a deck that waits for the answer of this person to its choices.
func (it DeckInboxItem) asksHuman() bool { return it.reader.State == domain.DeckReaderToAnswer }

// allThreadsClosed tells a deck nobody can follow up: every thread the human sees it in
// is closed. The store picks an open thread for the row whenever the deck has one.
func (it DeckInboxItem) allThreadsClosed() bool {
	return it.row.ThreadState == string(domain.ThreadStateClosed)
}

// turnOrNone reads an item without a computed turn as waiting for nobody.
func turnOrNone(t domain.DeckTurn) domain.DeckTurn {
	if t == "" {
		return domain.DeckTurnNone
	}
	return t
}

// toAnswerFirst moves the items that wait for an answer to the top, keeping their order.
func toAnswerFirst(items []DeckInboxItem) {
	sort.SliceStable(items, func(i, j int) bool {
		return items[i].asksHuman() && !items[j].asksHuman()
	})
}

// NewDeckInboxItem constructs a DeckInboxItem from a row, state, and activity timestamp.
func NewDeckInboxItem(row DeckInboxRow, state string, activityAt time.Time) DeckInboxItem {
	return DeckInboxItem{
		row:        row,
		state:      state,
		activityAt: activityAt,
	}
}

// DeckRowID returns the deck ID of this inbox item.
func (it DeckInboxItem) DeckRowID() int64 { return it.row.ID }

// DeckThreadID returns the thread ID of this inbox item.
func (it DeckInboxItem) DeckThreadID() int64 { return it.row.ThreadID }

// DeckAudience returns the audience of this inbox item.
func (it DeckInboxItem) DeckAudience() string { return it.row.Audience }

// DeckArchivedAt returns the archival timestamp of this inbox item, if any.
func (it DeckInboxItem) DeckArchivedAt() *time.Time { return it.row.ArchivedAt }

// DeckThreadState returns the state of the deck's thread.
func (it DeckInboxItem) DeckThreadState() string { return it.row.ThreadState }

// DeckStateValue returns the computed inbox state ("new", "modified", "open", "filed").
func (it DeckInboxItem) DeckStateValue() string { return it.state }

// DeckNewsValue returns the unread news counters for this inbox item.
func (it DeckInboxItem) DeckNewsValue() DeckNews { return it.news }

// DeckToReview returns the number of undecided items for this inbox item.
func (it DeckInboxItem) DeckToReview() int { return it.toReview }

type deckViewCounts struct {
	ForMe    int
	ToDecide int
	Notes    int
	Filed    int
	Archived int
	New      int
}

func (c deckViewCounts) toJSON() deckViewCountsJSON {
	return deckViewCountsJSON(c)
}

func isValidDeckInboxView(view string) bool {
	switch view {
	case "", "for_me", "to_decide", "notes", "filed", "archived", "all":
		return true
	default:
		return false
	}
}

func parseOffsetCursor(raw string) (int, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return 0, nil
	}
	if strings.HasPrefix(s, "o") && len(s) > 1 {
		n, err := strconv.Atoi(s[1:])
		if err == nil && n >= 0 {
			return n, nil
		}
	}
	if n, err := strconv.Atoi(s); err == nil && n >= 0 {
		return n, nil
	}
	return 0, domain.InvalidInput(
		apiv3.CodeInvalidField,
		"after: unknown cursor; pass back the received next_cursor value as-is.",
		"Fix the after cursor parameter and retry the request.",
	)
}

func computeDeckActivityAt(createdAt time.Time, blockUpdatedAt, remarkAt *time.Time) time.Time {
	best := createdAt
	if blockUpdatedAt != nil && blockUpdatedAt.After(best) {
		best = *blockUpdatedAt
	}
	if remarkAt != nil && remarkAt.After(best) {
		best = *remarkAt
	}
	return best
}

func computeDeckState(row DeckInboxRow, news DeckNews, now time.Time) (string, *string) {
	hasNews := news.HasAny()
	if row.FiledAt != nil {
		if hasNews || (row.DeckState == "ready" && row.ReadyAt != nil && row.ReadyAt.After(*row.FiledAt)) {
			return "modified", nil
		}
		return "filed", row.FiledComment
	}
	if domain.IsDeckFiledAutomatically(row.Audience, row.threadsClosedAt(), row.DismissedAt, now) {
		auto := "automatic"
		return "filed", &auto
	}
	if row.OpenedAt == nil {
		return "new", nil
	}
	if hasNews {
		return "modified", nil
	}
	return "open", nil
}

func keepDeckView(item DeckInboxItem, view string) bool {
	if view == "archived" {
		return item.row.ArchivedAt != nil
	}
	if item.row.ArchivedAt != nil {
		return false
	}
	isFiled := item.reader.State == domain.DeckReaderFiled
	answered := item.reader.State == domain.DeckReaderAnswered
	switch view {
	case "all":
		return true
	case "":
		return !isFiled
	case "filed":
		return isFiled || answered
	}
	if isFiled {
		return false
	}
	switch view {
	case "notes":
		return item.row.Audience == "agents"
	case "to_decide":
		return item.asksHuman()
	default:
		return item.asksHuman() || item.unreadVersion() || (item.row.Audience != "agents" && item.row.Nature != "decide" && !answered)
	}
}

func isYesterday(instant, now time.Time, loc *time.Location) bool {
	loc = domain.LocationOrUTC(loc)
	yNow := now.In(loc).AddDate(0, 0, -1)
	inst := instant.In(loc)
	return inst.Year() == yNow.Year() && inst.Month() == yNow.Month() && inst.Day() == yNow.Day()
}

func keepDeckFilters(item DeckInboxItem, now time.Time, toDecide, modified, yesterday bool, loc *time.Location) bool {
	if toDecide && !item.asksHuman() {
		return false
	}
	if modified && !item.news.HasAny() {
		return false
	}
	if yesterday && !isYesterday(item.activityAt, now, loc) {
		return false
	}
	return true
}

func countDeckViews(items []DeckInboxItem) deckViewCounts {
	var c deckViewCounts
	for _, it := range items {
		if keepDeckView(it, "for_me") {
			c.ForMe++
		}
		if keepDeckView(it, "to_decide") {
			c.ToDecide++
		}
		if keepDeckView(it, "notes") {
			c.Notes++
		}
		if keepDeckView(it, "filed") {
			c.Filed++
		}
		if keepDeckView(it, "archived") {
			c.Archived++
		}
		if keepDeckView(it, "for_me") && it.row.Audience != "agents" && it.state == "new" {
			c.New++
		}
	}
	return c
}

func sortDeckInboxItems(items []DeckInboxItem) {
	sort.Slice(items, func(i, j int) bool {
		if !items[i].activityAt.Equal(items[j].activityAt) {
			return items[i].activityAt.After(items[j].activityAt)
		}
		return items[i].row.ID > items[j].row.ID
	})
}

func (it DeckInboxItem) listedJSON() DeckInboxItemJSON {
	out := it.ToJSON()
	out.Reader = &apiv3.DeckReaderSummary{State: it.reader.State, Remaining: it.reader.Remaining, Unread: it.reader.Unread}
	return out
}

// ToJSON serializes the deck inbox item for HTTP responses.
func (it DeckInboxItem) ToJSON() DeckInboxItemJSON {
	var commentVal *domain.DeckInboxComment
	if it.comment != nil && *it.comment != "" {
		v := domain.DeckInboxComment(*it.comment)
		commentVal = &v
	}
	var pinnedByVal *string
	if it.row.PinnedBy != nil && *it.row.PinnedBy != "" {
		v := *it.row.PinnedBy
		pinnedByVal = &v
	}
	versionMax := it.row.VersionMax
	if versionMax < 1 {
		versionMax = 1
	}
	originThreadID := it.row.OriginThreadID
	if originThreadID <= 0 {
		originThreadID = it.row.ThreadID
	}
	originThreadSubject := it.row.OriginThreadSubject
	if originThreadSubject == "" {
		originThreadSubject = it.row.ThreadSubject
	}
	accessMode, _ := domain.NormalizeDeckAccessMode(it.row.AccessMode)
	if accessMode == "" {
		accessMode = domain.DeckAccessModeEdit
	}
	attachedJSON, attachedCount := httpx.DeckThreadLinksToJSON(it.attachedThreads)
	return DeckInboxItemJSON{
		ID:                  it.row.ID,
		ThreadID:            it.row.ThreadID,
		ThreadSubject:       it.row.ThreadSubject,
		OriginThreadID:      originThreadID,
		OriginThreadSubject: originThreadSubject,
		IsOrigin:            it.row.IsOrigin,
		AccessMode:          domain.DeckAccessMode(accessMode),
		AttachedThreads:     attachedJSON,
		AttachedCount:       attachedCount,
		Title:               it.row.Title,
		Nature:              domain.DeckNature(it.row.Nature),
		Audience:            domain.DeckAudience(it.row.Audience),
		DeckState:           it.row.DeckState,
		Answered:            domain.DeckAnswered(it.row.DeckState, it.row.Round, it.row.AnsweredRound),
		Round:               it.row.Round,
		ToReview:            it.toReview,
		Blocks:              it.row.LiveBlocks,
		ActivityAt:          it.activityAt.UTC().Format(time.RFC3339Nano),
		SeenAt:              httpx.NullableTimeStr(it.row.SeenAt),
		News:                it.news.ToJSON(),
		State:               domain.ForYouItemState(it.state),
		Comment:             commentVal,
		OpenedAt:            httpx.NullableTimeStr(it.row.OpenedAt),
		FiledAt:             httpx.NullableTimeStr(it.row.FiledAt),
		ArchivedAt:          httpx.NullableTimeStr(it.row.ArchivedAt),
		Pinned:              it.row.PinnedAt != nil,
		PinnedAt:            httpx.NullableTimeStr(it.row.PinnedAt),
		PinnedBy:            pinnedByVal,
		Author:              it.row.Author,
		AuthorRole:          httpx.NullableStrPtr(it.row.AuthorRole),
		ThreadState:         domain.ThreadState(it.row.ThreadState),
		CreatedAt:           it.row.CreatedAt.UTC().Format(time.RFC3339Nano),
		VersionMax:          versionMax,
		Resuming:            it.resuming,
		Turn:                turnOrNone(it.turn),
		Question:            it.row.Question,
		Decisions:           it.decisions,
		ReadyAt:             httpx.NullableTimeStr(it.row.ReadyAt),
	}
}

func (it DeckInboxItem) previewOr(current httpx.DeckPreview) httpx.DeckPreview {
	if it.preview != nil {
		return *it.preview
	}
	return current
}

func applyDeckPreviewToItemJSON(item *DeckInboxItemJSON, p httpx.DeckPreview) {
	ids := p.PreviewAttachmentIDs
	if ids == nil {
		ids = []int64{}
	}
	item.PreviewAttachmentIDs = ids
	item.Excerpt = p.Excerpt
	item.HasImages = p.HasImages
	item.HasText = p.HasText
	item.HasFiles = p.HasFiles
}

// threadID, setSpaces and spaceSet let For You tag a deck or document item with
// the spaces of its thread and filter on them. A tagged item always carries
// both spaces and all_spaces, as the inbox items do.
func (it *DeckInboxItemJSON) SpacedThreadID() int64 { return it.ThreadID }

func (it *DeckInboxItemJSON) SetSpaces(set domain.SpaceSet) {
	spaces := httpx.NonNilStrings(set.Keys)
	it.Spaces = &spaces
	it.AllSpaces = &set.AllSpaces
}

func (it DeckInboxItemJSON) SpaceSet() domain.SpaceSet {
	var set domain.SpaceSet
	if it.Spaces != nil {
		set.Keys = *it.Spaces
	}
	if it.AllSpaces != nil {
		set.AllSpaces = *it.AllSpaces
	}
	return set
}
