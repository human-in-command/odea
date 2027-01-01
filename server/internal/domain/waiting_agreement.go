package domain

import (
	"time"

	"odea/shared/apiv3"
)

type WaitingAgreement struct {
	CrewAgreement
	CrewName      string
	AskedBy       string
	AskerReason   string
	ThreadSubject string
}

func (waiting WaitingAgreement) Shown() apiv3.Agreement {
	return apiv3.Agreement{
		ID: waiting.ID, CrewID: waiting.CrewID, CrewName: waiting.CrewName, StructureID: waiting.StructureID,
		Gesture: apiv3.StructureGestureKind(waiting.Gesture), State: waiting.State, Act: waiting.Act(), Why: waiting.Why,
		AskedBy: waiting.AskedBy, AskerSeat: string(waiting.Asker.Seat), Approver: apiv3.AgreementParty(waiting.Approver.Party), ApproverSeat: string(waiting.Approver.Seat), AskerReason: waiting.AskerReason,
		ThreadID: waiting.Thread, ThreadSubject: waiting.ThreadSubject, AnswerReason: waiting.AnswerReason, MadeThreadID: waiting.Made.ThreadID,
		CreatedAt: waiting.CreatedAt.UTC().Format(time.RFC3339),
	}
}

func ShownAgreements(waiting []WaitingAgreement) []apiv3.Agreement {
	shown := make([]apiv3.Agreement, 0, len(waiting))
	for _, agreement := range waiting {
		shown = append(shown, agreement.Shown())
	}
	return shown
}
