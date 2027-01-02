package domain

import "odea/shared/apiv3"

const (
	InviteHistoryWithheld = "This thread is linked to a crew: the agent you invited reads from its entry, without the history. Only the owner of the thread can open the past, by inviting it."
	InviteAlreadyThere    = "This agent is already in the thread and still reads from its entry. To open the past, the owner removes it from the thread, then invites it again."
)

type ThreadInvitation struct {
	IsFromOwner       bool
	HasHistory        bool
	AccountID         int64
	IsPerson          bool
	Present           *ThreadParticipant
	FirstNewMessageID int64
}

func (entry PlanThreadEntry) invited(invitation ThreadInvitation) CrewMember {
	switch {
	case invitation.AccountID != entry.OwnerUserID:
		return CrewMember{Party: PlanPartyOutside}
	case invitation.IsPerson:
		return CrewMember{Party: PlanPartyOwner}
	case entry.HeldSeat != "":
		return CrewMember{Party: PlanPartySeat, Seat: entry.HeldSeat}
	default:
		return CrewMember{Party: PlanPartyOwnerAgents}
	}
}

func (entry PlanThreadEntry) InvitedReadsFrom(invitation ThreadInvitation) int64 {
	member := entry.invited(invitation)
	opensPast := member.Party == PlanPartyOwner || entry.Approval.opensPastTo(member.reader())
	switch {
	case entry.Approval.IsLinked && member.Party == PlanPartySeat && opensPast:
		return 0
	case entry.Approval.IsLinked && invitation.Present != nil:
		return invitation.Present.ReadsFrom
	case invitation.HasHistory && (opensPast || invitation.IsFromOwner):
		return 0
	default:
		return invitation.FirstNewMessageID
	}
}

func (invitation ThreadInvitation) HistoryWarning(readsFrom int64) (InviteWarningCode, string) {
	switch {
	case !invitation.HasHistory || readsFrom == 0:
		return "", ""
	case invitation.Present != nil:
		return InviteWarningAlreadyPresentWithoutHistory, InviteAlreadyThere
	default:
		return InviteWarningHistoryWithheld, InviteHistoryWithheld
	}
}

func (entry PlanThreadEntry) JoinedReadsFrom(actor Actor, present *ThreadParticipant) int64 {
	if !entry.Approval.IsLinked || present == nil || entry.LetsIn(actor) {
		return 0
	}
	return present.ReadsFrom
}

func (approval ThreadApproval) CheckAccess(access ThreadAccess) *Refusal {
	if !approval.IsLinked || access != ThreadAccessFree {
		return nil
	}
	return Conflict(apiv3.CodeThreadInviteOnly,
		"This thread is linked to a crew: with a free access, agents its owner did not approve would read its past.",
		"Leave the thread on 'invitation', and invite who should join it.")
}
