package domain

import (
	"errors"
	"strings"

	"odea/shared/apiv3"
)

var (
	// ErrUnknownEventKind is returned when an event name is empty or outside the closed EventKind list.
	ErrUnknownEventKind = errors.New("unknown thread event kind")
	// ErrIncompleteEvent is returned when a decoded ThreadEvent lacks a required field.
	ErrIncompleteEvent = errors.New("incomplete thread event")
)

// EventKind is the closed list of system thread-event kinds.
type EventKind string

const (
	EventKindOpened                 EventKind = "opened"
	EventKindClosed                 EventKind = "closed"
	EventKindClosedCold             EventKind = "closed_cold"
	EventKindClosedNoAgent          EventKind = "closed_no_agent"
	EventKindReopened               EventKind = "reopened"
	EventKindRenamed                EventKind = "renamed"
	EventKindGoal                   EventKind = "goal"
	EventKindMandate                EventKind = "mandate"
	EventKindInvited                EventKind = "invited"
	EventKindJoined                 EventKind = "joined"
	EventKindRemoved                EventKind = "removed"
	EventKindLeft                   EventKind = "left"
	EventKindInvitePending          EventKind = "invite_pending"
	EventKindInviteApproved         EventKind = "invite_approved"
	EventKindInviteRefused          EventKind = "invite_refused"
	EventKindGatewayProposal        EventKind = "gateway_proposal"
	EventKindGatewayProposalDecided EventKind = "gateway_proposal_decided"
	EventKindLaunch                 EventKind = "launch"
	EventKindLaunchDone             EventKind = "launch_done"
	EventKindLaunchFailed           EventKind = "launch_failed"
	EventKindEndRequested           EventKind = "end_requested"
	EventKindEndDone                EventKind = "end_done"
	EventKindEndFailed              EventKind = "end_failed"
	EventKindEndWarned              EventKind = "end_warned"
	EventKindRequestWithdrawn       EventKind = "request_withdrawn"
	EventKindQuestionClosed         EventKind = "question_closed"
	EventKindQuestionReminder       EventKind = "question_reminder"
	EventKindAnswerAutomatic        EventKind = "answer_automatic"
	EventKindAnswerCorrected        EventKind = "answer_corrected"
	EventKindWake                   EventKind = "wake"
	EventKindWaitingTurn            EventKind = "waiting_turn"
	EventKindSecretForHuman         EventKind = "secret_for_human"
	EventKindDocument               EventKind = "document"
	EventKindBlockStatus            EventKind = "block_status"
	EventKindBlockRemark            EventKind = "block_remark"
	EventKindDocumentRemark         EventKind = "document_remark"
)

var allEventKinds = []EventKind{
	EventKindOpened,
	EventKindClosed,
	EventKindClosedCold,
	EventKindClosedNoAgent,
	EventKindReopened,
	EventKindRenamed,
	EventKindGoal,
	EventKindMandate,
	EventKindInvited,
	EventKindJoined,
	EventKindRemoved,
	EventKindLeft,
	EventKindInvitePending,
	EventKindInviteApproved,
	EventKindInviteRefused,
	EventKindGatewayProposal,
	EventKindGatewayProposalDecided,
	EventKindLaunch,
	EventKindLaunchDone,
	EventKindLaunchFailed,
	EventKindEndRequested,
	EventKindEndDone,
	EventKindEndFailed,
	EventKindEndWarned,
	EventKindRequestWithdrawn,
	EventKindQuestionClosed,
	EventKindQuestionReminder,
	EventKindAnswerAutomatic,
	EventKindAnswerCorrected,
	EventKindWake,
	EventKindWaitingTurn,
	EventKindSecretForHuman,
	EventKindDocument,
	EventKindBlockStatus,
	EventKindBlockRemark,
	EventKindDocumentRemark,
}

var validEventKinds = func() map[EventKind]bool {
	m := make(map[EventKind]bool, len(allEventKinds))
	for _, k := range allEventKinds {
		m[k] = true
	}
	return m
}()

