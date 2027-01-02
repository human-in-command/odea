package handoff

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

type survivalRepo struct {
	*levelWaitRepo
	queue     []domain.AutoHandoffQueueEntry
	cancelled []int64
	endModes  map[int64]string
	attached  []int64
	nextActID int64
}

func (r *survivalRepo) EnqueueAutoHandoff(_ context.Context, sessionID, ownerUserID int64, queuedAt time.Time) (bool, error) {
	for _, entry := range r.queue {
		if entry.SessionID == sessionID {
			return false, nil
		}
	}
	r.queue = append(r.queue, domain.AutoHandoffQueueEntry{SessionID: sessionID, OwnerUserID: ownerUserID, QueuedAt: queuedAt})
	r.queued = append(r.queued, sessionID)
	return true, nil
}

func (r *survivalRepo) DequeueAutoHandoffsBatch(_ context.Context, sessionIDs []int64) error {
	drop := make(map[int64]struct{}, len(sessionIDs))
	for _, id := range sessionIDs {
		drop[id] = struct{}{}
	}
	out := r.queue[:0]
	for _, e := range r.queue {
		if _, rm := drop[e.SessionID]; !rm {
			out = append(out, e)
		}
	}
	r.queue = out
	return nil
}

func (r *survivalRepo) ListAutoHandoffQueue(context.Context) ([]domain.AutoHandoffQueueEntry, error) {
	return append([]domain.AutoHandoffQueueEntry(nil), r.queue...), nil
}

func (r *survivalRepo) ListAutoHandoffQueueByOwner(_ context.Context, ownerID int64) ([]domain.AutoHandoffQueueEntry, error) {
	var out []domain.AutoHandoffQueueEntry
	for _, e := range r.queue {
		if e.OwnerUserID == ownerID {
			out = append(out, e)
		}
	}
	return out, nil
}

func (r *survivalRepo) CreateAction(_ context.Context, act domain.Action) (domain.Action, error) {
	r.nextActID++
	act.ID = r.nextActID
	r.createdActions = append(r.createdActions, act)
	return act, nil
}

func (r *survivalRepo) UpdateHandoffNoteAndLaunch(_ context.Context, handoffID int64, note string, actionID int64, depositedAt time.Time) (domain.Handoff, error) {
	for sid, h := range r.handoffs {
		if h.ID == handoffID {
			h.State = domain.HandoffStateLaunch
			h.HandoffNote = note
			h.ActionID = &actionID
			if h.DepositedAt == nil {
				h.DepositedAt = &depositedAt
			}
			r.handoffs[sid] = h
			return h, nil
		}
	}
	return domain.Handoff{}, domain.ErrNotFound
}

func (r *survivalRepo) SilentlyCancelPendingHandoffNotes(_ context.Context, sessionID int64, _ domain.HandoffAbandonCause, _ string, now time.Time) (int64, error) {
	handoff, ok := r.handoffs[sessionID]
	if !ok || handoff.State != domain.HandoffStateNote {
		return 0, nil
	}
	handoff.State = domain.HandoffStateAbandoned
	handoff.AbandonedAt = &now
	r.handoffs[sessionID] = handoff
	r.cancelled = append(r.cancelled, handoff.ID)
	return 1, nil
}

func (r *survivalRepo) ReadSuccession(context.Context, int64, int64) (domain.Succession, error) {
	return domain.Succession{}, nil
}

func (r *survivalRepo) CompleteHandoffAttachment(_ context.Context, handoffID, _, _, successorSessionID int64, _ string, _ []byte, now time.Time) (bool, []domain.HandoffTransferredThread, error) {
	for sid, h := range r.handoffs {
		if h.ID == handoffID {
			h.State = domain.HandoffStateDone
			h.SuccessorSessionID = &successorSessionID
			h.DoneAt = &now
			r.handoffs[sid] = h
			r.attached = append(r.attached, successorSessionID)
			return true, []domain.HandoffTransferredThread{{ThreadID: 99, MessageID: 555}}, nil
		}
	}
	return false, nil, nil
}

func (r *survivalRepo) SetHandoffEnd(_ context.Context, handoffID int64, endMode string, _ *int64) error {
	if r.endModes == nil {
		r.endModes = map[int64]string{}
	}
	r.endModes[handoffID] = endMode
	return nil
}

func (r *survivalRepo) GetHandoffByID(_ context.Context, id int64) (domain.Handoff, error) {
	for _, h := range r.handoffs {
		if h.ID == id {
			return h, nil
		}
	}
	return domain.Handoff{}, domain.ErrNotFound
}

