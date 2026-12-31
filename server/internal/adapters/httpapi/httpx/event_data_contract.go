package httpx

import (
	"encoding/json"

	"odea/server/internal/domain"
)

// ServedEventData is the event_data of a system message of a thread page. At run
// time it is raw JSON: the typed event named by the sibling `event`, as the domain
// decoder returns it, after the masks of the names. In the contract it is one of
// the typed events (domain.ThreadEvent), and eventDataContract states which, by
// the name of the event.
type ServedEventData json.RawMessage

// MarshalJSON writes the raw JSON, null when there is none.
func (e ServedEventData) MarshalJSON() ([]byte, error) {
	if len(e) == 0 {
		return []byte("null"), nil
	}
	return e, nil
}

// WebContractAs names the Go type the JSON of an event_data holds.
func (ServedEventData) WebContractAs() domain.ThreadEvent { return nil }

// WebContractAlso names the table that says which event goes with which shape.
func (ServedEventData) WebContractAlso() eventDataContract { return eventDataContract{} }

// eventDataContract is declared with the contract for the screens to read the
// event_data of one event by its name: eventDataByName['invited'].
type eventDataContract struct {
	ByName  EventDataByName  `json:"by_name"`
	Unknown unknownEventData `json:"unknown"`
}

// unknownEventData is the data of an event this server does not know: kept as it
// was stored, the one case of the contract that has no typed shape.
type unknownEventData json.RawMessage

// WebContractType states the TypeScript shape of the data of an unknown event.
func (unknownEventData) WebContractType() string { return "Record<string, Untyped>" }

// EventDataByName is the shape of event_data for each event name the server serves.
type EventDataByName struct {
	AccessChanged          domain.AccessChangedEvent          `json:"access_changed"`
	AnswerAutomatic        domain.AnswerAutomaticEvent        `json:"answer_automatic"`
	AnswerCorrected        domain.AnswerCorrectedEvent        `json:"answer_corrected"`
	BlockRemark            domain.BlockRemarkEvent            `json:"block_remark"`
	BlockStatus            domain.BlockStatusEvent            `json:"block_status"`
	Closed                 domain.ClosedEvent                 `json:"closed"`
	ClosedCold             domain.ClosedColdEvent             `json:"closed_cold"`
	ClosedNoAgent          domain.ClosedNoAgentEvent          `json:"closed_no_agent"`
	Document               domain.DocumentEvent               `json:"document"`
	DocumentRemark         domain.DocumentRemarkEvent         `json:"document_remark"`
	EndDone                domain.EndDoneEvent                `json:"end_done"`
	EndFailed              domain.EndFailedEvent              `json:"end_failed"`
	EndRequested           domain.EndRequestedEvent           `json:"end_requested"`
	EndWarned              domain.EndWarnedEvent              `json:"end_warned"`
	GatewayProposal        domain.GatewayProposalEvent        `json:"gateway_proposal"`
	GatewayProposalDecided domain.GatewayProposalDecidedEvent `json:"gateway_proposal_decided"`
	Goal                   domain.GoalEvent                   `json:"goal"`
	InviteApproved         domain.InviteApprovedEvent         `json:"invite_approved"`
	InvitePending          domain.InvitePendingEvent          `json:"invite_pending"`
	InviteRefused          domain.InviteRefusedEvent          `json:"invite_refused"`
	Invited                domain.InvitedEvent                `json:"invited"`
	Joined                 domain.JoinedEvent                 `json:"joined"`
	Launch                 domain.LaunchEvent                 `json:"launch"`
	LaunchDone             domain.LaunchDoneEvent             `json:"launch_done"`
	LaunchFailed           domain.LaunchFailedEvent           `json:"launch_failed"`
	Left                   domain.LeftEvent                   `json:"left"`
	Mandate                domain.MandateEvent                `json:"mandate"`
	Opened                 domain.OpenedEvent                 `json:"opened"`
	QuestionClosed         domain.QuestionClosedEvent         `json:"question_closed"`
	QuestionReminder       domain.QuestionReminderEvent       `json:"question_reminder"`
	QuestionExpired        domain.QuestionExpiredEvent        `json:"question_expired"`
	Removed                domain.RemovedEvent                `json:"removed"`
	Renamed                domain.RenamedEvent                `json:"renamed"`
	Reopened               domain.ReopenedEvent               `json:"reopened"`
	RequestWithdrawn       domain.RequestWithdrawnEvent       `json:"request_withdrawn"`
	SecretForHuman         domain.SecretForHumanEvent         `json:"secret_for_human"`
	StepAdded              domain.StepAddedEvent              `json:"step_added"`
	StepRemoved            domain.StepRemovedEvent            `json:"step_removed"`
	StepStatus             domain.StepStatusEvent             `json:"step_status"`
	WaitingTurn            domain.WaitingTurnEvent            `json:"waiting_turn"`
	Wake                   domain.WakeEvent                   `json:"wake"`
}
