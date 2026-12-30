package domain

import (
	"fmt"
	"strings"

	"odea/shared/apiv3"
)

type SecretShareAnswer string

const (
	SecretShareFree     SecretShareAnswer = "free"
	SecretShareApproval SecretShareAnswer = "approval"
	SecretShareRefused  SecretShareAnswer = "refused"
)

type SecretShareParty struct {
	SessionID   int64
	OwnerUserID int64
	Open        bool
	InThread    bool
	ActsForTeam bool
}

const secretShareLeakMinLength = 4

func DecideSecretShare(sender, recipient SecretShareParty) (SecretShareAnswer, *Refusal) {
	switch {
	case !sender.Open || !sender.InThread:
		return refuseSecretShare(
			"Your session does not take part in this thread.",
			"Join the thread, then entrust the secret again.",
		)
	case recipient.SessionID == sender.SessionID:
		return refuseSecretShare(
			"A session cannot entrust a secret to itself.",
			"Name another session of this thread.",
		)
	case !recipient.Open || !recipient.InThread:
		return refuseSecretShare(
			fmt.Sprintf("Session %d is not an open session of this thread.", recipient.SessionID),
			"Name an open session that takes part in this thread, or invite it first.",
		)
	case recipient.OwnerUserID <= 0 || recipient.OwnerUserID != sender.OwnerUserID || recipient.ActsForTeam:
		return SecretShareApproval, Conflict(
			apiv3.CodeSecretShareNeedsApproval,
			fmt.Sprintf("Session %d belongs to another owner or acts for a team: this needs the owner's approval, which Odea cannot ask for yet.", recipient.SessionID),
			"Nothing was sent. Ask your owner to give the secret, or name an open session of your own owner.",
		)
	default:
		return SecretShareFree, nil
	}
}

func refuseSecretShare(why, whatToDo string) (SecretShareAnswer, *Refusal) {
	return SecretShareRefused, Conflict(apiv3.CodeSecretShareRefused, why, whatToDo)
}

func SecretShareRecipient(requested []int64) (int64, *Refusal) {
	if len(requested) != 1 || requested[0] <= 0 {
		_, refusal := refuseSecretShare(
			"A secret given by a session goes to exactly one named session.",
			"Set recipient_session_ids to the one session that needs it.",
		)
		return 0, refusal
	}
	return requested[0], nil
}

func CheckSecretShareLabel(label, secret string) *Refusal {
	value := strings.TrimSpace(secret)
	if len(value) < secretShareLeakMinLength || !strings.Contains(label, value) {
		return nil
	}
	_, refusal := refuseSecretShare(
		"The label contains the secret value, and the label is written in the thread.",
		"Describe what the secret is for without quoting it.",
	)
	return refusal
}

func SecretSharedPlaceholder(recipientSessionID int64, label *string) string {
	if label == nil {
		return fmt.Sprintf("[Secret entrusted to session %d]", recipientSessionID)
	}
	return fmt.Sprintf("[Secret entrusted to session %d: %s]", recipientSessionID, *label)
}

func SecretGoneRefusal(erasedReason *string) *Refusal {
	reason := ""
	if erasedReason != nil {
		reason = *erasedReason
	}
	why := "This secret has already been erased."
	switch reason {
	case "delivered":
		why = "This secret was already claimed and its encrypted payload was erased."
	case "timeout":
		why = "This secret has expired and its encrypted payload was erased."
	}
	return NewRefusal(410, apiv3.CodeExpired, why, "Ask the sender to entrust a new secret if still needed.")
}
