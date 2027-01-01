package apiv3

type StructureAgreement struct {
	CrewID       int64          `json:"crew_id"`
	StructureID  int64          `json:"structure_id"`
	Version      int            `json:"version"`
	AskedBy      string         `json:"asked_by"`
	AskerSeat    string         `json:"asker_seat,omitempty"`
	AcceptedBy   string         `json:"accepted_by"`
	AcceptedAs   AgreementParty `json:"accepted_as"`
	AcceptedSeat string         `json:"accepted_seat,omitempty"`
}
