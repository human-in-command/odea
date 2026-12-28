package domain

// SessionActionKind is the closed list of actions that act on a session or its
// pending launch.
type SessionActionKind string

const (
	SessionActionStop                  SessionActionKind = "stop"
	SessionActionCancelLaunch          SessionActionKind = "cancel_launch"
	SessionActionChangeRole            SessionActionKind = "change_role"
	SessionActionChangeEffort          SessionActionKind = "change_effort"
	SessionActionChangeRuntimeSettings SessionActionKind = "change_runtime_settings"
	SessionActionHandoff               SessionActionKind = "handoff"
)

// AllSessionActionKinds returns the closed list of session actions.
func AllSessionActionKinds() []SessionActionKind {
	return []SessionActionKind{
		SessionActionStop,
		SessionActionCancelLaunch,
		SessionActionChangeRole,
		SessionActionChangeEffort,
		SessionActionChangeRuntimeSettings,
		SessionActionHandoff,
	}
}

// Valid reports whether k is one of the defined session actions.
func (k SessionActionKind) Valid() bool { return inList(k, AllSessionActionKinds()) }

// SessionActionRelation holds the ownership relation of a caller to a session
// or launch action. Platform administrator status is never an input.
type SessionActionRelation struct {
	Owner bool
}

// CanPerformSessionAction reports whether a caller with relation rel may
// perform action on a session or launch action. Only the owner may act.
func CanPerformSessionAction(action SessionActionKind, rel SessionActionRelation) bool {
	if !action.Valid() {
		return false
	}
	return rel.Owner
}

// ThreadActionKind is the closed list of lifecycle and governance actions on
// personal and team threads.
type ThreadActionKind string

const (
	ThreadActionClose              ThreadActionKind = "close"
	ThreadActionReopen             ThreadActionKind = "reopen"
	ThreadActionRename             ThreadActionKind = "rename"
	ThreadActionChangeGoal         ThreadActionKind = "change_goal"
	ThreadActionConfirmGoal        ThreadActionKind = "confirm_goal"
	ThreadActionManageParticipants ThreadActionKind = "manage_participants"
	ThreadActionTakeAnnouncement   ThreadActionKind = "take_announcement"
	ThreadActionOpenTeamThread     ThreadActionKind = "open_team_thread"
	ThreadActionEditDocuments      ThreadActionKind = "edit_documents"
)

// AllThreadActionKinds returns the closed list of thread actions.
func AllThreadActionKinds() []ThreadActionKind {
	return []ThreadActionKind{
		ThreadActionClose,
		ThreadActionReopen,
		ThreadActionRename,
		ThreadActionChangeGoal,
		ThreadActionConfirmGoal,
		ThreadActionManageParticipants,
		ThreadActionTakeAnnouncement,
		ThreadActionOpenTeamThread,
		ThreadActionEditDocuments,
	}
}

// Valid reports whether k is one of the defined thread actions.
func (k ThreadActionKind) Valid() bool { return inList(k, AllThreadActionKinds()) }

// ThreadActionRelation holds the ownership, team membership, and participation
// relation of a caller to a thread or announcement. Platform administrator
// status is never an input.
type ThreadActionRelation struct {
	TeamThread           bool
	Owner                bool
	TeamMember           bool
	OrgGuest             bool
	Participant          bool
	TeamParticipantsOnly bool
}

func VisibleThreadRelation(scope, teamVisibility string, owner, teamMember bool) ThreadActionRelation {
	participantsOnly := scope == ThreadScopeTeam && teamVisibility == "participants"
	return ThreadActionRelation{
		TeamThread:           scope == ThreadScopeTeam,
		Owner:                owner,
		TeamMember:           teamMember,
		Participant:          participantsOnly,
		TeamParticipantsOnly: participantsOnly,
	}
}

// CanPerformThreadAction reports whether a caller with relation rel may
// perform action on a thread or announcement. Personal threads are reserved to
// their owner; team threads and announcements follow team membership (excluding
// organization guests) and thread visibility rules.
func CanPerformThreadAction(action ThreadActionKind, rel ThreadActionRelation) bool {
	if !action.Valid() || rel.OrgGuest {
		return false
	}
	switch action {
	case ThreadActionTakeAnnouncement, ThreadActionOpenTeamThread:
		return rel.TeamThread && rel.TeamMember
	case ThreadActionClose,
		ThreadActionReopen,
		ThreadActionRename,
		ThreadActionChangeGoal,
		ThreadActionConfirmGoal,
		ThreadActionManageParticipants,
		ThreadActionEditDocuments:
		if !rel.TeamThread {
			return rel.Owner
		}
		if rel.Owner {
			return true
		}
		if !rel.TeamMember {
			return false
		}
		return !rel.TeamParticipantsOnly || rel.Participant
	default:
		return false
	}
}
