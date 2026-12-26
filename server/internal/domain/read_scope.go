package domain

// WorkingReadKind names the five working-screen read families whose scope
// depends strictly on ownership, team membership, and participation.
// Platform administrator privilege is never an input.
type WorkingReadKind string

const (
	// WorkingReadTeamThread covers team threads, their messages and their
	// documents: list, detail, requests, and working state.
	WorkingReadTeamThread WorkingReadKind = "team_thread"
	// WorkingReadServedWelcome covers the welcome sheet served to a session.
	WorkingReadServedWelcome WorkingReadKind = "served_welcome"
	// WorkingReadActivityJournal covers personal entries in the activity journal.
	WorkingReadActivityJournal WorkingReadKind = "activity_journal"
	// WorkingReadAccountResources covers subscriptions, quotas, and machine details.
	WorkingReadAccountResources WorkingReadKind = "account_resources"
	// WorkingReadProjectWork covers sessions, their activity, their incidents,
	// and the machines of a project.
	WorkingReadProjectWork WorkingReadKind = "project_work"
)

// AllWorkingReadKinds returns every valid WorkingReadKind.
func AllWorkingReadKinds() []WorkingReadKind {
	return []WorkingReadKind{
		WorkingReadTeamThread,
		WorkingReadServedWelcome,
		WorkingReadActivityJournal,
		WorkingReadAccountResources,
		WorkingReadProjectWork,
	}
}

// Valid reports whether k belongs to the closed WorkingReadKind list.
func (k WorkingReadKind) Valid() bool { return inList(k, AllWorkingReadKinds()) }

// WorkingReadRelation describes the caller's relationship to a working
// resource. Platform administrator privilege is intentionally absent: working
// reads answer from ownership, team membership, and participation only.
type WorkingReadRelation struct {
	Owner                bool
	TeamMember           bool
	OrgGuest             bool
	Participant          bool
	TeamParticipantsOnly bool
	SharedOpenThread     bool
}

// CanReadWorkingResource decides whether a caller with relation rel may read a
// working resource of kind. Administrator privilege is not an input.
func CanReadWorkingResource(kind WorkingReadKind, rel WorkingReadRelation) bool {
	switch kind {
	case WorkingReadTeamThread:
		if rel.Owner || rel.Participant {
			return true
		}
		if rel.TeamParticipantsOnly {
			return false
		}
		return rel.TeamMember && !rel.OrgGuest
	case WorkingReadServedWelcome:
		return rel.Owner
	case WorkingReadActivityJournal:
		return rel.Owner
	case WorkingReadAccountResources:
		return rel.Owner
	case WorkingReadProjectWork:
		if rel.Owner {
			return true
		}
		return rel.SharedOpenThread && !rel.OrgGuest
	default:
		return false
	}
}

// AdminReadKind names the metadata-only reads granted by the platform
// administrator right. None of them exposes user content, messages, documents,
// subscriptions, or another user's agent names.
type AdminReadKind string

const (
	AdminReadAccounts       AdminReadKind = "accounts"
	AdminReadMachines       AdminReadKind = "machines"
	AdminReadCounts         AdminReadKind = "counts"
	AdminReadServerActivity AdminReadKind = "server_activity"
)

// AllAdminReadKinds returns every valid AdminReadKind.
func AllAdminReadKinds() []AdminReadKind {
	return []AdminReadKind{
		AdminReadAccounts,
		AdminReadMachines,
		AdminReadCounts,
		AdminReadServerActivity,
	}
}

// Valid reports whether k belongs to the closed AdminReadKind list.
func (k AdminReadKind) Valid() bool { return inList(k, AllAdminReadKinds()) }

// CanReadAdminResource reports whether actor may read an administration
// metadata resource. Only a platform administrator signed in to the interface
// is granted access.
func CanReadAdminResource(actor Actor, kind AdminReadKind) bool {
	if !actor.CanAdmin() {
		return false
	}
	return kind.Valid()
}

// CanNameAgentInAdminCard reports whether an agent owned by agentOwnerUserID
// may be named on an administration telemetry card (commands, guardrails) read
// by viewerUserID. Installation totals keep counting every agent, while
// per-agent lists name only the reader's own agents.
func CanNameAgentInAdminCard(viewerUserID, agentOwnerUserID int64) bool {
	return viewerUserID > 0 && agentOwnerUserID > 0 && viewerUserID == agentOwnerUserID
}

// FilterCommandUsageAgentsForViewer keeps only the reader's own agents in
// w.ByAgent while preserving installation-wide Totals and ByCommand.
func FilterCommandUsageAgentsForViewer(w *CommandUsageWindow, viewerUserID int64) {
	if w == nil || len(w.ByAgent) == 0 {
		return
	}
	kept := make([]CommandAgentStats, 0, len(w.ByAgent))
	for _, a := range w.ByAgent {
		if CanNameAgentInAdminCard(viewerUserID, a.OwnerUserID) {
			kept = append(kept, a)
		}
	}
	w.ByAgent = kept
}

// FilterConductAgentsForViewer keeps only the reader's own agents in
// w.ByAgent while preserving installation-wide Totals and ByRule.
func FilterConductAgentsForViewer(w *ConductWindowReport, viewerUserID int64) {
	if w == nil || len(w.ByAgent) == 0 {
		return
	}
	kept := make([]ConductAgentStats, 0, len(w.ByAgent))
	for _, a := range w.ByAgent {
		if CanNameAgentInAdminCard(viewerUserID, a.OwnerUserID) {
			kept = append(kept, a)
		}
	}
	w.ByAgent = kept
}
