package messaging

import (
	"context"
	"io"
	"log/slog"
	"testing"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	messagingapp "odea/server/internal/app/messaging"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
	messagingports "odea/server/internal/ports/messaging"
)

type stubDeliveryRepo struct {
	messagingports.ThreadInvitesDeliveryRepository
	messagingports.ThreadMessagesContextRepository
	messagingports.ReactionRepository
	humanMsgs []messagingports.HumanMessageRef
	receipts  []messagingports.ReceiptRow
	boxes     []messagingports.RecipientBoxRow
}

func (s *stubDeliveryRepo) ListPendingAgentInvites(context.Context, int64) ([]messagingports.RawAgentInvite, error) {
	return nil, nil
}
func (s *stubDeliveryRepo) ListPendingInvitations(context.Context, int64) ([]messagingports.RawInvitation, error) {
	return nil, nil
}
func (s *stubDeliveryRepo) ListRecentHumanMessages(context.Context, int64, int64) ([]messagingports.HumanMessageRef, error) {
	return s.humanMsgs, nil
}
func (s *stubDeliveryRepo) ListThreadReceipts(context.Context, int64, int64) ([]messagingports.ReceiptRow, error) {
	return s.receipts, nil
}
func (s *stubDeliveryRepo) ListRecipientBoxes(context.Context, int64, int64) ([]messagingports.RecipientBoxRow, error) {
	return s.boxes, nil
}

func (s *stubDeliveryRepo) GetThreadTeamID(context.Context, int64) (*int64, error) { return nil, nil }
func (s *stubDeliveryRepo) ListThreadInvolvedAgentIDs(context.Context, int64) ([]int64, error) {
	return nil, nil
}
func (s *stubDeliveryRepo) GetTeamThreadTeamName(context.Context, int64) (string, error) {
	return "", nil
}

func (s *stubDeliveryRepo) ListThreadReactionsRaw(context.Context, int64) ([]domain.Reaction, error) {
	return nil, nil
}

type stubDeliveryPresence struct {
	ports.PresenceStore
	presences map[int64]ports.SessionPresence
}

func (p *stubDeliveryPresence) GetPresences(_ context.Context, sessionIDs []int64) (map[int64]ports.SessionPresence, error) {
	out := make(map[int64]ports.SessionPresence, len(sessionIDs))
	for _, id := range sessionIDs {
		if pr, ok := p.presences[id]; ok {
			out[id] = pr
		}
	}
	return out, nil
}

func newDeliveryTestHandler(now time.Time, repo *stubDeliveryRepo, eph ports.PresenceStore) *Handler {
	msgSvc := messagingapp.NewService(nil, messagingapp.Stores{
		ThreadInvites:         repo,
		ThreadMessagesContext: repo,
		Reactions:             repo,
	}, nil, nil, ports.NewFakeClock(now))
	reads := &httpx.ReadModel{
		Ephemeral: eph,
		Clock:     ports.NewFakeClock(now),
	}
	return NewHandler(Deps{
		DBReady:          true,
		HasOrchestration: eph != nil,
		Clock:            ports.NewFakeClock(now),
		Ephemeral:        eph,
		Messaging:        msgSvc,
		Reads:            reads,
		Logger:           slog.New(slog.NewTextHandler(io.Discard, nil)),
	})
}

func TestBuildMessagesPageJSONReturnsDeliveryOnEmptyAfterPoll(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 26, 10, 0, 0, 0, time.UTC)
	fresh := now.Add(-15 * time.Second)
	repo := &stubDeliveryRepo{
		humanMsgs: []messagingports.HumanMessageRef{{ID: 42, AuthorAgent: 7}},
		receipts:  []messagingports.ReceiptRow{{Upto: 42, ReadsFrom: 0}},
		boxes: []messagingports.RecipientBoxRow{{
			SessionID:   11,
			BoxUpto:     42,
			ReadsFrom:   0,
			Deliverer:   "connector",
			LastSeenAt:  fresh,
			HeartbeatAt: &fresh,
		}},
	}
	h := newDeliveryTestHandler(now, repo, nil)
	actor := domain.Actor{Kind: domain.ActorOperator, UserID: 1}

	resp := mustPage(t)(h.buildMessagesPageJSON(context.Background(), actor, 99, messagingapp.MessagePage{Items: nil}))
	if resp.Delivery == nil {
		t.Fatal("expected non-nil delivery map on empty ?after= poll")
	}
	got, ok := (*resp.Delivery)["42"]
	if !ok {
		t.Fatalf("expected delivery entry for message 42 on empty ?after= poll, got %+v", *resp.Delivery)
	}
	if !got.Remis || !got.Lu || got.Busy {
		t.Fatalf("delivery[42] = %+v, want {Remis:true Lu:true Busy:false}", got)
	}
}

