package ui

import (
	"context"
	"time"
)

type UIForYouSecretApprovalRow struct {
	SecretID           int64
	ThreadID           int64
	ThreadSubject      string
	Label              string
	SenderHandle       string
	SenderSessionCode  string
	SenderRole         *string
	RecipientSessionID int64
	RecipientHandle    string
	RecipientAdapter   string
	RecipientAgentType string
	RecipientOwnerID   int64
	RecipientOwner     string
	RecipientTeams     []string
	RequestedAt        time.Time
	ExpiresAt          time.Time
}

type UIForYouSecretApprovalRepository interface {
	ListForYouSecretApprovals(ctx context.Context, ownerUserID int64, now time.Time) ([]UIForYouSecretApprovalRow, error)
}
