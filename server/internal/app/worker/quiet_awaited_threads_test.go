package worker

import (
	"context"
	"log/slog"
	"slices"
	"strings"
	"testing"
	"time"

	"odea/server/internal/domain"
	workerports "odea/server/internal/ports/worker"
)

type coldThreads struct {
	workerports.ThreadFreshnessRepository
	due    []int64
	closed []int64
}

func (r *coldThreads) ListThreadsDueForColdClose(context.Context, time.Time) ([]workerports.FreshnessThread, error) {
	var threads []workerports.FreshnessThread
	for _, id := range r.due {
		threads = append(threads, workerports.FreshnessThread{ID: id})
	}
	return threads, nil
}

func (r *coldThreads) ColdCloseThread(_ context.Context, id int64, _, _ time.Time) (bool, error) {
	r.closed = append(r.closed, id)
	return true, nil
}

func (r *coldThreads) ListThreadsDueForArchive(context.Context, time.Time) ([]workerports.FreshnessThread, error) {
	return nil, nil
}

func awaitedEnding(threadID int64, above map[domain.SeatKey][]domain.SeatedSession) domain.ThreadEnding {
	return domain.ThreadEnding{
		Origin: domain.CrewThreadOrigin{
			ThreadID: threadID, OpenedBy: "dev", End: domain.PlanThreadEnd{Kind: domain.PlanThreadEndsAfterAnswer, Seats: []domain.SeatKey{"reader"}},
		},
		Plan:   domain.StructurePlan{Seats: []domain.Seat{{Key: "dev", Above: "lead"}, {Key: "lead"}}},
		Seated: above,
	}
}

func TestAQuietThreadThatWaitsForItsAnswerStaysOpenAndIsToldOnce(t *testing.T) {
	now := time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC)
	lead := map[domain.SeatKey][]domain.SeatedSession{"lead": {{SessionID: 30}}}
	repo := &noAgentWorkerRepo{endings: map[int64]domain.ThreadEnding{
		1: awaitedEnding(1, lead), 2: awaitedEnding(2, nil),
		3: {Origin: domain.CrewThreadOrigin{ThreadID: 3, End: domain.PlanThreadEnd{Kind: domain.PlanThreadEndsFreely}}},
	}}
	cold := &coldThreads{due: []int64{1, 2, 3, 4}}
	svc := &Service{
		tx:     stubTxManager{},
		stores: Stores{ThreadFreshness: cold, ThreadEndings: repo, ThreadOutputs: repo},
		cfg:    Config{ColdCloseAfter: 72 * time.Hour, ArchiveAfter: 720 * time.Hour},
	}
	for range 2 {
		if _, _, err := svc.sweepThreadFreshness(context.Background(), now); err != nil {
			t.Fatalf("sweep: %v", err)
		}
	}
	if !slices.Equal(cold.closed, []int64{3, 4, 3, 4}) {
		t.Errorf("closed = %v, want only the thread that ends freely and the one without a structure", cold.closed)
	}
	if !slices.Equal(repo.told, []int64{30}) {
		t.Errorf("told = %v, want the seat above once", repo.told)
	}
	said := slices.DeleteFunc(slices.Clone(repo.lines), func(line string) bool { return !strings.Contains(line, "still waits") })
	if len(said) != 1 || !strings.Contains(said[0], "#2") {
		t.Errorf("lines = %v, want one in the thread that nobody above holds", said)
	}
	if at := slices.Index(repo.events, "answer_missing"); at < 0 || string(repo.eventData[at]) != `{"thread_id":2,"seats":["reader"]}` {
		t.Errorf("events = %v, want the awaited seat of thread 2", repo.events)
	}
}

