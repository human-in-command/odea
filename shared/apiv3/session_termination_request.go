package apiv3

import "time"

type SessionTerminationRequest struct {
	ID                 int64                          `json:"id"`
	TargetSessionID    int64                          `json:"target_session_id"`
	RequesterSessionID int64                          `json:"requester_session_id"`
	Reason             string                         `json:"reason"`
	State              SessionTerminationRequestState `json:"state"`
	CreatedAt          time.Time                      `json:"created_at"`
	ClosedAt           *time.Time                     `json:"closed_at,omitempty"`
}
