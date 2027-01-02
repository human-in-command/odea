package apiv3

type Agreement struct {
	ID            int64                `json:"id"`
	CrewID        int64                `json:"crew_id"`
	CrewName      string               `json:"crew_name,omitempty"`
	Gesture       StructureGestureKind `json:"gesture"`
	StructureID   int64                `json:"structure_id"`
	State         AgreementState       `json:"state"`
	Act           string               `json:"act"`
	Why           string               `json:"why"`
	AskedBy       string               `json:"asked_by,omitempty"`
	AskerRole     string               `json:"asker_role,omitempty"`
	AskerSeat     string               `json:"asker_seat,omitempty"`
	Approver      AgreementParty       `json:"approver"`
	ApproverSeat  string               `json:"approver_seat,omitempty"`
	AskerReason   string               `json:"asker_reason,omitempty"`
	ThreadID      int64                `json:"thread_id,omitempty"`
	ThreadSubject string               `json:"thread_subject,omitempty"`
	Targets       []string             `json:"targets,omitempty"`
	TargetRoles   []string             `json:"target_roles,omitempty"`
	NewSubject    string               `json:"new_subject,omitempty"`
	NewGoal       string               `json:"new_goal,omitempty"`
	AnswerReason  string               `json:"answer_reason,omitempty"`
	MadeThreadID  int64                `json:"made_thread_id,omitempty"`
	CreatedAt     string               `json:"created_at"`
}