func TestTheSeatAboveEntersAQuietThreadOpenedFromOutside(t *testing.T) {
	now := time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC)
	held, unheld := awaitedEnding(1, map[domain.SeatKey][]domain.SeatedSession{"lead": {{SessionID: 30}}}), awaitedEnding(2, nil)
	held.IsForOutside, unheld.IsForOutside = true, true
	repo := &noAgentWorkerRepo{endings: map[int64]domain.ThreadEnding{1: held, 2: unheld}}
	svc := &Service{
		tx:     stubTxManager{},
		stores: Stores{ThreadFreshness: &coldThreads{due: []int64{1, 2}}, ThreadEndings: repo, ThreadOutputs: repo},
		cfg:    Config{ColdCloseAfter: 72 * time.Hour, ArchiveAfter: 720 * time.Hour},
	}
	if _, _, err := svc.sweepThreadFreshness(context.Background(), now); err != nil {
		t.Fatalf("sweep: %v", err)
	}
	if !slices.Equal(repo.climbed, [][2]int64{{1, 30}}) || !slices.Equal(repo.told, []int64{30}) {
		t.Errorf("entered = %v, told = %v, want the session above in thread 1", repo.climbed, repo.told)
	}
	if !slices.Equal(repo.toldLines, []string{held.LineToSessionAbove()}) {
		t.Errorf("the session above read %q, want the line of a thread from outside", repo.toldLines)
	}
	if at := slices.Index(repo.events, "answer_missing"); at < 0 || string(repo.eventData[at]) != `{"thread_id":2}` || strings.Contains(strings.Join(repo.lines, " "), "reader") {
		t.Errorf("lines = %v, want one that does not name the awaited seat", repo.lines)
	}
}

func TestAThreadWhoseEndCannotBeReadDoesNotStopTheSweep(t *testing.T) {
	now := time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC)
	old := now.Add(-30 * time.Hour)
	gone := domain.ThreadPresenceFacts{Sessions: []domain.SessionPresence{{EndedAt: &old}}}
	repo := &noAgentWorkerRepo{unread: 1, threads: []workerports.ThreadPresence{{ThreadID: 1, Facts: gone}, {ThreadID: 2, Facts: gone}}}
	cold := &coldThreads{due: []int64{1, 2}}
	var written strings.Builder
	svc := &Service{
		tx:     stubTxManager{},
		logger: slog.New(slog.NewTextHandler(&written, nil)),
		stores: Stores{ThreadFreshness: cold, AgentlessThreads: repo, ThreadEndings: repo, ThreadOutputs: repo},
		cfg:    Config{ColdCloseAfter: 72 * time.Hour, ArchiveAfter: 720 * time.Hour, NoAgentCloseAfter: domain.NoAgentCloseAfter},
	}
	if _, _, err := svc.sweepThreadFreshness(context.Background(), now); err != nil || !slices.Equal(cold.closed, []int64{2}) {
		t.Errorf("closed for quiet = %v, %v, want only thread 2", cold.closed, err)
	}
	if _, _, err := svc.sweepThreadsWithoutAgent(context.Background(), now); err != nil || !slices.Equal(repo.closed, []int64{2}) {
		t.Errorf("closed for lack of agents = %v, %v, want only thread 2", repo.closed, err)
	}
	if said := strings.Count(written.String(), "thread_id=1"); said != 2 {
		t.Errorf("thread 1 is logged %d times, want once per sweep", said)
	}
}

func TestAnAwaitedThreadIsNotClosedForLackOfAgents(t *testing.T) {
	now := time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC)
	old := now.Add(-30 * time.Hour)
	gone := domain.ThreadPresenceFacts{Sessions: []domain.SessionPresence{{EndedAt: &old}}}
	repo := &noAgentWorkerRepo{
		threads: []workerports.ThreadPresence{{ThreadID: 1, Facts: gone}, {ThreadID: 2, Facts: gone}},
		endings: map[int64]domain.ThreadEnding{1: awaitedEnding(1, map[domain.SeatKey][]domain.SeatedSession{"lead": {{SessionID: 30}}})},
	}
	svc := &Service{
		tx:     stubTxManager{},
		stores: Stores{AgentlessThreads: repo, ThreadEndings: repo, ThreadOutputs: repo},
		cfg:    Config{NoAgentCloseAfter: domain.NoAgentCloseAfter},
	}
	for range 2 {
		if _, _, err := svc.sweepThreadsWithoutAgent(context.Background(), now); err != nil {
			t.Fatalf("sweep: %v", err)
		}
	}
	if !slices.Equal(repo.closed, []int64{2, 2}) || !slices.Equal(repo.told, []int64{30}) {
		t.Errorf("closed = %v, told = %v, want thread 1 kept and the seat above told once", repo.closed, repo.told)
	}
}