var legacyEventNames = map[string]EventKind{
	"ouverture":         EventKindOpened,
	"invitation":        EventKindInvited,
	"jointure":          EventKindJoined,
	"retrait":           EventKindRemoved,
	"depart":            EventKindLeft,
	"fermeture":         EventKindClosed,
	"fermeture_froid":   EventKindClosedCold,
	"reouverture":       EventKindReopened,
	"renommage":         EventKindRenamed,
	"but":               EventKindGoal,
	"mandat":            EventKindMandate,
	"lancement":         EventKindLaunch,
	"lancement_fait":    EventKindLaunchDone,
	"lancement_echec":   EventKindLaunchFailed,
	"fin_demandee":      EventKindEndRequested,
	"fin_faite":         EventKindEndDone,
	"fin_echec":         EventKindEndFailed,
	"fin_prevenue":      EventKindEndWarned,
	"demande_retiree":   EventKindRequestWithdrawn,
	"question_close":    EventKindQuestionClosed,
	"reveil":            EventKindWake,
	"bloc_statut":       EventKindBlockStatus,
	"bloc_remarque":     EventKindBlockRemark,
	"document_remarque": EventKindDocumentRemark,
	"attente_tour":      EventKindWaitingTurn,
}

// AllEventKinds returns a copy of the closed EventKind list.
func AllEventKinds() []EventKind {
	out := make([]EventKind, len(allEventKinds))
	copy(out, allEventKinds)
	return out
}

// Valid reports whether k is in the closed EventKind list.
func (k EventKind) Valid() bool {
	return validEventKinds[k]
}

// CanonicalEventKind normalizes an English or legacy French event name to EventKind.
func CanonicalEventKind(raw string) (EventKind, bool) {
	ev := strings.TrimSpace(raw)
	if ev == "" {
		return "", false
	}
	if mapped, ok := legacyEventNames[ev]; ok {
		return mapped, true
	}
	k := EventKind(ev)
	if !k.Valid() {
		return "", false
	}
	return k, true
}

// EventActorKind is the closed list of who acted in a thread event.
type EventActorKind string

const (
	EventActorAgent   EventActorKind = "agent"
	EventActorHuman   EventActorKind = "human"
	EventActorGateway EventActorKind = "gateway"
	EventActorSystem  EventActorKind = "system"
)

// AllEventActorKinds returns every event actor kind.
func AllEventActorKinds() []EventActorKind {
	return []EventActorKind{EventActorAgent, EventActorHuman, EventActorGateway, EventActorSystem}
}

// Valid reports whether k is one of the four EventActorKind values.
func (k EventActorKind) Valid() bool { return inList(k, AllEventActorKinds()) }

// ParseEventActorKind maps English or legacy French actor kinds to EventActorKind.
// The legacy "operateur" value maps to EventActorHuman.
func ParseEventActorKind(raw string) (EventActorKind, bool) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "agent":
		return EventActorAgent, true
	case "human", "humain", "operateur", "operator":
		return EventActorHuman, true
	case "gateway", "passerelle":
		return EventActorGateway, true
	case "system", "systeme":
		return EventActorSystem, true
	default:
		return "", false
	}
}

// EventActor identifies who triggered a thread event.
type EventActor struct {
	Kind EventActorKind `json:"kind,omitempty"`
	Name string         `json:"name,omitempty"`
}

// InviteCause is the closed list of reasons an invited event occurred.
type InviteCause string

const (
	InviteCauseRequested       InviteCause = "requested"
	InviteCauseLaunch          InviteCause = "launch"
	InviteCauseHandoff         InviteCause = "handoff"
	InviteCauseCreditExhausted InviteCause = "credit_exhausted"
	InviteCauseCreditMoved     InviteCause = "credit_moved"
	InviteCauseTurnCutWait     InviteCause = "turn_cut_wait"
	InviteCauseZDR             InviteCause = "zdr"
	InviteCauseWakeFailed      InviteCause = "wake_failed"
	InviteCauseGateway         InviteCause = "gateway"
)

// AllInviteCauses returns every invite cause.
func AllInviteCauses() []InviteCause {
	return []InviteCause{
		InviteCauseRequested, InviteCauseLaunch, InviteCauseHandoff,
		InviteCauseCreditExhausted, InviteCauseCreditMoved, InviteCauseTurnCutWait,
		InviteCauseZDR, InviteCauseWakeFailed, InviteCauseGateway,
	}
}

// Valid reports whether c is in the closed InviteCause list.
func (c InviteCause) Valid() bool { return inList(c, AllInviteCauses()) }

// JoinCause is the closed list of reasons a joined event occurred.
type JoinCause string

