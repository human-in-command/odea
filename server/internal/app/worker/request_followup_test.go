package worker

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"testing"
	"time"

	orchestrationapp "odea/server/internal/app/orchestration"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
	workerports "odea/server/internal/ports/worker"
)

var rfuNow = time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)

type rfuBreadcrumb struct {
	toAgent   int64
	toSession int64
	threadID  int64
	kind      string
	line      string
}

type rfuOutputs struct {
	breadcrumbs []rfuBreadcrumb
	systemLines int
	events      []ports.Event
}

func (o *rfuOutputs) Publish(_ context.Context, channel string, event ports.Event) error {
	event.Channel = channel
	o.events = append(o.events, event)
	return nil
}

func (o *rfuOutputs) Subscribe(context.Context, ...string) (ports.Subscription, error) {
	return nil, nil
}

func (o *rfuOutputs) InsertSystemMessage(context.Context, int64, string, string, []byte, *int64, *int64, time.Time) (int64, bool, error) {
	o.systemLines++
	return 0, false, nil
}

func (o *rfuOutputs) GetThreadAudience(context.Context, int64) (workerports.ThreadAudience, error) {
	return workerports.ThreadAudience{}, nil
}

func (o *rfuOutputs) InsertBreadcrumb(_ context.Context, toAgent int64, toSession, threadID *int64, kind, line string, _ *int64, _ time.Time) (int64, error) {
	crumb := rfuBreadcrumb{toAgent: toAgent, threadID: *threadID, kind: kind, line: line}
	if toSession != nil {
		crumb.toSession = *toSession
	}
	o.breadcrumbs = append(o.breadcrumbs, crumb)
	return int64(len(o.breadcrumbs)), nil
}

// rfuRepo stands in for the shared database: a claim succeeds once per
// request status and role, whichever worker asks first.
type rfuRepo struct {
	releasedAt  time.Time
	releasedErr error
	candidates  []workerports.RequestFollowupCandidate
	taken       map[string]bool
	claims      []string
}

func newRfuRepo(candidates ...workerports.RequestFollowupCandidate) *rfuRepo {
	return &rfuRepo{releasedAt: rfuNow.Add(-48 * time.Hour), candidates: candidates, taken: map[string]bool{}}
}

func (r *rfuRepo) RequestFollowupReleasedAt(context.Context) (time.Time, error) {
	return r.releasedAt, r.releasedErr
}

func (r *rfuRepo) ListRequestFollowupCandidates(context.Context, time.Time) ([]workerports.RequestFollowupCandidate, error) {
	return r.candidates, nil
}

func (r *rfuRepo) ClaimRequestFollowupReminder(_ context.Context, statusID int64, role domain.RequestFollowupRole, _ time.Time) (bool, error) {
	key := fmt.Sprintf("%d:%s", statusID, role)
	r.claims = append(r.claims, key)
	if r.taken[key] {
		return false, nil
	}
	r.taken[key] = true
	return true, nil
}

type rfuLocks struct{}

func (rfuLocks) WithAdvisoryLock(ctx context.Context, _ int64, fn func(ctx context.Context) error) (bool, error) {
	return true, fn(ctx)
}

type rfuEphemeral struct {
	ports.PresenceStore
	ports.KVStore
	ports.ExpiryPurger
	presences map[int64]ports.SessionPresence
}

func (e *rfuEphemeral) GetPresences(_ context.Context, _ []int64) (map[int64]ports.SessionPresence, error) {
	return e.presences, nil
}

const (
	rfuHolderSession    int64 = 21
	rfuSuccessorSession int64 = 22
	rfuRequesterSession int64 = 31
	rfuHolderMachine    int64 = 110
	rfuRequesterMachine int64 = 120
)

func rfuCandidate() workerports.RequestFollowupCandidate {
	return workerports.RequestFollowupCandidate{
		StatusID:   70,
		MessageID:  7,
		ThreadID:   45,
		PostedAt:   rfuNow.Add(-3 * time.Hour),
		ReceivedAt: rfuNow.Add(-3 * time.Hour),
		Holder: workerports.RequestFollowupSessionFacts{Target: workerports.RequestFollowupTarget{
			AgentID: 11, SessionID: rfuHolderSession, MachineID: rfuHolderMachine, Address: "holder@box#aaaaa",
		}},
		Requester: workerports.RequestFollowupTarget{
			AgentID: 12, SessionID: rfuRequesterSession, MachineID: rfuRequesterMachine, Address: "asker@box#bbbbb",
		},
	}
}

// rfuRestingSince is a presence in which the holder has been idle since busy.
func rfuRestingSince(sessionID int64, since time.Time) map[int64]ports.SessionPresence {
	return map[int64]ports.SessionPresence{
		sessionID: {SessionID: sessionID, ActivityState: "idle", LastBusyAt: &since},
	}
}

