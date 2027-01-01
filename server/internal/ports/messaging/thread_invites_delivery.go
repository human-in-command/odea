package messaging

import (
	"context"
	"time"
)

type RawAgentInvite struct {
	ID              int64
	TargetAgentID   int64
	TargetAgentName string
	AgentType       string
	OwnerUserID     int64
	OwnerName       string
	ReqAgentID      int64
	ReqH            string
	CreatedAt       time.Time
}

type RawInvitation struct {
	ID        int64
	AgID      int64
	AgName    string
	AgType    string
	MachName  string
	OwnerUID  int64
	OwnerName string
	CreatedAt time.Time
	ExpiresAt time.Time
}

type HumanMessageRef struct {
	ID          int64
	AuthorAgent int64
}

type ReceiptRow struct {
	Upto      int64
	ReadsFrom int64
}

type RecipientBoxRow struct {
	SessionID       int64
	BoxUpto         int64
	ReadsFrom       int64
	Ended           bool
	Hibernated      bool
	Held            bool
	MachineRetired  bool
	PushPaused      bool
	DeliveryBlocked string
	Deliverer       string
	LastSeenAt      time.Time
	HeartbeatAt     *time.Time
}

type ThreadInvitesDeliveryRepository interface {
	ListPendingAgentInvites(ctx context.Context, threadID int64) ([]RawAgentInvite, error)
	ListPendingInvitations(ctx context.Context, threadID int64) ([]RawInvitation, error)
	ListRecentHumanMessages(ctx context.Context, threadID, userID int64) ([]HumanMessageRef, error)
	ListThreadReceipts(ctx context.Context, threadID, authorID int64) ([]ReceiptRow, error)
	ListRecipientBoxes(ctx context.Context, threadID, authorID int64) ([]RecipientBoxRow, error)
}
