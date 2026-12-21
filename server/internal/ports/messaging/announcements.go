package messaging

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

// AnnouncementRepository manages team announcements, claims, and liaison audience lookups.
type AnnouncementRepository interface {
	CreateAnnouncement(ctx context.Context, messageID, teamID int64, now time.Time) error
	GetAnnouncementTeamID(ctx context.Context, messageID int64) (int64, error)
	TakeAnnouncement(ctx context.Context, messageID, agentID int64, sessionID *int64, now time.Time) (domain.AnnouncementTake, error)
	ReleaseAnnouncement(ctx context.Context, messageID, agentID int64, now time.Time) (domain.AnnouncementTake, error)
	SetAnnouncementTakeLiaisonThread(ctx context.Context, takeID, threadID int64) error
	ListTeamListeningLiaisonMachineIDs(ctx context.Context, teamID int64) ([]int64, error)
}