func rfuService(repo *rfuRepo, out *rfuOutputs, presences map[int64]ports.SessionPresence) *Service {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	stores := Stores{Locks: rfuLocks{}, ThreadOutputs: out, RequestFollowups: repo}
	return newTestService(stubTxManager{}, stores, out, &rfuEphemeral{presences: presences},
		&stubClock{now: rfuNow}, logger, Config{})
}

func TestRequestFollowupRemindsHolderAtRestOnlyOnce(t *testing.T) {
	cand := rfuCandidate()
	repo := newRfuRepo(cand)
	out := &rfuOutputs{}
	svc := rfuService(repo, out, rfuRestingSince(rfuHolderSession, rfuNow.Add(-3*time.Hour)))

	sent, err := svc.RunRequestFollowupTick(context.Background())
	if err != nil || sent != 1 {
		t.Fatalf("first tick: sent=%d err=%v, want 1", sent, err)
	}
	if len(out.breadcrumbs) != 1 {
		t.Fatalf("breadcrumbs = %d, want 1", len(out.breadcrumbs))
	}
	crumb := out.breadcrumbs[0]
	if crumb.toAgent != 11 || crumb.toSession != rfuHolderSession || crumb.threadID != 45 || crumb.kind != domain.BreadcrumbKindSignal {
		t.Fatalf("breadcrumb = %+v, want signal to holder session %d", crumb, rfuHolderSession)
	}
	for _, want := range []string{"request 7 in thread 45", "odea status 7 in_progress", "odea write 45 --reply-to 7"} {
		if !strings.Contains(crumb.line, want) {
			t.Errorf("reminder %q lacks %q", crumb.line, want)
		}
	}
	rfuRequireOnlyMachineWake(t, out, rfuHolderMachine)

	sent, err = svc.RunRequestFollowupTick(context.Background())
	if err != nil || sent != 0 {
		t.Fatalf("second tick: sent=%d err=%v, want 0 (already claimed)", sent, err)
	}
	if len(out.breadcrumbs) != 1 {
		t.Fatalf("second tick wrote a breadcrumb: %d total", len(out.breadcrumbs))
	}
}

func TestRequestFollowupRemindsSuccessorAfterHandoff(t *testing.T) {
	cand := rfuCandidate()
	cand.Holder.Ended = true
	cand.Successor = &workerports.RequestFollowupSessionFacts{Target: workerports.RequestFollowupTarget{
		AgentID: 13, SessionID: rfuSuccessorSession, Address: "successor@box#ccccc",
	}}
	repo := newRfuRepo(cand)
	out := &rfuOutputs{}
	svc := rfuService(repo, out, rfuRestingSince(rfuSuccessorSession, rfuNow.Add(-3*time.Hour)))

	if sent, err := svc.RunRequestFollowupTick(context.Background()); err != nil || sent != 1 {
		t.Fatalf("tick: sent=%d err=%v, want 1", sent, err)
	}
	if len(out.breadcrumbs) != 1 || out.breadcrumbs[0].toSession != rfuSuccessorSession || out.breadcrumbs[0].toAgent != 13 {
		t.Fatalf("breadcrumbs = %+v, want one signal to successor session %d", out.breadcrumbs, rfuSuccessorSession)
	}
	if !strings.Contains(out.breadcrumbs[0].line, "handed it over to you") {
		t.Errorf("takeover reminder = %q, want the handover wording", out.breadcrumbs[0].line)
	}
	if len(repo.claims) != 1 || repo.claims[0] != "70:holder" {
		t.Errorf("claims = %v, want one holder claim", repo.claims)
	}
}

func TestRequestFollowupRemindsRequesterWhenNobodyHoldsIt(t *testing.T) {
	cand := rfuCandidate()
	cand.Holder.Ended = true
	repo := newRfuRepo(cand)
	out := &rfuOutputs{}
	svc := rfuService(repo, out, nil)

	if sent, err := svc.RunRequestFollowupTick(context.Background()); err != nil || sent != 1 {
		t.Fatalf("tick: sent=%d err=%v, want 1", sent, err)
	}
	if len(out.breadcrumbs) != 1 {
		t.Fatalf("breadcrumbs = %d, want 1", len(out.breadcrumbs))
	}
	crumb := out.breadcrumbs[0]
	if crumb.toAgent != 12 || crumb.toSession != rfuRequesterSession {
		t.Fatalf("breadcrumb to agent %d session %d, want requester 12/%d", crumb.toAgent, crumb.toSession, rfuRequesterSession)
	}
	if !strings.Contains(crumb.line, "nobody holds your") || !strings.Contains(crumb.line, "odea request 45 --to <session>") {
		t.Errorf("orphan reminder = %q", crumb.line)
	}
	if len(repo.claims) != 1 || repo.claims[0] != "70:requester" {
		t.Errorf("claims = %v, want one requester claim", repo.claims)
	}
}

