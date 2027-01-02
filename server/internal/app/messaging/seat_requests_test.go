package messaging

import (
	"context"
	"strings"
	"testing"
	"time"

	"odea/server/internal/domain"
)

type stubSeatRequests struct {
	wait      domain.SeatWait
	isOfSeat  bool
	restarted []int64
	open      []domain.SeatWorkRequest
}

func (stub *stubSeatRequests) FindSeatRequestWait(context.Context, int64) (domain.SeatWait, bool, error) {
	return stub.wait, stub.isOfSeat, nil
}

func (stub *stubSeatRequests) RestartSeatRequest(_ context.Context, statusID int64, _ time.Time) error {
	stub.restarted = append(stub.restarted, statusID)
	return nil
}

func (stub *stubSeatRequests) ListOpenSeatRequests(context.Context, int64) ([]domain.SeatWorkRequest, error) {
	return stub.open, nil
}

func TestADurationIsAnnouncedOncePerRequestOfASeat(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name      string
		stub      stubSeatRequests
		restarted int
		isRefused bool
	}{
		{"without a seat, nothing changes", stubSeatRequests{wait: domain.SeatWait{HasAnnounced: true}}, 0, false},
		{"the first time, the delay counts from now", stubSeatRequests{isOfSeat: true}, 1, false},
		{"the second time", stubSeatRequests{isOfSeat: true, wait: domain.SeatWait{HasAnnounced: true}}, 0, true},
	} {
		svc, _, _ := newReplyOpenTestService(nil, nil)
		svc.stores.SeatRequests = &tc.stub
		err := svc.announceSeatRequest(context.Background(), 501, 5010, time.Now())
		if (err != nil) != tc.isRefused || len(tc.stub.restarted) != tc.restarted {
			t.Errorf("%s: %v, restarted %v", tc.name, err, tc.stub.restarted)
		}
	}
}

func TestASeatedSessionSeesWhatWaitsElsewhereWhenItWritesOrCloses(t *testing.T) {
	t.Parallel()
	svc, _, _ := newReplyOpenTestService([]int64{501}, nil)
	svc.stores.SeatRequests = &stubSeatRequests{open: []domain.SeatWorkRequest{{MessageID: 501, ThreadID: caseThread}, {MessageID: 77, ThreadID: 4}}}
	posted, err := svc.PostMessage(context.Background(), caseAgent, PostMessageInput{ThreadID: caseThread, Content: "Still on it."})
	if err != nil || len(posted.Reminders) != 2 {
		t.Fatalf("post = %+v, %v, want the thread's reminder and the one from elsewhere", posted.Reminders, err)
	}
	if !strings.Contains(posted.Reminders[0].Line, "#501") || !strings.Contains(posted.Reminders[1].Line, "#77 in thread 4") {
		t.Errorf("reminders = %+v", posted.Reminders)
	}
	detail := svc.withSeatReminders(context.Background(), caseAgent, domain.ThreadDetail{Thread: domain.Thread{ID: caseThread}})
	if len(detail.Reminders) != 1 || !strings.Contains(detail.Reminders[0].Line, "#77 in thread 4") {
		t.Errorf("closing shows %+v", detail.Reminders)
	}
	person := svc.withSeatReminders(context.Background(), domain.Actor{Kind: domain.ActorOperator, UserID: 1}, domain.ThreadDetail{})
	if len(person.Reminders) != 0 {
		t.Errorf("a person is reminded: %+v", person.Reminders)
	}
}
