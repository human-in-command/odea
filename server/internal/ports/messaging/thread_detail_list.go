package messaging

import (
	"context"
	"time"
)

type RepoColorRow struct {
	Repo  string
	Slot  int
	Color *string
}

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

type HibernatedHandoffRaw struct {
	SessionID int64
	ID        int64
	State     string
	Trigger   string
	HasNote   bool
}

type ThreadPinRow struct {
	ThreadID int64
	Kind     string
	Note     *string
	PinnedAt time.Time
}

type ThreadMessageCountRow struct {
	ThreadID      int64
	AuthorAgentID int64
	Count         int
}

type ThreadCountRow struct {
	ThreadID int64
	Count    int
}

type ThreadLastMessageRaw struct {
	ThreadID  int64
	MessageID int64
	Kind      string
	AgentID   *int64
	AgentType string
	OwnerID   int64
	Author    *string
}

type ThreadNextWakeupRaw struct {
	ThreadID   int64
	NextFireAt time.Time
	Body       string
	Recurring  bool
}

type ThreadDetailDataRepository interface {
	GetUserDisplayNameOrLogin(ctx context.Context, userID int64) (string, error)
	GetDetailHumanAgentID(ctx context.Context, userID int64) (int64, error)
	ListRepoColors(ctx context.Context, userID int64) ([]RepoColorRow, error)
	ListThreadGuestsRaw(ctx context.Context, threadID int64) ([]ThreadGuestRaw, error)
	ListHibernatedHandoffs(ctx context.Context, sessionIDs []int64) ([]HibernatedHandoffRaw, error)
	ListThreadVisibleToNames(ctx context.Context, threadID int64) ([]string, error)
}

type ThreadListViewerRepository interface {
	GetHumanAgentIDForUser(ctx context.Context, userID int64) (int64, error)
	ListThreadPinsForUser(ctx context.Context, userID int64, threadIDs []int64) ([]ThreadPinRow, error)
	ListThreadLastMessagesRaw(ctx context.Context, threadIDs []int64, viewerUserID int64) ([]ThreadLastMessageRaw, error)
}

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