const (
	JoinCauseRequested JoinCause = "requested"
	JoinCauseLaunch    JoinCause = "launch"
	JoinCauseGateway   JoinCause = "gateway"
)

// AllJoinCauses returns every join cause.
func AllJoinCauses() []JoinCause {
	return []JoinCause{JoinCauseRequested, JoinCauseLaunch, JoinCauseGateway}
}

// Valid reports whether c is in the closed JoinCause list.
func (c JoinCause) Valid() bool { return inList(c, AllJoinCauses()) }

// RemoveCause is the closed list of reasons a removed event occurred.
type RemoveCause string

const (
	RemoveCauseRequested    RemoveCause = "requested"
	RemoveCauseLeftSelf     RemoveCause = "left_self"
	RemoveCauseAvailability RemoveCause = "availability"
	RemoveCauseTeam         RemoveCause = "team"
	RemoveCauseDeparture    RemoveCause = "departure"
	RemoveCauseSystem       RemoveCause = "system"
	RemoveCauseSessionEnded RemoveCause = "session_ended"
	RemoveCauseMuted        RemoveCause = "muted"
	RemoveCauseGateway      RemoveCause = "gateway"
)

// AllRemoveCauses returns every remove cause.
func AllRemoveCauses() []RemoveCause {
	return []RemoveCause{
		RemoveCauseRequested, RemoveCauseLeftSelf, RemoveCauseAvailability,
		RemoveCauseTeam, RemoveCauseDeparture, RemoveCauseSystem,
		RemoveCauseSessionEnded, RemoveCauseMuted, RemoveCauseGateway,
	}
}

// Valid reports whether c is in the closed RemoveCause list.
func (c RemoveCause) Valid() bool { return inList(c, AllRemoveCauses()) }

// GatewayStep is the closed list of guest gateway lifecycle steps.
type GatewayStep string

const (
	GatewayStepCode     GatewayStep = "code"
	GatewayStepRevoked  GatewayStep = "revoked"
	GatewayStepExtended GatewayStep = "extended"
	GatewayStepEntry    GatewayStep = "entry"
	GatewayStepSoon     GatewayStep = "soon"
	GatewayStepExpired  GatewayStep = "expired"
)

// AllGatewaySteps returns every gateway step.
func AllGatewaySteps() []GatewayStep {
	return []GatewayStep{
		GatewayStepCode, GatewayStepRevoked, GatewayStepExtended,
		GatewayStepEntry, GatewayStepSoon, GatewayStepExpired,
	}
}

// Valid reports whether s is in the closed GatewayStep list.
func (s GatewayStep) Valid() bool { return inList(s, AllGatewaySteps()) }

// InvitePendingState aliases apiv3.InvitePendingState so domain, httpapi, and
// connector share the closed list defined once in shared/apiv3.
type InvitePendingState = apiv3.InvitePendingState

// Pending invitation states.
const (
	InvitePendingStatePending  = apiv3.InvitePendingStatePending
	InvitePendingStateExpired  = apiv3.InvitePendingStateExpired
	InvitePendingStateAccepted = apiv3.InvitePendingStateAccepted
)

// AllInvitePendingStates returns every pending invitation state.
func AllInvitePendingStates() []InvitePendingState { return apiv3.AllInvitePendingStates() }

// InviteApprovalAction is the closed list of invite approval actions.
type InviteApprovalAction string

const (
	InviteApprovalThreadOnly InviteApprovalAction = "thread_only"
	InviteApprovalLendTeam   InviteApprovalAction = "lend_team"
)

// AllInviteApprovalActions returns every invite approval action.
func AllInviteApprovalActions() []InviteApprovalAction {
	return []InviteApprovalAction{InviteApprovalThreadOnly, InviteApprovalLendTeam}
}

// Valid reports whether a is in the closed InviteApprovalAction list.
func (a InviteApprovalAction) Valid() bool { return inList(a, AllInviteApprovalActions()) }

// GatewayProposalState is the closed list of decided gateway proposal states.
type GatewayProposalState string

const (
	GatewayProposalStateApproved GatewayProposalState = "approved"
	GatewayProposalStateRejected GatewayProposalState = "rejected"
)

// AllGatewayProposalStates returns every decided gateway proposal state.
func AllGatewayProposalStates() []GatewayProposalState {
	return []GatewayProposalState{GatewayProposalStateApproved, GatewayProposalStateRejected}
}

