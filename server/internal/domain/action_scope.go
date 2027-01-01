package domain

type SessionActionKind string

const (
	SessionActionStop                  SessionActionKind = "stop"
	SessionActionCancelLaunch          SessionActionKind = "cancel_launch"
	SessionActionChangeRole            SessionActionKind = "change_role"
	SessionActionChangeEffort          SessionActionKind = "change_effort"
	SessionActionChangeRuntimeSettings SessionActionKind = "change_runtime_settings"
	SessionActionHandoff               SessionActionKind = "handoff"
)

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

func (k SessionActionKind) Valid() bool { return inList(k, AllSessionActionKinds()) }

// Platform administrator status is never an input.
type SessionActionRelation struct {
	Owner bool
}

func CanPerformSessionAction(action SessionActionKind, rel SessionActionRelation) bool {
	if !action.Valid() {
		return false
	}
	return rel.Owner
}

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

func (k ThreadActionKind) Valid() bool { return inList(k, AllThreadActionKinds()) }

// Platform administrator status is never an input.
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
