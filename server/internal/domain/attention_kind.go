package domain

type AttentionKind string

const (
	AttentionSeatEmpty       AttentionKind = "seat_empty"
	AttentionSeatOverloaded  AttentionKind = "seat_overloaded"
	AttentionRequestLate     AttentionKind = "request_late"
	AttentionAgreementLate   AttentionKind = "agreement_late"
	AttentionGestureRepeated AttentionKind = "gesture_repeated"
	AttentionThreadCrowded   AttentionKind = "thread_crowded"
)

func AllAttentionKinds() []AttentionKind {
	return []AttentionKind{
		AttentionSeatEmpty, AttentionSeatOverloaded, AttentionRequestLate,
		AttentionAgreementLate, AttentionGestureRepeated, AttentionThreadCrowded,
	}
}

func (value AttentionKind) Valid() bool { return inList(value, AllAttentionKinds()) }
