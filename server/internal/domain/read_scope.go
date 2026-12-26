package domain

type WorkingReadKind string

const (
	WorkingReadTeamThread       WorkingReadKind = "team_thread"
	WorkingReadServedWelcome    WorkingReadKind = "served_welcome"
	WorkingReadActivityJournal  WorkingReadKind = "activity_journal"
	WorkingReadAccountResources WorkingReadKind = "account_resources"
	WorkingReadProjectWork      WorkingReadKind = "project_work"
)

func AllWorkingReadKinds() []WorkingReadKind {
	return []WorkingReadKind{
		WorkingReadTeamThread,
		WorkingReadServedWelcome,
		WorkingReadActivityJournal,
		WorkingReadAccountResources,
		WorkingReadProjectWork,
	}
}

func (k WorkingReadKind) Valid() bool { return inList(k, AllWorkingReadKinds()) }

type WorkingReadRelation struct {
	Owner                bool
	TeamMember           bool
	OrgGuest             bool
	Participant          bool
	TeamParticipantsOnly bool
	SharedOpenThread     bool
}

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

type AdminReadKind string

const (
	AdminReadAccounts       AdminReadKind = "accounts"
	AdminReadMachines       AdminReadKind = "machines"
	AdminReadCounts         AdminReadKind = "counts"
	AdminReadServerActivity AdminReadKind = "server_activity"
)

func AllAdminReadKinds() []AdminReadKind {
	return []AdminReadKind{
		AdminReadAccounts,
		AdminReadMachines,
		AdminReadCounts,
		AdminReadServerActivity,
	}
}

func (k AdminReadKind) Valid() bool { return inList(k, AllAdminReadKinds()) }

func CanReadAdminResource(actor Actor, kind AdminReadKind) bool {
	if !actor.CanAdmin() {
		return false
	}
	return kind.Valid()
}

func CanNameAgentInAdminCard(viewerUserID, agentOwnerUserID int64) bool {
	return viewerUserID > 0 && agentOwnerUserID > 0 && viewerUserID == agentOwnerUserID
}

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