func TestDepositedHandoffSurvivesInvoluntaryStopEndToEnd(t *testing.T) {
	for _, endReason := range []apiv3.SessionEndReason{
		apiv3.SessionEndSessionLeft,
		apiv3.SessionEndFailed,
		apiv3.SessionEndExpired,
	} {
		t.Run(string(endReason), func(t *testing.T) {
			svc, baseRepo, sess := levelWaitService(t, domain.SeatLevels{
				Lowest:  domain.CognitiveLevelExpert,
				Highest: domain.CognitiveLevelExpert,
			})
			repo := &survivalRepo{levelWaitRepo: baseRepo, nextActID: 100}
			svc.stores.Handoffs = repo
			svc.stores.HandoffRelay = repo
			svc.stores.HandoffCore = repo
			svc.stores.AutoHandoffQueue = repo
			svc.stores.WarmHibernate = repo
			svc.stores.Launches = repo
			waitingHandoff(svc, baseRepo, false)

			actor := domain.Actor{Kind: domain.ActorSession, UserID: 1, AgentID: sess.AgentID, SessionID: sess.ID}
			kept, act, err := svc.DepositHandoffNote(context.Background(), actor, sess.ID, "resume here after reboot")
			if err != nil || act.ID != 0 || kept.DepositedAt == nil || len(repo.queue) != 1 {
				t.Fatalf("deposit: kept=%+v act=%d queue=%d err=%v", kept, act.ID, len(repo.queue), err)
			}

			endedAt := svc.clock.Now().UTC().Add(time.Minute)
			sessRepo := svc.sessions.(*lot1aSessionRepo)
			dead := sessRepo.sessions[sess.ID]
			dead.EndedAt = &endedAt
			dead.EndReason = endReason
			sessRepo.sessions[sess.ID] = dead

			launched, err := svc.DrainAutoHandoffQueue(context.Background())
			if err != nil || launched != 0 || len(repo.cancelled) != 0 || len(repo.queue) != 1 {
				t.Fatalf("drain while unavailable: launched=%d cancelled=%v queue=%d err=%v", launched, repo.cancelled, len(repo.queue), err)
			}

			repo.installations[0].Capabilities = []byte(`{"state":"confirmed","models":["gemini-4-hydrogen-medium","gemini-4-neon-xhigh"]}`)
			launched, err = svc.DrainAutoHandoffQueue(context.Background())
			if err != nil || launched != 1 || len(repo.createdActions) != 1 || len(repo.queue) != 0 {
				t.Fatalf("drain after model available: launched=%d actions=%d queue=%d err=%v", launched, len(repo.createdActions), len(repo.queue), err)
			}
			spawnAct := repo.createdActions[0]
			var params struct {
				HandoffID int64  `json:"handoff_id"`
				Brief     string `json:"brief"`
			}
			if err := json.Unmarshal(spawnAct.Parameters, &params); err != nil {
				t.Fatalf("unmarshal spawn params: %v", err)
			}
			if params.HandoffID != kept.ID || params.Brief != "resume here after reboot" {
				t.Fatalf("spawn params = %+v, want handoff %d with kept note", params, kept.ID)
			}

			successor := domain.SessionDetail{
				Session:   domain.Session{ID: 502, AgentID: sess.AgentID, Code: "s502r", Adapter: "gemini", LastSeenAt: endedAt.Add(time.Minute)},
				AgentName: sess.AgentName, AgentType: sess.AgentType, MachineID: sess.MachineID, MachineName: sess.MachineName, OwnerUserID: sess.OwnerUserID,
			}
			sessRepo.sessions[successor.ID] = successor
			done, handoffID, transferred, err := svc.CompleteHandoffInAttachTx(context.Background(), spawnAct, successor, kept.ID, endedAt.Add(time.Minute))
			if err != nil || !done || handoffID != kept.ID || len(transferred) != 1 {
				t.Fatalf("CompleteHandoffInAttachTx = (%v, %d, %+v, %v)", done, handoffID, transferred, err)
			}
			svc.AfterHandoffAttached(context.Background(), kept.ID, successor, endedAt.Add(time.Minute))
			if got := repo.endModes[kept.ID]; got != domain.HandoffEndClosed {
				t.Errorf("predecessor end_mode = %q, want %q", got, domain.HandoffEndClosed)
			}
			if len(repo.createdActions) != 1 {
				t.Errorf("unexpected terminate action queued for already-dead predecessor: %d actions", len(repo.createdActions))
			}
		})
	}
}

func TestDepositedHandoffCancelledOnIntentionalStop(t *testing.T) {
	svc, baseRepo, sess := levelWaitService(t, domain.SeatLevels{
		Lowest:  domain.CognitiveLevelExpert,
		Highest: domain.CognitiveLevelExpert,
	})
	repo := &survivalRepo{levelWaitRepo: baseRepo, nextActID: 100}
	svc.stores.Handoffs = repo
	svc.stores.HandoffRelay = repo
	svc.stores.HandoffCore = repo
	svc.stores.AutoHandoffQueue = repo
	svc.stores.WarmHibernate = repo
	svc.stores.Launches = repo
	waitingHandoff(svc, baseRepo, true)
	_, _ = repo.EnqueueAutoHandoff(context.Background(), sess.ID, 1, svc.clock.Now().UTC())

	endedAt := svc.clock.Now().UTC().Add(time.Minute)
	sessRepo := svc.sessions.(*lot1aSessionRepo)
	stopped := sessRepo.sessions[sess.ID]
	stopped.EndedAt = &endedAt
	stopped.EndReason = apiv3.SessionEndStopRequested
	sessRepo.sessions[sess.ID] = stopped

	repo.installations[0].Capabilities = []byte(`{"state":"confirmed","models":["gemini-4-neon-xhigh"]}`)
	launched, err := svc.DrainAutoHandoffQueue(context.Background())
	if err != nil || launched != 0 || len(repo.cancelled) != 1 || len(repo.queue) != 0 || len(repo.createdActions) != 0 {
		t.Fatalf("intentional stop: launched=%d cancelled=%v queue=%d actions=%d err=%v",
			launched, repo.cancelled, len(repo.queue), len(repo.createdActions), err)
	}
}
