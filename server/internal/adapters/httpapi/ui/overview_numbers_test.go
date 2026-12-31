package ui

import (
	"reflect"
	"testing"
	"time"

	uiports "odea/server/internal/ports/ui"
)

func TestThreadLinesCarryTheNumberOfTheRelayShown(t *testing.T) {
	t.Parallel()
	sessions := []OverviewSession{{SessionID: 9, handoffSessionIDs: []int64{4}}}
	threads := []overviewThread{{
		Sessions:         []overviewThreadSession{{Code: "kept", SessionID: 4}, {Code: "away", SessionID: 7}},
		MemberSessionIDs: []int64{4},
		Last3:            []overviewLast3{{AuthorSessionID: 4}, {}},
	}}
	numberOverviewThreads(sessions, threads)
	got := []int64{threads[0].Sessions[0].SessionID, threads[0].Sessions[1].SessionID, threads[0].MemberSessionIDs[0],
		threads[0].Last3[0].AuthorSessionID, threads[0].Last3[1].AuthorSessionID}
	if want := []int64{9, 7, 9, 9, 0}; !reflect.DeepEqual(got, want) {
		t.Fatalf("numbers = %v, want %v", got, want)
	}
}

func TestHiddenMembersLeaveWithTheirNumber(t *testing.T) {
	t.Parallel()
	thread := overviewThread{Members: []string{"gone", "kept"}, MemberSessionIDs: []int64{1, 2}}
	filterOverviewThreadCrossRefs(&thread, map[string]bool{"gone": true})
	if !reflect.DeepEqual(thread.Members, []string{"kept"}) || !reflect.DeepEqual(thread.MemberSessionIDs, []int64{2}) {
		t.Fatalf("members = %v, numbers = %v", thread.Members, thread.MemberSessionIDs)
	}
}

func TestHistoryTellsTwoRelaysOfOneCodeApart(t *testing.T) {
	t.Parallel()
	context := historyContextOf(time.Date(2026, 12, 24, 8, 0, 0, 0, time.UTC), []uiports.UIContextPointRow{
		{SessionID: 1, SessionCode: "kept", Slot: 5}, {SessionID: 2, SessionCode: "kept", Slot: 1},
	})
	if len(context.Sessions) != 2 || context.Sessions[0].SessionID != 1 || context.Sessions[1].SessionID != 2 {
		t.Fatalf("context = %+v, want one entry per relay", context.Sessions)
	}
	messages := []uiports.UIHistoryMessageRow{
		{AuthorCode: "kept", AuthorSessionID: 2, AuthorOwnerID: 1, ReaderCodes: []string{"kept"}, ReaderSessionIDs: []int64{1}},
		{AuthorCode: "them", AuthorSessionID: 3, AuthorOwnerID: 8, AuthorGuest: true},
	}
	out := messageHistoryOf(1, messages, []uiports.UIThreadSpanRow{})
	own, foreign := out.Messages[1], out.Messages[0]
	if own.AuthorSessionID != 2 || !reflect.DeepEqual(own.ReaderSessionIDs, []int64{1}) || foreign.AuthorSessionID != 0 {
		t.Fatalf("messages = %+v", out.Messages)
	}
}
