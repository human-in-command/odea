package content

import (
	"context"
	"slices"
	"testing"
	"time"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
)

func newDeckRoundTestService(remarks *contentRemarksStubRepo, support *contentSupportStubRepo) *Service {
	clk := ports.NewFakeClock(time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC))
	return NewService(nil, Stores{
		Threads:            support,
		Support:            support,
		Decks:              support,
		DeckThreadLinks:    support,
		RemarkReads:        remarks,
		DeckThreadPolicies: remarks,
	}, nil, clk, domain.SecretKeyRing{})
}

func TestDeckRoundRemarksFollowsTheLastGesture(t *testing.T) {
	t.Parallel()
	base := time.Date(2026, 12, 22, 9, 0, 0, 0, time.UTC)
	at := func(m int) time.Time { return base.Add(time.Duration(m) * time.Minute) }
	open := []domain.BlockRemark{
		{ID: 1, At: at(5)},
		{ID: 2, At: at(15)},
		{ID: 3, At: at(25)},
	}
	op := domain.Actor{Kind: domain.ActorOperator, UserID: 1}
	cases := []struct {
		name     string
		feedback *time.Time
		want     []int64
	}{
		{name: "no gesture: every open remark is in the round", feedback: nil, want: []int64{1, 2, 3}},
		{name: "one gesture: only the remarks after it", feedback: ptrTime(at(10)), want: []int64{2, 3}},
		{name: "a later gesture moves the round on", feedback: ptrTime(at(20)), want: []int64{3}},
		{name: "a gesture after every remark leaves the round empty", feedback: ptrTime(at(30)), want: []int64{}},
	}
	for _, tc := range cases {
		remarks := &contentRemarksStubRepo{openHumanRemarks: open}
		support := &contentSupportStubRepo{feedbackFound: tc.feedback != nil}
		if tc.feedback != nil {
			support.feedbackAt = *tc.feedback
		}
		svc := newDeckRoundTestService(remarks, support)
		got, err := svc.DeckRoundRemarks(context.Background(), op, 9, 10, []int64{77}, 1)
		if err != nil {
			t.Fatalf("%s: unexpected error: %v", tc.name, err)
		}
		ids := make([]int64, 0, len(got))
		for _, rm := range got {
			ids = append(ids, rm.ID)
		}
		if !slices.Equal(ids, tc.want) {
			t.Fatalf("%s: round is %v, want %v", tc.name, ids, tc.want)
		}
	}
}

func ptrTime(t time.Time) *time.Time { return &t }
