package handoff

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"odea/server/internal/domain"
	handoffports "odea/server/internal/ports/handoff"
)

type levelWaitRepo struct {
	*levelChainRepo
	kept, signals, queued []int64
	lastAutoAt            *time.Time
}

func (r *levelWaitRepo) KeepHandoffNote(_ context.Context, handoffID int64, note string, now time.Time) (domain.Handoff, error) {
	for sessionID, handoff := range r.handoffs {
		if handoff.ID == handoffID {
			handoff.HandoffNote, handoff.DepositedAt = note, &now
			r.handoffs[sessionID] = handoff
			r.kept = append(r.kept, handoffID)
			return handoff, nil
		}
	}
	return domain.Handoff{}, domain.ErrNotFound
}

func (r *levelWaitRepo) EnqueueAutoHandoff(_ context.Context, sessionID, _ int64, _ time.Time) (bool, error) {
	r.queued = append(r.queued, sessionID)
	return true, nil
}

func (r *levelWaitRepo) DequeueAutoHandoffsBatch(context.Context, []int64) error { return nil }

func (r *levelWaitRepo) GetOwnerLastAutoHandoffAt(context.Context, int64) (*time.Time, error) {
	return r.lastAutoAt, nil
}

func (r *levelWaitRepo) ListAutoHandoffQueueByOwner(context.Context, int64) ([]domain.AutoHandoffQueueEntry, error) {
	return nil, nil
}

func (r *levelWaitRepo) ListAutoHandoffQueue(context.Context) ([]domain.AutoHandoffQueueEntry, error) {
	return nil, nil
}

func (r *levelWaitRepo) PostHandoffStageLines(_ context.Context, sessionID int64, content string, _ []byte, _ time.Time) ([]domain.HandoffTransferredThread, error) {
	if strings.Contains(content, "waits") {
		r.signals = append(r.signals, sessionID)
	}
	return nil, nil
}

type consumedNotice struct {
	handoffports.AutoHandoffNoticeRepository
}

func (consumedNotice) ConsumeAutoHandoffNotice(context.Context, int64) (bool, error) {
	return true, nil
}

var errLaunched = errors.New("a launch was asked")

func (r *levelWaitRepo) UpdateHandoffNoteAndLaunch(context.Context, int64, string, int64, time.Time) (domain.Handoff, error) {
	return domain.Handoff{}, errLaunched
}

var levelsOutOfReach = map[string]domain.SeatLevels{
	"below the minimum": {Lowest: domain.CognitiveLevelExpert, Highest: domain.CognitiveLevelExpert},
	"above the maximum": {Highest: domain.CognitiveLevelBasic},
}

func levelWaitService(t *testing.T, levels domain.SeatLevels) (*Service, *levelWaitRepo, domain.SessionDetail) {
	t.Helper()
	svc, sess := boundedHandoffService(t, `{"state":"confirmed","models":["gemini-4-hydrogen-medium"]}`, "standard")
	repo := &levelWaitRepo{levelChainRepo: svc.stores.HandoffInventory.(*levelChainRepo)}
	svc.stores.HandoffRelay, svc.stores.HandoffCore, svc.stores.AutoHandoffQueue, svc.stores.WarmHibernate = repo, repo, repo, repo
	svc.SetEphemeralStore(newAutoQueueEphemeral())
	svc.gestures = seatRule{levels}
	return svc, repo, sess
}

func waitingHandoff(svc *Service, repo *levelWaitRepo, deposited bool) domain.Handoff {
	now := svc.clock.Now().UTC()
	handoff := domain.Handoff{ID: 7, SessionID: 501, State: domain.HandoffStateNote, TriggerKind: domain.HandoffTriggerManual, RequestedAt: now.Add(-2 * time.Hour), DueAt: &now, Reason: "relay"}
	if deposited {
		handoff.DepositedAt, handoff.HandoffNote = &now, "note"
	}
	repo.handoffs = map[int64]domain.Handoff{501: handoff}
	return handoff
}

func assertWaits(t *testing.T, name string, repo *levelWaitRepo) {
	t.Helper()
	if len(repo.createdActions) != 0 {
		t.Errorf("%s: launched outside the levels: %s", name, repo.createdActions[0].Parameters)
	}
}

func TestADepositedNoteWaitsForAModelWithinTheLevels(t *testing.T) {
	for name, levels := range levelsOutOfReach {
		svc, repo, sess := levelWaitService(t, levels)
		waitingHandoff(svc, repo, false)
		actor := domain.Actor{Kind: domain.ActorSession, UserID: 1, AgentID: sess.AgentID, SessionID: sess.ID}
		handoff, action, err := svc.DepositHandoffNote(context.Background(), actor, sess.ID, "the note")
		if err != nil || action.ID != 0 || handoff.HandoffNote != "the note" || handoff.DepositedAt == nil {
			t.Errorf("%s: handoff %+v, action %d, %v", name, handoff, action.ID, err)
		}
		if len(repo.kept) != 1 || len(repo.queued) != 1 {
			t.Errorf("%s: kept %v, queued %v", name, repo.kept, repo.queued)
		}
		assertWaits(t, name, repo)
	}
}

