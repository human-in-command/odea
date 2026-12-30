package domain

import (
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"odea/shared/apiv3"
)

const SessionTerminationRequestReasonMaxRunes = 500

type SessionTerminationRequest struct {
	ID                 int64
	OwnerUserID        int64
	TargetSessionID    int64
	RequesterSessionID int64
	Reason             string
	State              SessionTerminationRequestState
	CreatedAt          time.Time
	ClosedAt           *time.Time
}

func NormalizeTerminationRequestReason(raw string) (string, *Refusal) {
	reason := strings.TrimSpace(raw)
	if reason == "" || utf8.RuneCountInString(reason) > SessionTerminationRequestReasonMaxRunes {
		problem := fmt.Sprintf("required, at most %d characters", SessionTerminationRequestReasonMaxRunes)
		return "", InvalidInput(apiv3.CodeInvalidField,
			"A request to end a session needs a reason the owner can read.",
			"Say in a few sentences why this session should end.",
			apiv3.FieldProblem{Name: "reason", Problem: problem})
	}
	return reason, nil
}

func CheckTerminationAnswerer(actor Actor) *Refusal {
	if actor.Kind != ActorOperator || actor.UserID <= 0 {
		return Forbidden(apiv3.CodeUIOnly,
			"Only the owner can answer a request to end a session.",
			"Authenticate through the web interface.")
	}
	return nil
}

func CheckTerminationAnswer(state SessionTerminationRequestState) *Refusal {
	if state != SessionTerminationRequestPending {
		return Conflict(apiv3.CodeAlreadyResolved,
			fmt.Sprintf("This request is already %s.", state),
			"Nothing to answer: reload the requests.")
	}
	return nil
}

func TerminationRequestRefusedLine(targetSessionID int64) string {
	return fmt.Sprintf("The owner refused your request to end session %d: it stays open.", targetSessionID)
}
