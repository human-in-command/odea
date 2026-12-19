package domain

import (
	"errors"
	"strings"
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

// Valid reports whether k is one of the four EventActorKind values.
func (k EventActorKind) Valid() bool {
	switch k {
	case EventActorAgent, EventActorHuman, EventActorGateway, EventActorSystem:
		return true
	default:
		return false
	}
}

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

// Valid reports whether c is in the closed InviteCause list.
func (c InviteCause) Valid() bool {
	switch c {
	case InviteCauseRequested, InviteCauseLaunch, InviteCauseHandoff,
		InviteCauseCreditExhausted, InviteCauseCreditMoved, InviteCauseTurnCutWait, InviteCauseZDR,
		InviteCauseWakeFailed, InviteCauseGateway:
		return true
	default:
		return false
	}
}

// JoinCause is the closed list of reasons a joined event occurred.
type JoinCause string

const (
	JoinCauseRequested JoinCause = "requested"
	JoinCauseLaunch    JoinCause = "launch"
	JoinCauseGateway   JoinCause = "gateway"
)

// Valid reports whether c is in the closed JoinCause list.
func (c JoinCause) Valid() bool {
	switch c {
	case JoinCauseRequested, JoinCauseLaunch, JoinCauseGateway:
		return true
	default:
		return false
	}
}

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

// Valid reports whether c is in the closed RemoveCause list.
func (c RemoveCause) Valid() bool {
	switch c {
	case RemoveCauseRequested, RemoveCauseLeftSelf, RemoveCauseAvailability,
		RemoveCauseTeam, RemoveCauseDeparture, RemoveCauseSystem,
		RemoveCauseSessionEnded, RemoveCauseMuted, RemoveCauseGateway:
		return true
	default:
		return false
	}
}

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

// Valid reports whether s is in the closed GatewayStep list.
func (s GatewayStep) Valid() bool {
	switch s {
	case GatewayStepCode, GatewayStepRevoked, GatewayStepExtended,
		GatewayStepEntry, GatewayStepSoon, GatewayStepExpired:
		return true
	default:
		return false
	}
}

// InvitePendingState is the closed list of pending invitation states on an invited event.
type InvitePendingState string

const (
	InvitePendingStatePending  InvitePendingState = "pending"
	InvitePendingStateExpired  InvitePendingState = "expired"
	InvitePendingStateAccepted InvitePendingState = "accepted"
)

// Valid reports whether s is in the closed InvitePendingState list.
func (s InvitePendingState) Valid() bool {
	switch s {
	case InvitePendingStatePending, InvitePendingStateExpired, InvitePendingStateAccepted:
		return true
	default:
		return false
	}
}

// InviteApprovalAction is the closed list of invite approval actions.
type InviteApprovalAction string

const (
	InviteApprovalThreadOnly InviteApprovalAction = "thread_only"
	InviteApprovalLendTeam   InviteApprovalAction = "lend_team"
)

// Valid reports whether a is in the closed InviteApprovalAction list.
func (a InviteApprovalAction) Valid() bool {
	return a == InviteApprovalThreadOnly || a == InviteApprovalLendTeam
}

// GatewayProposalState is the closed list of decided gateway proposal states.
type GatewayProposalState string

const (
	GatewayProposalStateApproved GatewayProposalState = "approved"
	GatewayProposalStateRejected GatewayProposalState = "rejected"
)

// Valid reports whether s is in the closed GatewayProposalState list.
func (s GatewayProposalState) Valid() bool {
	return s == GatewayProposalStateApproved || s == GatewayProposalStateRejected
}

// WakeWhat is the closed list of wake event sub-kinds.
type WakeWhat string

const (
	WakeWhatSet        WakeWhat = "set"
	WakeWhatStop       WakeWhat = "stop"
	WakeWhatOccurrence WakeWhat = "occurrence"
)

// Valid reports whether w is in the closed WakeWhat list.
func (w WakeWhat) Valid() bool {
	return w == WakeWhatSet || w == WakeWhatStop || w == WakeWhatOccurrence
}

// LaunchFailureState is the closed list of structured launch failure states.
type LaunchFailureState string

const (
	LaunchFailureStateFailed   LaunchFailureState = "failed"
	LaunchFailureStateRejected LaunchFailureState = "rejected"
)

// Valid reports whether s is in the closed LaunchFailureState list.
func (s LaunchFailureState) Valid() bool {
	return s == LaunchFailureStateFailed || s == LaunchFailureStateRejected
}

// DocumentAction is the closed list of document lifecycle actions.
type DocumentAction string

const (
	DocumentActionReady  DocumentAction = "ready"
	DocumentActionAttach DocumentAction = "attach"
	DocumentActionDetach DocumentAction = "detach"
)

// Valid reports whether a is in the closed DocumentAction list.
func (a DocumentAction) Valid() bool {
	return a == DocumentActionReady || a == DocumentActionAttach || a == DocumentActionDetach
}

// DocumentArchiveAction is the closed list of document archive actions.
type DocumentArchiveAction string

const (
	DocumentArchiveActionArchive DocumentArchiveAction = "archive"
	DocumentArchiveActionRestore DocumentArchiveAction = "restore"
)

// Valid reports whether a is in the closed DocumentArchiveAction list.
func (a DocumentArchiveAction) Valid() bool {
	return a == DocumentArchiveActionArchive || a == DocumentArchiveActionRestore
}

// DocumentPinAction is the closed list of document pin actions.
type DocumentPinAction string

const (
	DocumentPinActionPin   DocumentPinAction = "pin"
	DocumentPinActionUnpin DocumentPinAction = "unpin"
)

// Valid reports whether a is in the closed DocumentPinAction list.
func (a DocumentPinAction) Valid() bool {
	return a == DocumentPinActionPin || a == DocumentPinActionUnpin
}

// BlockDecisionStatus is the closed list of block review status values.
type BlockDecisionStatus string

const (
	BlockDecisionKept      BlockDecisionStatus = "kept"
	BlockDecisionDiscarded BlockDecisionStatus = "discarded"
	BlockDecisionToRedo    BlockDecisionStatus = "to_redo"
	BlockDecisionToReview  BlockDecisionStatus = "to_review"
)

// Valid reports whether s is in the closed BlockDecisionStatus list.
func (s BlockDecisionStatus) Valid() bool {
	switch s {
	case BlockDecisionKept, BlockDecisionDiscarded, BlockDecisionToRedo, BlockDecisionToReview:
		return true
	default:
		return false
	}
}

// ThreadEvent is the closed sum type of all typed system thread events.
type ThreadEvent interface {
	Kind() EventKind
	Required() error
	threadEvent()
}
