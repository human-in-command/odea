package domain

import (
	"errors"
	"slices"
	"testing"
	"time"

	"odea/shared/apiv3"
)

func TestWhoInvitesDecidesWhatTheInvitedReads(t *testing.T) {
	t.Parallel()
	const firstNew int64 = 41
	linked := PlanThreadEntry{OwnerUserID: ownerAccount, Approval: ThreadApproval{IsLinked: true, Readers: []ThreadReader{{Party: PlanPartySeat, Seat: "desk"}}}}
	desk, night, free := linked, linked, PlanThreadEntry{}
	desk.HeldSeat, night.HeldSeat = "desk", "night"
	byAgent := ThreadInvitation{HasHistory: true, AccountID: ownerAccount, FirstNewMessageID: firstNew}
	byOwner, without, again, outside := byAgent, byAgent, byAgent, byAgent
	byOwner.IsFromOwner = true
	without.HasHistory = false
	again.IsFromOwner, again.Present = true, &ThreadParticipant{ReadsFrom: 30}
	outside.AccountID = ownerAccount + 1
	for name, tc := range map[string]struct {
		entry      PlanThreadEntry
		invitation ThreadInvitation
		want       int64
	}{
		"an agent invites an agent without a seat":     {linked, byAgent, firstNew},
		"an agent invites a seat that is not approved": {night, byAgent, firstNew},
		"an agent invites an approved seat":            {desk, byAgent, 0},
		"an approved seat invited without the history": {desk, without, 0},
		"an agent invites someone from outside":        {linked, outside, firstNew},
		"the owner invites":                            {linked, byOwner, 0},
		"the owner invites someone already there":      {linked, again, 30},
		"a thread that is not linked":                  {free, byAgent, 0},
		"a thread that is not linked, no history":      {free, without, firstNew},
	} {
		if got := tc.entry.InvitedReadsFrom(tc.invitation); got != tc.want {
			t.Errorf("%s: reads from %d, want %d", name, got, tc.want)
		}
	}
}

func TestJoiningAgainDoesNotOpenThePast(t *testing.T) {
	t.Parallel()
	actor := Actor{Kind: ActorSession, UserID: ownerAccount, AgentID: 3, SessionID: 5}
	linked := PlanThreadEntry{OwnerUserID: ownerAccount, Approval: ThreadApproval{IsLinked: true}}
	present := &ThreadParticipant{ReadsFrom: 30}
	if got := linked.JoinedReadsFrom(actor, present); got != 30 {
		t.Errorf("an agent already bounded reads from %d, want 30", got)
	}
	if got := (PlanThreadEntry{}).JoinedReadsFrom(actor, present); got != 0 {
		t.Errorf("in a thread that is not linked: reads from %d, want 0", got)
	}
}

func TestALinkedThreadIsNeverOpenToAll(t *testing.T) {
	t.Parallel()
	linked := ThreadApproval{IsLinked: true}
	if refusal := linked.CheckAccess(ThreadAccessFree); refusal == nil || refusal.Code != apiv3.CodeThreadInviteOnly {
		t.Errorf("free access to a linked thread: %v", refusal)
	}
	if refusal := linked.CheckAccess(ThreadAccessInvitation); refusal != nil {
		t.Errorf("entry by invitation: %v", refusal)
	}
	if refusal := (ThreadApproval{}).CheckAccess(ThreadAccessFree); refusal != nil {
		t.Errorf("a thread that is not linked: %v", refusal)
	}
}

func TestAGuestWhoCameInBeforeTheLinkComesBack(t *testing.T) {
	t.Parallel()
	linkedAt := time.Date(2027, 1, 1, 9, 0, 0, 0, time.UTC)
	thread, seen := ThreadSummary{OutsideStoppedAt: &linkedAt}, linkedAt.Add(-time.Minute)
	guest := GatewayRecord{CreatedAt: linkedAt.Add(-time.Hour)}
	if refusal := thread.CheckGuestCode(guest); !errors.Is(refusal, ErrForbidden) {
		t.Errorf("an access never used: %v", refusal)
	}
	guest.LastSeenAt = &seen
	if refusal := thread.CheckGuestCode(guest); refusal != nil {
		t.Errorf("a guest who already came in: %v", refusal)
	}
}

func TestTheAnswerToAnInvitationSaysHowToOpenThePast(t *testing.T) {
	t.Parallel()
	present := &ThreadParticipant{ReadsFrom: 30}
	for name, tc := range map[string]struct {
		invitation ThreadInvitation
		readsFrom  int64
		wantCode   InviteWarningCode
		wantText   string
	}{
		"somebody new":                {ThreadInvitation{HasHistory: true}, 41, InviteWarningHistoryWithheld, InviteHistoryWithheld},
		"somebody already there":      {ThreadInvitation{HasHistory: true, IsFromOwner: true, Present: present}, 30, InviteWarningAlreadyPresentWithoutHistory, InviteAlreadyThere},
		"somebody who reads the past": {ThreadInvitation{HasHistory: true, Present: &ThreadParticipant{}}, 0, "", ""},
		"without the history":         {ThreadInvitation{}, 41, "", ""},
	} {
		gotCode, gotText := tc.invitation.HistoryWarning(tc.readsFrom)
		if gotCode != tc.wantCode || gotText != tc.wantText {
			t.Errorf("%s: (%q, %q), want (%q, %q)", name, gotCode, gotText, tc.wantCode, tc.wantText)
		}
	}
	if got := JoinInviteWarningCodes("", ""); got != nil {
		t.Errorf("empty join = %v, want nil", got)
	}
	if got := JoinInviteWarningCodes(InviteWarningHistoryWithheld, "", InviteWarningWaitingForSession); !slices.Equal(got, []InviteWarningCode{InviteWarningHistoryWithheld, InviteWarningWaitingForSession}) {
		t.Errorf("join = %v, want [history_withheld waiting_for_session]", got)
	}
}