func TestRequestFollowupTwoWorkersSendOneReminder(t *testing.T) {
	repo := newRfuRepo(rfuCandidate())
	first, second := &rfuOutputs{}, &rfuOutputs{}
	svcA := rfuService(repo, first, rfuRestingSince(rfuHolderSession, rfuNow.Add(-3*time.Hour)))
	svcB := rfuService(repo, second, rfuRestingSince(rfuHolderSession, rfuNow.Add(-3*time.Hour)))

	firstSent, errA := svcA.RunRequestFollowupTick(context.Background())
	secondSent, errB := svcB.RunRequestFollowupTick(context.Background())
	if errA != nil || errB != nil {
		t.Fatalf("ticks failed: %v / %v", errA, errB)
	}
	if firstSent+secondSent != 1 || len(first.breadcrumbs)+len(second.breadcrumbs) != 1 {
		t.Fatalf("sent %d+%d, breadcrumbs %d+%d: want exactly one reminder",
			firstSent, secondSent, len(first.breadcrumbs), len(second.breadcrumbs))
	}
}

func TestRequestFollowupWritesNoThreadMessage(t *testing.T) {
	cand := rfuCandidate()
	cand.Holder.Ended = true
	repo := newRfuRepo(cand)
	out := &rfuOutputs{}
	svc := rfuService(repo, out, nil)

	if _, err := svc.RunRequestFollowupTick(context.Background()); err != nil {
		t.Fatalf("tick: %v", err)
	}
	if out.systemLines != 0 {
		t.Fatalf("system lines in thread = %d, want 0", out.systemLines)
	}
}

func TestRequestFollowupSkipsRequestsThatNeedNothing(t *testing.T) {
	restingSince := rfuNow.Add(-3 * time.Hour)
	cases := map[string]func(cand *workerports.RequestFollowupCandidate){
		"holder working": func(cand *workerports.RequestFollowupCandidate) {},
		"holder asleep": func(cand *workerports.RequestFollowupCandidate) {
			cand.Holder.Hibernated = true
		},
		"holder waits for an open human card": func(cand *workerports.RequestFollowupCandidate) {
			cand.Holder.HumanCardAnswered = true
		},
		"holder already reminded": func(cand *workerports.RequestFollowupCandidate) {
			cand.HolderReminded = true
		},
		"request answered": func(cand *workerports.RequestFollowupCandidate) {
			cand.Replied = true
		},
		"posted before release": func(cand *workerports.RequestFollowupCandidate) {
			cand.PostedAt = rfuNow.Add(-72 * time.Hour)
		},
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			cand := rfuCandidate()
			mutate(&cand)
			presences := rfuRestingSince(rfuHolderSession, restingSince)
			if name == "holder working" {
				presences = map[int64]ports.SessionPresence{rfuHolderSession: {ActivityState: "working"}}
			}
			repo := newRfuRepo(cand)
			out := &rfuOutputs{}
			sent, err := rfuService(repo, out, presences).RunRequestFollowupTick(context.Background())
			if err != nil || sent != 0 || len(out.breadcrumbs) != 0 {
				t.Fatalf("sent=%d err=%v breadcrumbs=%d, want nothing", sent, err, len(out.breadcrumbs))
			}
			if len(repo.claims) != 0 {
				t.Fatalf("claims = %v, want none", repo.claims)
			}
		})
	}
}

func TestRequestFollowupOpenHumanCardBlocksUntilAnswered(t *testing.T) {
	cand := rfuCandidate()
	cand.Holder.HumanCardAnswered = true
	repo := newRfuRepo(cand)
	out := &rfuOutputs{}
	svc := rfuService(repo, out, rfuRestingSince(rfuHolderSession, rfuNow.Add(-3*time.Hour)))

	if sent, err := svc.RunRequestFollowupTick(context.Background()); err != nil || sent != 0 {
		t.Fatalf("while the card is open: sent=%d err=%v, want 0", sent, err)
	}
	repo.candidates[0].Holder.HumanCardAnswered = false
	if sent, err := svc.RunRequestFollowupTick(context.Background()); err != nil || sent != 1 {
		t.Fatalf("after the card is answered: sent=%d err=%v, want 1", sent, err)
	}
}

