package ui

import (
	"testing"
	"time"

	"odea/server/internal/domain"
	uiports "odea/server/internal/ports/ui"
)

func lookupFixture() forYouItemLookup {
	return forYouItemLookup{
		SessionProjects: map[int64]domain.ProjectIndexRepo{
			7: {DisplayName: "Atlas"},
		},
		Threads: forYouItemThreads{
			ActionThreads:  map[int64]int64{40: 100, 41: 101},
			SessionThreads: map[int64]int64{7: 102, 8: 103},
			ThreadSubjects: map[int64]string{100: "Readable action thread", 102: "Readable session thread"},
		},
		ThreadProjects: map[int64]string{100: "Thread project", 101: "Hidden", 555: "Own thread project"},
		RepoSlots:      map[string]int{domain.ProjectIslandKey(domain.ProjectIndexRepo{DisplayName: "Atlas"}): 3},
		RepoColors:     map[string]string{domain.ProjectIslandKey(domain.ProjectIndexRepo{DisplayName: "Atlas"}): "#112233"},
	}
}

func strOf(p *string) string {
	if p == nil {
		return "<nil>"
	}
	return *p
}

func TestResolveForYouItemContextProjectPrecedence(t *testing.T) {
	itemLookup := lookupFixture()

	fromSession := resolveForYouItemContext(forYouItemRefs{SessionID: 7, ActionID: 40, RepoName: "other"}, itemLookup)
	if strOf(fromSession.ProjectName) != "Atlas" {
		t.Fatalf("session project = %q, want Atlas (the session's project wins)", strOf(fromSession.ProjectName))
	}
	if fromSession.ColorSlot == nil || *fromSession.ColorSlot != 3 {
		t.Fatalf("color_slot = %v, want the stored slot 3", fromSession.ColorSlot)
	}
	if strOf(fromSession.ColorHex) != "#112233" {
		t.Fatalf("color_hex = %q, want the stored hex", strOf(fromSession.ColorHex))
	}

	fromThread := resolveForYouItemContext(forYouItemRefs{ThreadID: 555, ThreadSubject: "Own", RepoName: "repo"}, itemLookup)
	if strOf(fromThread.ProjectName) != "Own thread project" {
		t.Fatalf("project = %q, want the thread's project when no session", strOf(fromThread.ProjectName))
	}

	fromRepo := resolveForYouItemContext(forYouItemRefs{RepoName: "Plain repo"}, itemLookup)
	if strOf(fromRepo.ProjectName) != "Plain repo" {
		t.Fatalf("project = %q, want the named repository", strOf(fromRepo.ProjectName))
	}
	if fromRepo.ColorSlot == nil {
		t.Fatal("a named project must carry a color slot")
	}
	if fromRepo.ColorHex != nil {
		t.Fatalf("color_hex = %q, want null without a custom color", strOf(fromRepo.ColorHex))
	}
}

func TestResolveForYouItemContextNoProjectIsNull(t *testing.T) {
	got := resolveForYouItemContext(forYouItemRefs{}, lookupFixture())
	if got.ProjectName != nil || got.ColorSlot != nil || got.ColorHex != nil {
		t.Fatalf("a card with no project must carry no project or color, got %+v", got)
	}
}

func TestResolveForYouItemContextThreadIsReadableOnly(t *testing.T) {
	itemLookup := lookupFixture()

	got := resolveForYouItemContext(forYouItemRefs{ActionID: 40}, itemLookup)
	if got.ThreadID == nil || *got.ThreadID != 100 || strOf(got.ThreadSubject) != "Readable action thread" {
		t.Fatalf("thread = %v %q, want 100 Readable action thread", got.ThreadID, strOf(got.ThreadSubject))
	}

	got = resolveForYouItemContext(forYouItemRefs{ActionID: 41, SessionID: 8}, itemLookup)
	if got.ThreadID != nil || got.ThreadSubject != nil {
		t.Fatalf("an unreadable origin thread was named: %v %v", got.ThreadID, got.ThreadSubject)
	}

	got = resolveForYouItemContext(forYouItemRefs{SessionID: 7}, itemLookup)
	if got.ThreadID == nil || *got.ThreadID != 102 {
		t.Fatalf("session origin thread = %v, want 102", got.ThreadID)
	}

	got = resolveForYouItemContext(forYouItemRefs{SessionID: 9}, itemLookup)
	if got.ThreadID != nil {
		t.Fatalf("thread = %v, want null", got.ThreadID)
	}
}

func TestResolveForYouItemContextKeepsOwnThread(t *testing.T) {
	got := resolveForYouItemContext(forYouItemRefs{ThreadID: 900, ThreadSubject: "Join"}, lookupFixture())
	if got.ThreadID == nil || *got.ThreadID != 900 || strOf(got.ThreadSubject) != "Join" {
		t.Fatalf("own thread = %v %q, want 900 Join", got.ThreadID, strOf(got.ThreadSubject))
	}
}

func TestHandoffCardNamesTheAbandonCause(t *testing.T) {
	now := time.Date(2026, 12, 27, 12, 0, 0, 0, time.UTC)
	cases := []struct {
		name   string
		in     uiports.UIUnseenHandoff
		want   *domain.HandoffAbandonCause
		action int64
	}{
		{
			name:   "stored cause",
			in:     uiports.UIUnseenHandoff{ID: 1, State: "abandoned", AbandonedAt: &now, AbandonCause: "launch_refused", ActionID: 9},
			want:   causePtr(domain.HandoffAbandonLaunchRefused),
			action: 9,
		},
		{
			name: "row written before the cause reads other",
			in:   uiports.UIUnseenHandoff{ID: 2, State: "abandoned", AbandonedAt: &now},
			want: causePtr(domain.HandoffAbandonOther),
		},
		{
			name: "silent completed handoff names none",
			in:   uiports.UIUnseenHandoff{ID: 3, State: "done", DoneAt: &now},
			want: nil,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			card := handoffCardOf(tc.in, uiports.UIForYouHandoffMetaRow{})
			if (card.AbandonCause == nil) != (tc.want == nil) {
				t.Fatalf("abandon_cause = %v, want %v", card.AbandonCause, tc.want)
			}
			if tc.want != nil && *card.AbandonCause != *tc.want {
				t.Fatalf("abandon_cause = %q, want %q", *card.AbandonCause, *tc.want)
			}
			if card.actionID != tc.action {
				t.Fatalf("action = %d, want %d", card.actionID, tc.action)
			}
		})
	}
}

func causePtr(c domain.HandoffAbandonCause) *domain.HandoffAbandonCause { return &c }
