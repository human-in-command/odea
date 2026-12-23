package ui

import (
	"reflect"
	"testing"
	"time"

	uiports "odea/server/internal/ports/ui"
)

func TestMessageHistoryKeepsOnlyTheViewerCodes(t *testing.T) {
	t.Parallel()
	at := time.Date(2026, 12, 23, 20, 0, 0, 0, time.UTC)
	out := messageHistoryOf(1, []uiports.UIHistoryMessageRow{ // newest first
		{ID: 4, ThreadID: 9, CreatedAt: at, AuthorCode: "guest1", AuthorGuest: true},
		{ID: 3, ThreadID: 9, CreatedAt: at, AuthorCode: "their1", AuthorOwnerID: 2},
		{ID: 2, ThreadID: 9, CreatedAt: at, AuthorHuman: true, AuthorOwnerID: 1},
		{ID: 1, ThreadID: 9, CreatedAt: at, AuthorCode: "mine1", AuthorOwnerID: 1, ReaderCodes: []string{"mine2"}},
	}, []uiports.UIThreadSpanRow{{ThreadID: 9, OpenedAt: at, ClosedAt: &at}})

	var ids []int64
	var codes []string
	for _, m := range out.Messages {
		ids = append(ids, m.ID)
		code := ""
		if m.AuthorCode != nil {
			code = *m.AuthorCode
		}
		codes = append(codes, code)
		if m.ReaderCodes == nil {
			t.Fatalf("message %d: reader_codes is null", m.ID)
		}
	}
	if want := []int64{1, 2, 3, 4}; !reflect.DeepEqual(ids, want) {
		t.Fatalf("ids = %v, want %v (oldest first)", ids, want)
	}
	if want := []string{"mine1", "", "", ""}; !reflect.DeepEqual(codes, want) {
		t.Fatalf("author codes = %v, want %v", codes, want)
	}
	if len(out.Threads) != 1 || out.Threads[0].ClosedAt == nil {
		t.Fatalf("threads = %+v", out.Threads)
	}
}

func TestHistoryContextGroupsTheMeasuredSteps(t *testing.T) {
	t.Parallel()
	from := time.Date(2026, 12, 23, 20, 0, 0, 0, time.UTC)
	got := historyContextOf(from, []uiports.UIContextPointRow{
		{SessionCode: "aaaa", Slot: 0, Tokens: 10},
		{SessionCode: "aaaa", Slot: 3, Tokens: 4},
		{SessionCode: "bbbb", Slot: 1, Tokens: 7},
	})
	want := []historySessionContext{
		{SessionCode: "aaaa", Slots: []int{0, 3}, Tokens: []int64{10, 4}},
		{SessionCode: "bbbb", Slots: []int{1}, Tokens: []int64{7}},
	}
	if got.StepS != 300 || got.Since != "2026-12-23T20:00:00Z" || !reflect.DeepEqual(got.Sessions, want) {
		t.Fatalf("context = %+v, want the measured steps only, per session", got)
	}
	if empty := historyContextOf(from, nil); empty.Sessions == nil {
		t.Fatal("sessions is null without a measure")
	}
}
