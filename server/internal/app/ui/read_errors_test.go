package ui

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
	uiports "odea/server/internal/ports/ui"
	"odea/shared/apiv3"
)

func TestThreadContextsNameTheUnreadParts(t *testing.T) {
	t.Parallel()
	down := errors.New("store down")
	cases := map[string]struct {
		repo       stubUIThreadContextRepo
		idxErr     error
		want       []apiv3.UnreadPart
		unreadable bool
	}{
		"healthy":          {repo: stubUIThreadContextRepo{}},
		"session projects": {repo: stubUIThreadContextRepo{threadRowsErr: down}, want: []apiv3.UnreadPart{apiv3.UnreadPartThreadProjects}, unreadable: true},
		"project index":    {repo: stubUIThreadContextRepo{}, idxErr: down, want: []apiv3.UnreadPart{apiv3.UnreadPartProjectIndex}, unreadable: true},
		"awaiting human":   {repo: stubUIThreadContextRepo{awaitingErr: down}, want: []apiv3.UnreadPart{apiv3.UnreadPartAwaitingHuman}},
		"human wake-up":    {repo: stubUIThreadContextRepo{wakeupErr: down}, want: []apiv3.UnreadPart{apiv3.UnreadPartHumanWakeup}},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			svc := NewService(Stores{ThreadContext: &tc.repo}, nil, "test")
			got := svc.LoadThreadContextsWith(context.Background(), 7, []int64{10}, domain.NewProjectIndex(nil, nil, nil, nil), tc.idxErr)
			if !slices.Equal(got[10].Unread, tc.want) {
				t.Fatalf("unread = %v, want %v", got[10].Unread, tc.want)
			}
			if got[10].Spaces.Unreadable != tc.unreadable {
				t.Fatalf("spaces = %+v, want Unreadable %v", got[10].Spaces, tc.unreadable)
			}
		})
	}
}

func TestForYouNamesAnUnreadSuccessorPresence(t *testing.T) {
	t.Parallel()
	successor := int64(201)
	svc := NewService(Stores{Views: &stubUIForYouRepo{data: uiports.UIForYouData{
		UnseenHandoffs: []uiports.UIUnseenHandoff{{ID: 1, State: domain.HandoffStateDone, SuccessorSessionID: &successor}},
	}}}, ports.NewFakeClock(time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)), "test")
	svc.SetEphemeralStore(&stubForYouEphemeral{err: errors.New("store down")})
	got, err := svc.GetForYou(context.Background(), domain.Actor{Kind: domain.ActorOperator, UserID: 7})
	if err != nil {
		t.Fatal(err)
	}
	if !got.SuccessorPresenceUnread {
		t.Fatalf("got = %+v", got)
	}
}

func TestAutoHandoffSettingsNameAnUnreadCount(t *testing.T) {
	t.Parallel()
	svc := NewService(Stores{AutoHandoff: &stubUIAutoHandoffRepo{todayErr: errors.New("store down")}}, nil, "test")
	got, err := svc.GetAutoHandoffSettings(context.Background(), 7)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(got.Unread, []apiv3.UnreadPart{apiv3.UnreadPartAutoHandoffCount}) {
		t.Fatalf("unread = %v", got.Unread)
	}
}