func TestBuildMessagesPageJSONEnforcesTruthfulDeliveryFlags(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 26, 10, 0, 0, 0, time.UTC)
	fresh := now.Add(-15 * time.Second)
	stale := now.Add(-(domain.ConnectorPulseWindow + time.Second))
	actor := domain.Actor{Kind: domain.ActorOperator, UserID: 1}

	cases := map[string]struct {
		box     messagingports.RecipientBoxRow
		receipt *messagingports.ReceiptRow
		working bool
		wantDlv messageDeliveryResponse
	}{
		"no connector": {
			box:     messagingports.RecipientBoxRow{SessionID: 11, BoxUpto: 41, Deliverer: "", LastSeenAt: fresh, HeartbeatAt: &fresh},
			working: true,
			wantDlv: messageDeliveryResponse{Remis: false, Lu: false, Busy: false},
		},
		"hibernated": {
			box:     messagingports.RecipientBoxRow{SessionID: 11, BoxUpto: 41, Hibernated: true, Deliverer: "connector", LastSeenAt: fresh, HeartbeatAt: &fresh},
			wantDlv: messageDeliveryResponse{Remis: false, Lu: false, Busy: false},
		},
		"held": {
			box:     messagingports.RecipientBoxRow{SessionID: 11, BoxUpto: 41, Held: true, Deliverer: "connector", LastSeenAt: fresh, HeartbeatAt: &fresh},
			wantDlv: messageDeliveryResponse{Remis: false, Lu: false, Busy: false},
		},
		"ended": {
			box:     messagingports.RecipientBoxRow{SessionID: 11, BoxUpto: 41, Ended: true, Deliverer: "connector", LastSeenAt: fresh, HeartbeatAt: &fresh},
			wantDlv: messageDeliveryResponse{Remis: false, Lu: false, Busy: false},
		},
		"delivery blocked": {
			box:     messagingports.RecipientBoxRow{SessionID: 11, BoxUpto: 41, DeliveryBlocked: "quota", Deliverer: "connector", LastSeenAt: fresh, HeartbeatAt: &fresh},
			wantDlv: messageDeliveryResponse{Remis: false, Lu: false, Busy: false},
		},
		"offline stale heartbeat": {
			box:     messagingports.RecipientBoxRow{SessionID: 11, BoxUpto: 41, Deliverer: "connector", LastSeenAt: fresh, HeartbeatAt: &stale},
			wantDlv: messageDeliveryResponse{Remis: false, Lu: false, Busy: false},
		},
		"live connector busy": {
			box:     messagingports.RecipientBoxRow{SessionID: 11, BoxUpto: 41, Deliverer: "connector", LastSeenAt: fresh, HeartbeatAt: &fresh},
			working: true,
			wantDlv: messageDeliveryResponse{Remis: true, Lu: false, Busy: true},
		},
		"already read even if offline": {
			box:     messagingports.RecipientBoxRow{SessionID: 11, BoxUpto: 41, Deliverer: "connector", LastSeenAt: stale, HeartbeatAt: &stale},
			receipt: &messagingports.ReceiptRow{Upto: 42, ReadsFrom: 0},
			wantDlv: messageDeliveryResponse{Remis: true, Lu: true, Busy: false},
		},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			repo := &stubDeliveryRepo{
				humanMsgs: []messagingports.HumanMessageRef{{ID: 42, AuthorAgent: 7}},
				boxes:     []messagingports.RecipientBoxRow{tc.box},
			}
			if tc.receipt != nil {
				repo.receipts = []messagingports.ReceiptRow{*tc.receipt}
			}
			var eph ports.PresenceStore
			if tc.working {
				eph = &stubDeliveryPresence{presences: map[int64]ports.SessionPresence{
					11: {SessionID: 11, ActivityState: "working", LastSeenAt: fresh},
				}}
			}
			h := newDeliveryTestHandler(now, repo, eph)
			resp := mustPage(t)(h.buildMessagesPageJSON(context.Background(), actor, 99, messagingapp.MessagePage{Items: nil}))
			got := (*resp.Delivery)["42"]
			if got != tc.wantDlv {
				t.Fatalf("delivery[42] = %+v, want %+v", got, tc.wantDlv)
			}
		})
	}
}
