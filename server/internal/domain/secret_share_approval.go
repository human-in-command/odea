package domain

import (
	"fmt"
	"time"

	"odea/shared/apiv3"
)

type SecretShareApproval struct {
	SecretID           int64
	ThreadID           int64
	OwnerUserID        int64
	SenderAgentID      int64
	SenderSessionID    int64
	SenderOpen         bool
	RecipientSessionID int64
	RecipientOpen      bool
	State              SecretShareApprovalState
	Note               *string
	ExpiresAt          time.Time
}

func CheckSecretApprovalAnswerer(actor Actor) *Refusal {
	if actor.Kind != ActorOperator || actor.UserID <= 0 {
		return Forbidden(apiv3.CodeUIOnly,
			"Only the owner can answer this, by clicking in the web interface.",
			"Nothing changed. The owner finds the card in For You.")
	}
	return nil
}

func CheckSecretApprovalAnswer(approval SecretShareApproval, now time.Time) *Refusal {
	if approval.State != SecretShareApprovalPending {
		return Conflict(apiv3.CodeAlreadyResolved,
			fmt.Sprintf("This secret is already %s.", approval.State),
			"Nothing to answer: reload For You.")
	}
	if !approval.ExpiresAt.After(now) {
		return NewRefusal(410, apiv3.CodeExpired,
			"This secret expired before your answer.",
			"Nothing was given. The agent has to send it again if it is still needed.")
	}
	return nil
}

func CheckSecretApprovalRecipient(recipient SecretShareParty) *Refusal {
	if !recipient.Open || !recipient.InThread {
		return Conflict(apiv3.CodeSecretShareRefused,
			"The recipient session has ended or left the thread: it can no longer receive this secret.",
			"Refuse to destroy it now, or let it expire.")
	}
	return nil
}

func StaleSecretApproval(approval SecretShareApproval, now time.Time) (SecretShareApprovalState, bool) {
	switch {
	case approval.State != SecretShareApprovalPending:
		return "", false
	case !approval.ExpiresAt.After(now):
		return SecretShareApprovalExpired, true
	case !approval.RecipientOpen:
		return SecretShareApprovalWithdrawn, true
	default:
		return "", false
	}
}

func SecretApprovalEraseReason(state SecretShareApprovalState) string {
	switch state {
	case SecretShareApprovalExpired:
		return "timeout"
	case SecretShareApprovalWithdrawn:
		return "sessions_closed"
	default:
		return "destroyed"
	}
}

func SecretApprovalSenderLine(approval SecretShareApproval, state SecretShareApprovalState) string {
	secret := fmt.Sprintf("Your secret for session %d in thread %d", approval.RecipientSessionID, approval.ThreadID)
	switch state {
	case SecretShareApprovalApproved:
		return secret + " was accepted by your owner: the session can now claim it."
	case SecretShareApprovalExpired:
		return secret + " expired without an answer from your owner: it was destroyed and never given."
	case SecretShareApprovalWithdrawn:
		return secret + " was destroyed and never given: that session ended before your owner answered."
	default:
		return secret + " was refused by your owner: it was destroyed and never given."
	}
}
