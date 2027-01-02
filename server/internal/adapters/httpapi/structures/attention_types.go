package structures

import (
	"time"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

type attentionJSON struct {
	Kind          domain.AttentionKind            `json:"kind"`
	NextStep      domain.AttentionNextStep        `json:"next_step"`
	Since         time.Time                       `json:"since"`
	CrewID        int64                           `json:"crew_id"`
	CrewName      string                          `json:"crew_name"`
	Seat          domain.SeatKey                  `json:"seat,omitempty"`
	ThreadID      int64                           `json:"thread_id,omitempty"`
	ThreadSubject string                          `json:"thread_subject,omitempty"`
	MessageID     int64                           `json:"message_id,omitempty"`
	AgreementID   int64                           `json:"agreement_id,omitempty"`
	Count         int                             `json:"count,omitempty"`
	Gesture       domain.StructureGestureKind     `json:"gesture,omitempty"`
	Constraint    apiv3.StructureOriginConstraint `json:"constraint,omitempty"`
	WaitCause     domain.HandoffWaitCause         `json:"wait_cause,omitempty"`
}

func attentionToJSON(found []domain.Attention) []attentionJSON {
	var shown []attentionJSON
	for _, attention := range found {
		shown = append(shown, attentionJSON{
			Kind: attention.Kind, NextStep: attention.NextStep, Since: attention.Since.UTC(), CrewID: attention.CrewID,
			CrewName: attention.CrewName, Seat: attention.Seat, ThreadID: attention.ThreadID, ThreadSubject: attention.ThreadSubject, MessageID: attention.MessageID,
			AgreementID: attention.AgreementID, Count: attention.Count, Gesture: attention.Gesture,
			Constraint: apiv3.StructureOriginConstraint(attention.Constraint), WaitCause: attention.WaitCause,
		})
	}
	return shown
}
