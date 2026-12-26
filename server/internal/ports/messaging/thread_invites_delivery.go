package messaging

import (
	"context"
	"time"
)

// RawAgentInvite is a pending agent invite row read from the database.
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

// RawInvitation is a pending offline invitation row read from the database.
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

// HumanMessageRef identifies a recent message authored by a human agent in a thread.
type HumanMessageRef struct {
	ID          int64
	AuthorAgent int64
}

// ReceiptRow tracks how far another session has received a thread from its reads_from cursor.
type ReceiptRow struct {
	Upto      int64
	ReadsFrom int64
}

// RecipientBoxRow tracks a non-human session's inbox cursor, reads_from, and reachability.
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

// ThreadInvitesDeliveryRepository reads pending thread invitations and human message delivery state.
type ThreadInvitesDeliveryRepository interface {
	ListPendingAgentInvites(ctx context.Context, threadID int64) ([]RawAgentInvite, error)
	ListPendingInvitations(ctx context.Context, threadID int64) ([]RawInvitation, error)
	ListRecentHumanMessages(ctx context.Context, threadID, userID int64) ([]HumanMessageRef, error)
	ListThreadReceipts(ctx context.Context, threadID, authorID int64) ([]ReceiptRow, error)
	ListRecipientBoxes(ctx context.Context, threadID, authorID int64) ([]RecipientBoxRow, error)
}