func TestRequestFollowupHolderReminderCoversSuccessor(t *testing.T) {
	cand := rfuCandidate()
	cand.Holder.Ended = true
	cand.HolderReminded = true
	cand.Successor = &workerports.RequestFollowupSessionFacts{Target: workerports.RequestFollowupTarget{
		AgentID: 13, SessionID: rfuSuccessorSession, MachineID: 130, Address: "successor@box#ccccc",
	}}
	repo := newRfuRepo(cand)
	out := &rfuOutputs{}
	svc := rfuService(repo, out, rfuRestingSince(rfuSuccessorSession, rfuNow.Add(-3*time.Hour)))

	for i := 0; i < 3; i++ {
		if sent, err := svc.RunRequestFollowupTick(context.Background()); err != nil || sent != 0 {
			t.Fatalf("tick %d: sent=%d err=%v, want 0", i, sent, err)
		}
	}
	if len(repo.claims) != 0 || len(out.breadcrumbs) != 0 {
		t.Fatalf("claims=%v breadcrumbs=%d, want no claim attempt at all", repo.claims, len(out.breadcrumbs))
	}
}

func TestRequestFollowupWakesOnlyTheTargetMachine(t *testing.T) {
	cand := rfuCandidate()
	cand.Holder.Ended = true
	repo := newRfuRepo(cand)
	out := &rfuOutputs{}
	svc := rfuService(repo, out, nil)

	if _, err := svc.RunRequestFollowupTick(context.Background()); err != nil {
		t.Fatalf("tick: %v", err)
	}
	rfuRequireOnlyMachineWake(t, out, rfuRequesterMachine)
}

func TestRequestFollowupWithoutMachineWritesBreadcrumbOnly(t *testing.T) {
	cand := rfuCandidate()
	cand.Holder.Target.MachineID = 0
	repo := newRfuRepo(cand)
	out := &rfuOutputs{}
	svc := rfuService(repo, out, rfuRestingSince(rfuHolderSession, rfuNow.Add(-3*time.Hour)))

	if sent, err := svc.RunRequestFollowupTick(context.Background()); err != nil || sent != 1 {
		t.Fatalf("tick: sent=%d err=%v, want 1", sent, err)
	}
	if len(out.breadcrumbs) != 1 || len(out.events) != 0 {
		t.Fatalf("breadcrumbs=%d events=%d, want 1 and 0", len(out.breadcrumbs), len(out.events))
	}
}

func rfuRequireOnlyMachineWake(t *testing.T, out *rfuOutputs, machineID int64) {
	t.Helper()
	if len(out.events) != 1 {
		t.Fatalf("published %d events, want exactly one machine wake", len(out.events))
	}
	event := out.events[0]
	if want := orchestrationapp.MachineDeliveryChannel(machineID); event.Channel != want {
		t.Fatalf("event channel = %q, want %q", event.Channel, want)
	}
	if event.Type != string(domain.LiveTypeBreadcrumbCreated) {
		t.Fatalf("event type = %q, want %q", event.Type, domain.LiveTypeBreadcrumbCreated)
	}
}

func TestRequestFollowupOrphanWithoutRequesterSessionIsNotClaimed(t *testing.T) {
	cand := rfuCandidate()
	cand.Holder.Ended = true
	cand.Requester.SessionID = 0
	repo := newRfuRepo(cand)
	out := &rfuOutputs{}
	sent, err := rfuService(repo, out, nil).RunRequestFollowupTick(context.Background())
	if err != nil || sent != 0 || len(repo.claims) != 0 {
		t.Fatalf("sent=%d err=%v claims=%v, want no claim", sent, err, repo.claims)
	}
}

func TestRequestFollowupMissingReleaseMomentStopsTheTick(t *testing.T) {
	repo := newRfuRepo(rfuCandidate())
	repo.releasedErr = errors.New("no record of 000131")
	out := &rfuOutputs{}
	sent, err := rfuService(repo, out, nil).RunRequestFollowupTick(context.Background())
	if err == nil || sent != 0 || len(out.breadcrumbs) != 0 {
		t.Fatalf("sent=%d err=%v breadcrumbs=%d, want an error and nothing sent", sent, err, len(out.breadcrumbs))
	}
}

func TestRequestFollowupRoleOfReason(t *testing.T) {
	if got := domain.RequestFollowupReasonRequesterOrphaned.Role(); got != domain.RequestFollowupRoleRequester {
		t.Fatalf("orphaned reason role = %q, want requester", got)
	}
	for _, reason := range []domain.RequestFollowupReason{
		domain.RequestFollowupReasonHolderAtRest, domain.RequestFollowupReasonHolderOverdue,
		domain.RequestFollowupReasonSuccessorTakeover,
	} {
		if got := reason.Role(); got != domain.RequestFollowupRoleHolder {
			t.Fatalf("reason %q role = %q, want holder", reason, got)
		}
	}
}
