package messaging

import "odea/server/internal/domain"

type threadEntryInput struct {
	ThreadID int64
	Reason   string
	Confirm  bool
}

type participantRemovalInput struct {
	ThreadID int64
	AgentRef string
}

type threadGoalInput struct {
	ThreadID        int64
	Goal            string
	RequireOperable bool
}

type threadRenameInput struct {
	Thread   domain.ThreadSummary `json:"-"`
	ThreadID int64
	Subject  string
}

func openSubject(input CreateThreadInput) string {
	scope := domain.ThreadScopePersonal
	if input.TeamID != nil && *input.TeamID > 0 {
		scope = domain.ThreadScopeTeam
	}
	access, refusal := domain.ResolveInitialThreadAccess(input.Access, scope)
	if refusal != nil || access != domain.ThreadAccessFree {
		return ""
	}
	return input.Subject
}
