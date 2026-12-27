package messaging

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

// RepoColorRow holds a user's repo color slot and optional custom hex color.
type RepoColorRow struct {
	Repo  string
	Slot  int
	Color *string
}

// ThreadGuestRaw holds raw gateway metadata for a thread detail view.
type ThreadGuestRaw struct {
	Name        string
	State       string
	Hist        string
	Perms       string
	ExpiresAt   time.Time
	ActivatedAt *time.Time
	SeenAt      *time.Time
	PrevCallAt  *time.Time
	ReadUpto    int64
}

// HibernatedHandoffRaw holds the latest hibernated handoff metadata for a session.
type HibernatedHandoffRaw struct {
	SessionID int64
	ID        int64
	State     string
	Trigger   string
	HasNote   bool
}

// ThreadPinRow holds a user's pin or mark on a thread.
type ThreadPinRow struct {
	ThreadID int64
	Kind     string
	Note     *string
	PinnedAt time.Time
}

// ThreadMessageCountRow holds a per-(thread, author_agent) visible message count.
type ThreadMessageCountRow struct {
	ThreadID      int64
	AuthorAgentID int64
	Count         int
}

// ThreadCountRow holds a single integer count keyed by thread ID.
type ThreadCountRow struct {
	ThreadID int64
	Count    int
}

// ThreadLastMessageRaw holds the last visible message row for a thread list item.
type ThreadLastMessageRaw struct {
	ThreadID  int64
	MessageID int64
	Kind      string
	AgentID   *int64
	AgentType string
	OwnerID   int64
	Author    *string
}

// ThreadNextWakeupRaw holds the next active wakeup row for a thread list item.
type ThreadNextWakeupRaw struct {
	ThreadID   int64
	NextFireAt time.Time
	Body       string
	Recurring  bool
}

// ThreadDetailDataRepository loads viewer and thread detail metadata rows.
type ThreadDetailDataRepository interface {
	GetUserDisplayNameOrLogin(ctx context.Context, userID int64) (string, error)
	GetDetailHumanAgentID(ctx context.Context, userID int64) (int64, error)
	ListRepoColors(ctx context.Context, userID int64) ([]RepoColorRow, error)
	ListThreadGuestsRaw(ctx context.Context, threadID int64) ([]ThreadGuestRaw, error)
	ListHibernatedHandoffs(ctx context.Context, sessionIDs []int64) ([]HibernatedHandoffRaw, error)
	ListThreadVisibleToNames(ctx context.Context, threadID int64) ([]string, error)
	ListThreadTakeovers(ctx context.Context, userID, threadID int64, sessionIDs []int64) ([]domain.SessionTakeover, error)
}

// ThreadListViewerRepository loads viewer-scoped thread list metadata rows.
type ThreadListViewerRepository interface {
	GetHumanAgentIDForUser(ctx context.Context, userID int64) (int64, error)
	ListThreadPinsForUser(ctx context.Context, userID int64, threadIDs []int64) ([]ThreadPinRow, error)
	ListThreadLastMessagesRaw(ctx context.Context, threadIDs []int64, viewerUserID int64) ([]ThreadLastMessageRaw, error)
}

// ThreadListStatsRepository loads per-thread aggregate counts and next wakeups.
type ThreadListStatsRepository interface {
	ListThreadMessageCounts(ctx context.Context, threadIDs []int64) ([]ThreadMessageCountRow, error)
	ListThreadOpenRequestCounts(ctx context.Context, threadIDs []int64) ([]ThreadCountRow, error)
	ListThreadGoalMessageCounts(ctx context.Context, threadIDs []int64, sinceAts []time.Time) ([]ThreadCountRow, error)
	ListThreadNextWakeupsRaw(ctx context.Context, threadIDs []int64) ([]ThreadNextWakeupRaw, error)
}

type ThreadListBundleInput struct {
	ViewerUserID  int64
	ThreadIDs     []int64
	GoalThreadIDs []int64
	GoalSinceAts  []time.Time
}

type ThreadListBundle struct {
	HumanAgentID      int64
	Pins              []ThreadPinRow
	MessageCounts     []ThreadMessageCountRow
	OpenRequestCounts []ThreadCountRow
	LastMessages      []ThreadLastMessageRaw
	GoalMessageCounts []ThreadCountRow
	NextWakeups       []ThreadNextWakeupRaw
}

type ThreadListBundleRepository interface {
	LoadThreadListBundle(ctx context.Context, in ThreadListBundleInput) (ThreadListBundle, error)
}
