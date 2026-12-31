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

type EventKind string

const (
	EventKindOpened                 EventKind = "opened"
	EventKindAccessChanged          EventKind = "access_changed"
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
	EventKindQuestionExpired        EventKind = "question_expired"
	EventKindAnswerAutomatic        EventKind = "answer_automatic"
	EventKindAnswerCorrected        EventKind = "answer_corrected"
	EventKindWake                   EventKind = "wake"
	EventKindWaitingTurn            EventKind = "waiting_turn"
	EventKindSecretForHuman         EventKind = "secret_for_human"
	EventKindDocument               EventKind = "document"
	EventKindBlockStatus            EventKind = "block_status"
	EventKindBlockRemark            EventKind = "block_remark"
	EventKindDocumentRemark         EventKind = "document_remark"
	EventKindStepAdded              EventKind = "step_added"
	EventKindStepStatus             EventKind = "step_status"
	EventKindStepRemoved            EventKind = "step_removed"
)

var allEventKinds = []EventKind{
	EventKindOpened,
	EventKindAccessChanged,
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
	EventKindQuestionExpired,
	EventKindAnswerAutomatic,
	EventKindAnswerCorrected,
	EventKindWake,
	EventKindWaitingTurn,
	EventKindSecretForHuman,
	EventKindDocument,
	EventKindBlockStatus,
	EventKindBlockRemark,
	EventKindDocumentRemark,
	EventKindStepAdded,
	EventKindStepStatus,
	EventKindStepRemoved,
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
	"etape_ajout":       EventKindStepAdded,
	"etape_statut":      EventKindStepStatus,
	"etape_retrait":     EventKindStepRemoved,
}

func AllEventKinds() []EventKind {
	out := make([]EventKind, len(allEventKinds))
	copy(out, allEventKinds)
	return out
}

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

type EventActorKind string

const (
	EventActorAgent   EventActorKind = "agent"
	EventActorHuman   EventActorKind = "human"
	EventActorGateway EventActorKind = "gateway"
	EventActorSystem  EventActorKind = "system"
)

func AllEventActorKinds() []EventActorKind {
	return []EventActorKind{EventActorAgent, EventActorHuman, EventActorGateway, EventActorSystem}
}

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

type EventActor struct {
	Kind EventActorKind `json:"kind,omitempty"`
	Name string         `json:"name,omitempty"`
}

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

func AllInviteCauses() []InviteCause {
	return []InviteCause{
		InviteCauseRequested, InviteCauseLaunch, InviteCauseHandoff,
		InviteCauseCreditExhausted, InviteCauseCreditMoved, InviteCauseTurnCutWait,
		InviteCauseZDR, InviteCauseWakeFailed, InviteCauseGateway,
	}
}

func (c InviteCause) Valid() bool { return inList(c, AllInviteCauses()) }

type JoinCause string

const (
	JoinCauseRequested JoinCause = "requested"
	JoinCauseLaunch    JoinCause = "launch"
	JoinCauseGateway   JoinCause = "gateway"
)

func AllJoinCauses() []JoinCause {
	return []JoinCause{JoinCauseRequested, JoinCauseLaunch, JoinCauseGateway}
}

func (c JoinCause) Valid() bool { return inList(c, AllJoinCauses()) }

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

func AllRemoveCauses() []RemoveCause {
	return []RemoveCause{
		RemoveCauseRequested, RemoveCauseLeftSelf, RemoveCauseAvailability,
		RemoveCauseTeam, RemoveCauseDeparture, RemoveCauseSystem,
		RemoveCauseSessionEnded, RemoveCauseMuted, RemoveCauseGateway,
	}
}

func (c RemoveCause) Valid() bool { return inList(c, AllRemoveCauses()) }

type GatewayStep string

const (
	GatewayStepCode     GatewayStep = "code"
	GatewayStepRevoked  GatewayStep = "revoked"
	GatewayStepExtended GatewayStep = "extended"
	GatewayStepEntry    GatewayStep = "entry"
	GatewayStepSoon     GatewayStep = "soon"
	GatewayStepExpired  GatewayStep = "expired"
)

func AllGatewaySteps() []GatewayStep {
	return []GatewayStep{
		GatewayStepCode, GatewayStepRevoked, GatewayStepExtended,
		GatewayStepEntry, GatewayStepSoon, GatewayStepExpired,
	}
}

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

func AllInvitePendingStates() []InvitePendingState { return apiv3.AllInvitePendingStates() }

type InviteApprovalAction string

const (
	InviteApprovalThreadOnly InviteApprovalAction = "thread_only"
	InviteApprovalLendTeam   InviteApprovalAction = "lend_team"
)

func AllInviteApprovalActions() []InviteApprovalAction {
	return []InviteApprovalAction{InviteApprovalThreadOnly, InviteApprovalLendTeam}
}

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

func (s GatewayProposalState) Valid() bool { return inList(s, AllGatewayProposalStates()) }

type WakeWhat string

const (
	WakeWhatSet        WakeWhat = "set"
	WakeWhatStop       WakeWhat = "stop"
	WakeWhatOccurrence WakeWhat = "occurrence"
)

func AllWakeWhats() []WakeWhat {
	return []WakeWhat{WakeWhatSet, WakeWhatStop, WakeWhatOccurrence}
}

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

func (s LaunchFailureState) Valid() bool { return inList(s, AllLaunchFailureStates()) }

type DocumentAction string

const (
	DocumentActionReady  DocumentAction = "ready"
	DocumentActionAttach DocumentAction = "attach"
	DocumentActionDetach DocumentAction = "detach"
)

func AllDocumentActions() []DocumentAction {
	return []DocumentAction{DocumentActionReady, DocumentActionAttach, DocumentActionDetach}
}

func (a DocumentAction) Valid() bool { return inList(a, AllDocumentActions()) }

type DocumentArchiveAction string

const (
	DocumentArchiveActionArchive DocumentArchiveAction = "archive"
	DocumentArchiveActionRestore DocumentArchiveAction = "restore"
)

func AllDocumentArchiveActions() []DocumentArchiveAction {
	return []DocumentArchiveAction{DocumentArchiveActionArchive, DocumentArchiveActionRestore}
}

func (a DocumentArchiveAction) Valid() bool { return inList(a, AllDocumentArchiveActions()) }

type DocumentPinAction string

const (
	DocumentPinActionPin   DocumentPinAction = "pin"
	DocumentPinActionUnpin DocumentPinAction = "unpin"
)

func AllDocumentPinActions() []DocumentPinAction {
	return []DocumentPinAction{DocumentPinActionPin, DocumentPinActionUnpin}
}

func (a DocumentPinAction) Valid() bool { return inList(a, AllDocumentPinActions()) }

type BlockDecisionStatus string

const (
	BlockDecisionKept      BlockDecisionStatus = "kept"
	BlockDecisionDiscarded BlockDecisionStatus = "discarded"
	BlockDecisionToRedo    BlockDecisionStatus = "to_redo"
	BlockDecisionToReview  BlockDecisionStatus = "to_review"
)

func AllBlockDecisionStatuses() []BlockDecisionStatus {
	return []BlockDecisionStatus{
		BlockDecisionKept, BlockDecisionDiscarded, BlockDecisionToRedo, BlockDecisionToReview,
	}
}

func (s BlockDecisionStatus) Valid() bool { return inList(s, AllBlockDecisionStatuses()) }

type ThreadEvent interface {
	Kind() EventKind
	Required() error
	threadEvent()
}