func TestAQueuedNoteOutsideTheLevelsIsPassedOverAndSaidOnce(t *testing.T) {
	for name, levels := range levelsOutOfReach {
		svc, repo, sess := levelWaitService(t, levels)
		waitingHandoff(svc, repo, true)
		entry := domain.AutoHandoffQueueEntry{SessionID: sess.ID, OwnerUserID: 1}
		for range 2 {
			launchedID, advance, err := svc.processQueuedAutoHandoffEntry(context.Background(), 1, domain.UserAutoSuccessorConfig{}, nil, nil, entry, svc.clock.Now())
			if err != nil || !advance || launchedID != 0 {
				t.Errorf("%s: launched %d, advance %v, %v", name, launchedID, advance, err)
			}
		}
		if len(repo.signals) != 1 {
			t.Errorf("%s: owner signalled %d times", name, len(repo.signals))
		}
		assertWaits(t, name, repo)
	}
}

func TestAnExpiredNoteWaitsForAModelWithinTheLevels(t *testing.T) {
	for name, levels := range levelsOutOfReach {
		svc, repo, _ := levelWaitService(t, levels)
		handoff := waitingHandoff(svc, repo, false)
		isRescued, err := svc.RescueExpiredHandoff(context.Background(), handoff.ID)
		if isRescued || !errors.Is(err, domain.ErrOutsideLevels) || len(repo.signals) != 1 {
			t.Errorf("%s: rescued %v, signals %d, %v", name, isRescued, len(repo.signals), err)
		}
		assertWaits(t, name, repo)
	}
}

func TestARecentWaitIsNotSignalled(t *testing.T) {
	svc, repo, sess := levelWaitService(t, levelsOutOfReach["below the minimum"])
	now := svc.clock.Now()
	svc.signalLongWait(context.Background(), sess, domain.Handoff{ID: 7, RequestedAt: now.Add(-time.Minute)}, domain.HandoffWaitNoModel, now)
	if len(repo.signals) != 0 {
		t.Fatalf("signalled after a minute: %v", repo.signals)
	}
}

func TestAHandoffRequestWaitsForAModelWithinTheLevels(t *testing.T) {
	for name, levels := range levelsOutOfReach {
		for _, note := range []string{"", "the note"} {
			svc, repo, sess := levelWaitService(t, levels)
			actor := domain.Actor{Kind: domain.ActorSession, UserID: 1, AgentID: sess.AgentID, SessionID: sess.ID, MachineID: sess.MachineID, MachineName: sess.MachineName}
			handoff, err := svc.RequestHandoff(context.Background(), actor, sess.ID, RequestHandoffInput{Reason: "relay", HandoffNote: note})
			if err != nil || handoff.State != domain.HandoffStateNote || handoff.HandoffNote != note {
				t.Errorf("%s, note %q: handoff %+v, %v", name, note, handoff, err)
			}
			if want := min(len(note), 1); len(repo.kept) != want || len(repo.queued) != want {
				t.Errorf("%s, note %q: kept %v, queued %v", name, note, repo.kept, repo.queued)
			}
			assertWaits(t, name, repo)
		}
	}
}

func TestANoteDepositedInTurnWaitsForAModelWithinTheLevels(t *testing.T) {
	for name, levels := range levelsOutOfReach {
		svc, repo, sess := levelWaitService(t, levels)
		svc.stores.AutoHandoffNotices = consumedNotice{}
		actor := domain.Actor{Kind: domain.ActorSession, UserID: 1, AgentID: sess.AgentID, SessionID: sess.ID}
		handoff, action, err := svc.depositInTurnNoticeHandoffNote(context.Background(), actor, sess, domain.AutoHandoffNotice{SessionID: sess.ID}, "the note")
		if err != nil || action.ID != 0 || handoff.HandoffNote != "the note" || len(repo.queued) != 1 {
			t.Errorf("%s: handoff %+v, action %d, queued %v, %v", name, handoff, action.ID, repo.queued, err)
		}
		assertWaits(t, name, repo)
	}
}

func TestAModelOfUnknownLevelIsKeptAndSaid(t *testing.T) {
	svc, sess := boundedHandoffService(t, `{"state":"confirmed"}`, "")
	repo := svc.stores.HandoffInventory.(*levelChainRepo)
	repo.model = "gemini-mystery"
	repo.spawn = launchedAs(t, map[string]any{"tool": "gemini", "model": repo.model})
	svc.gestures = seatRule{domain.SeatLevels{Highest: domain.CognitiveLevelStandard}}
	prep, err := svc.prepareHandoffLaunch(context.Background(), sess, RequestHandoffInput{Reason: "relay"})
	if err != nil || prep.Model != repo.model || prep.LevelFallback == nil || prep.LevelFallback.Obtained != "unknown" {
		t.Fatalf("model %q, fallback %+v, %v", prep.Model, prep.LevelFallback, err)
	}
}

func TestAWakeOnAnAPIKeyFollowsTheLevels(t *testing.T) {
	prep := preparedHandoff{Tool: "gemini", Model: "gemini-4-hydrogen-medium"}
	named := handoffParameters{RequesterNamed: true}
	byOwner := domain.Handoff{RequesterKind: domain.RequesterKindHuman}
	for name, levels := range levelsOutOfReach {
		svc, _, sess := levelWaitService(t, levels)
		if _, err := svc.boundedKeptSetup(context.Background(), sess, domain.Handoff{}, handoffParameters{}, prep); !errors.Is(err, domain.ErrOutsideLevels) {
			t.Errorf("%s: %v, want the wake-up to wait", name, err)
		}
		if _, err := svc.boundedKeptSetup(context.Background(), sess, byOwner, named, prep); err != nil {
			t.Errorf("%s: a setup the owner named: %v", name, err)
		}
	}
}