// Valid reports whether s is in the closed GatewayProposalState list.
func (s GatewayProposalState) Valid() bool { return inList(s, AllGatewayProposalStates()) }

// WakeWhat is the closed list of wake event sub-kinds.
type WakeWhat string

const (
	WakeWhatSet        WakeWhat = "set"
	WakeWhatStop       WakeWhat = "stop"
	WakeWhatOccurrence WakeWhat = "occurrence"
)

// AllWakeWhats returns every wake event sub-kind.
func AllWakeWhats() []WakeWhat {
	return []WakeWhat{WakeWhatSet, WakeWhatStop, WakeWhatOccurrence}
}

// Valid reports whether w is in the closed WakeWhat list.
func (w WakeWhat) Valid() bool { return inList(w, AllWakeWhats()) }

// LaunchFailureState is the closed list of structured launch failure states.
type LaunchFailureState string

const (
	LaunchFailureStateFailed   LaunchFailureState = "failed"
	LaunchFailureStateRejected LaunchFailureState = "rejected"
)

// AllLaunchFailureStates returns every launch failure state.
func AllLaunchFailureStates() []LaunchFailureState {
	return []LaunchFailureState{LaunchFailureStateFailed, LaunchFailureStateRejected}
}

// Valid reports whether s is in the closed LaunchFailureState list.
func (s LaunchFailureState) Valid() bool { return inList(s, AllLaunchFailureStates()) }

// DocumentAction is the closed list of document lifecycle actions.
type DocumentAction string

const (
	DocumentActionReady  DocumentAction = "ready"
	DocumentActionAttach DocumentAction = "attach"
	DocumentActionDetach DocumentAction = "detach"
)

// AllDocumentActions returns every document lifecycle action.
func AllDocumentActions() []DocumentAction {
	return []DocumentAction{DocumentActionReady, DocumentActionAttach, DocumentActionDetach}
}

// Valid reports whether a is in the closed DocumentAction list.
func (a DocumentAction) Valid() bool { return inList(a, AllDocumentActions()) }

// DocumentArchiveAction is the closed list of document archive actions.
type DocumentArchiveAction string

const (
	DocumentArchiveActionArchive DocumentArchiveAction = "archive"
	DocumentArchiveActionRestore DocumentArchiveAction = "restore"
)

// AllDocumentArchiveActions returns every document archive action.
func AllDocumentArchiveActions() []DocumentArchiveAction {
	return []DocumentArchiveAction{DocumentArchiveActionArchive, DocumentArchiveActionRestore}
}

// Valid reports whether a is in the closed DocumentArchiveAction list.
func (a DocumentArchiveAction) Valid() bool { return inList(a, AllDocumentArchiveActions()) }

// DocumentPinAction is the closed list of document pin actions.
type DocumentPinAction string

const (
	DocumentPinActionPin   DocumentPinAction = "pin"
	DocumentPinActionUnpin DocumentPinAction = "unpin"
)

// AllDocumentPinActions returns every document pin action.
func AllDocumentPinActions() []DocumentPinAction {
	return []DocumentPinAction{DocumentPinActionPin, DocumentPinActionUnpin}
}

// Valid reports whether a is in the closed DocumentPinAction list.
func (a DocumentPinAction) Valid() bool { return inList(a, AllDocumentPinActions()) }

// BlockDecisionStatus is the closed list of block review status values.
type BlockDecisionStatus string

const (
	BlockDecisionKept      BlockDecisionStatus = "kept"
	BlockDecisionDiscarded BlockDecisionStatus = "discarded"
	BlockDecisionToRedo    BlockDecisionStatus = "to_redo"
	BlockDecisionToReview  BlockDecisionStatus = "to_review"
)

// AllBlockDecisionStatuses returns every block review status value.
func AllBlockDecisionStatuses() []BlockDecisionStatus {
	return []BlockDecisionStatus{
		BlockDecisionKept, BlockDecisionDiscarded, BlockDecisionToRedo, BlockDecisionToReview,
	}
}

// Valid reports whether s is in the closed BlockDecisionStatus list.
func (s BlockDecisionStatus) Valid() bool { return inList(s, AllBlockDecisionStatuses()) }

// ThreadEvent is the closed sum type of all typed system thread events.
type ThreadEvent interface {
	Kind() EventKind
	Required() error
	threadEvent()
}
