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
		repo stubUIThreadContextRepo
		want []apiv3.UnreadPart
	}{
		"healthy":          {stubUIThreadContextRepo{}, nil},
		"session projects": {stubUIThreadContextRepo{threadRowsErr: down}, []apiv3.UnreadPart{apiv3.UnreadPartThreadProjects}},
		"awaiting human":   {stubUIThreadContextRepo{awaitingErr: down}, []apiv3.UnreadPart{apiv3.UnreadPartAwaitingHuman}},
		"human wake-up":    {stubUIThreadContextRepo{wakeupErr: down}, []apiv3.UnreadPart{apiv3.UnreadPartHumanWakeup}},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			svc := NewService(Stores{ThreadContext: &tc.repo}, nil, "test")
			got := svc.LoadThreadContextsWith(context.Background(), 7, []int64{10}, domain.NewProjectIndex(nil, nil, nil, nil), nil)
			if !slices.Equal(got[10].Unread, tc.want) {
				t.Fatalf("unread = %v, want %v", got[10].Unread, tc.want)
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
