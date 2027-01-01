package structures

import (
	"time"

	"odea/server/internal/domain"
)

type answerAgreementBody struct {
	Answer string `json:"answer" api:"required,enum=yes|no"`
	Reason string `json:"reason" api:"max=500"`
}

type agreementsJSON struct {
	Agreements []agreementJSON `json:"agreements"`
}

type agreementJSON struct {
	ID            int64                       `json:"id"`
	CrewID        int64                       `json:"crew_id"`
	StructureID   int64                       `json:"structure_id"`
	State         domain.CrewAgreementState   `json:"state"`
	Gesture       domain.StructureGestureKind `json:"gesture"`
	Act           string                      `json:"act"`
	Why           string                      `json:"why"`
	AskedBy       string                      `json:"asked_by,omitempty"`
	AskerSeat     domain.SeatKey              `json:"asker_seat,omitempty"`
	ApproverSeat  domain.SeatKey              `json:"approver_seat,omitempty"`
	GivenReason   string                      `json:"given_reason,omitempty"`
	ThreadID      int64                       `json:"thread_id,omitempty"`
	ThreadSubject string                      `json:"thread_subject,omitempty"`
	AnswerReason  string                      `json:"answer_reason,omitempty"`
	MadeThreadID  int64                       `json:"made_thread_id,omitempty"`
	CreatedAt     time.Time                   `json:"created_at"`
}

func agreementToJSON(shown domain.WaitingAgreement) agreementJSON {
	return agreementJSON{
		ID: shown.ID, CrewID: shown.CrewID, StructureID: shown.StructureID, State: shown.State, Gesture: shown.Gesture, Act: shown.Act(),
		Why: shown.Why, AskedBy: shown.AskedBy, AskerSeat: shown.Asker.Seat, ApproverSeat: shown.Approver.Seat, GivenReason: shown.GivenReason,
		ThreadID: shown.Thread, ThreadSubject: shown.ThreadSubject, AnswerReason: shown.AnswerReason, MadeThreadID: shown.Made.ThreadID,
		CreatedAt: shown.CreatedAt.UTC(),
	}
}
