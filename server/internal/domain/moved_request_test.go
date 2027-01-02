package domain

import (
	"strings"
	"testing"
)

func TestAMovedRequestSaysFromWhereAndWhy(t *testing.T) {
	t.Parallel()
	moved := MovedRequest{
		Request: RequestFollowupRequest{MessageID: 10, ThreadID: 3, Excerpt: "review the draft"},
		From:    Seat{Key: "billing", Name: "Billing", HeldBy: PlanCount{AtMost: 3}}, Holders: 3, Cause: RequestMoveUnanswered, Holder: `the seat "Office"`,
	}
	ended, freed, alone, back := moved, moved, moved, moved
	ended.Cause, freed.Cause = RequestMoveSessionEnded, RequestMoveSeatFreed
	alone.Holders = 2
	back.Holder, back.Receiver = "scribe@host#ab12", RequestReceiver{CrewMember: CrewMember{Party: PlanPartySeat, Seat: "office"}, IsRequester: true}
	backEnded, owner := back, back
	backEnded.Cause = RequestMoveSessionEnded
	owner.Receiver.Party = PlanPartyOwner
	for _, tc := range []struct{ name, got, want string }{
		{"full seat", moved.LineToReceiver(), `request 10 in thread 3 ("review the draft") is now yours to answer: the seat "Billing" (held by 3 of 3) was reminded and has not answered`},
		{"how to answer", moved.LineToReceiver(), "odea write 3 --reply-to 10"},
		{"seat with room", alone.LineToReceiver(), `the seat "Billing" was reminded`},
		{"ended session", ended.LineToReceiver(), `the session of the seat "Billing" (held by 3 of 3) that held it has ended`},
		{"freed seat", freed.LineToReceiver(), `the owner took the session that held it out of the seat "Billing"`},
		{"requester", moved.LineToRequester(), `is now held by the seat "Office"`},
		{"back to the requester", back.LineToRequester(), "it is still held by scribe@host#ab12. Write in its thread"},
		{"what comes next", back.LineToRequester(), "otherwise it goes to the seat above yours."},
		{"back to the requester without a holder", backEnded.LineToRequester(), "nobody holds it any more"},
		{"back to the owner", owner.LineToRequester(), "it is still held by scribe@host#ab12. It stays open."},
		{"former holder", moved.LineToFormerHolder(), `went from your seat to the seat "Office": you no longer have to answer it.`},
	} {
		if !strings.Contains(tc.got, tc.want) {
			t.Errorf("%s: %q lacks %q", tc.name, tc.got, tc.want)
		}
	}
}

func TestRequestMoveCausesAreAClosedList(t *testing.T) {
	t.Parallel()
	for _, cause := range AllRequestMoveCauses() {
		if !cause.Valid() {
			t.Errorf("%q is not valid", cause)
		}
	}
	if RequestMoveCause("lost").Valid() {
		t.Error("an unknown cause is valid")
	}
}
