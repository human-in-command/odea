package domain

import (
	"fmt"

	"odea/shared/apiv3"
)

type ThreadToLink struct {
	Thread      Thread
	HasCrew     bool
	Invitations int
}

func CheckThreadLinkedByOwner(actor Actor) *Refusal {
	if actor.Kind == ActorOperator && actor.UserID > 0 {
		return nil
	}
	return Forbidden(apiv3.CodeAccessDenied, "Only the owner of a structure links a thread to a crew: it opens its past to new readers.",
		"Ask the owner to link it.")
}

func ThreadNotOfCrew(key PlanThreadKey) *Refusal {
	return NotFound(apiv3.CodeNotFound, fmt.Sprintf("The plan of this crew has no standing thread %q.", key),
		"Read the crew again and name one of its standing threads.")
}

func ThreadToLinkNotFound(threadID int64) *Refusal {
	return NotFound(apiv3.CodeNotFound, fmt.Sprintf("Thread %d was not found.", threadID), "Choose one of your open threads.")
}

func (found ThreadToLink) Check(ownerUserID int64) *Refusal {
	thread := found.Thread
	switch {
	case thread.OwnerUserID == nil || *thread.OwnerUserID != ownerUserID:
		return ThreadToLinkNotFound(thread.ID)
	case thread.Scope != ThreadScopePersonal:
		return Conflict(apiv3.CodeTeamAccess, "This thread is shared with a team: the seats of a crew cannot read there.", "Choose a thread of your own.")
	case thread.ArchivedAt != nil || thread.State == ThreadStateArchived:
		return Conflict(apiv3.CodeThreadArchived, "This thread is archived.", "Choose an open thread.")
	case thread.State != ThreadStateOpen:
		return Conflict(apiv3.CodeThreadClosed, "This thread is closed.", "Reopen it first, or choose an open thread.")
	case found.HasCrew:
		return Conflict(apiv3.CodeAlreadyTaken, "This thread already belongs to a crew, or belonged to one: it is not linked a second time.",
			"Choose another thread.")
	}
	return nil
}
