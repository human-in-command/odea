package app

import (
	"context"
	"errors"
	"testing"
	"time"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
	"odea/shared/apiv3"
)

type stubDecisionRepo struct {
	ports.MessagingRepository
	mandateInfo  ports.ThreadMandateSpeakerInfo
	participants []ports.DecisionParticipantRow
	ownerHumans  []ports.DecisionHumanSpeaker
	msgThreadID  int64
	msgThreadErr error
	readsFrom    int64
	insertedID   int64
	lastInsert   ports.CreateDecisionRecordParams
}

func (s *stubDecisionRepo) InsertDecisionRecord(_ context.Context, in ports.CreateDecisionRecordParams) (int64, error) {
	s.lastInsert = in
	return s.insertedID, nil
}
func (s *stubDecisionRepo) GetMessageThreadID(context.Context, int64) (int64, error) {
	return s.msgThreadID, s.msgThreadErr
}
func (s *stubDecisionRepo) GetParticipantReadsFrom(context.Context, int64, int64, *int64) (int64, error) {
	return s.readsFrom, nil
}
func (s *stubDecisionRepo) GetThreadMandateSpeakerInfo(context.Context, int64) (ports.ThreadMandateSpeakerInfo, error) {
	return s.mandateInfo, nil
}
func (s *stubDecisionRepo) ListParticipantsForDecision(context.Context, int64) ([]ports.DecisionParticipantRow, error) {
	return s.participants, nil
}
func (s *stubDecisionRepo) ListOwnerHumanSpeakers(context.Context, int64) ([]ports.DecisionHumanSpeaker, error) {
	return s.ownerHumans, nil
}

func TestCreateDecisionParity(t *testing.T) {
	t.Parallel()
	clk := ports.NewFakeClock(time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC))
	th := domain.ThreadSummary{ID: 10, State: domain.ThreadStateOpen}

	t.Run("rejects archived and closed thread states", func(t *testing.T) {
		for _, state := range []string{domain.ThreadStateArchived, domain.ThreadStateClosed} {
			if err := CheckDecisionThreadState(domain.ThreadSummary{ID: 10, State: state}, 10); !errors.Is(err, domain.ErrConflict) {
				t.Fatalf("CheckDecisionThreadState(%s) err = %v, want ErrConflict", state, err)
			}
		}
	})

	t.Run("requires mandate holder for said_by_human", func(t *testing.T) {
		other := int64(99)
		repo := &stubDecisionRepo{mandateInfo: ports.ThreadMandateSpeakerInfo{MandateHolder: &other}}
		svc := NewMessagingService(nil, repo, nil, nil, clk)
		sess := domain.Actor{Kind: domain.ActorSession, AgentID: 5}
		_, err := svc.CreateDecisionParity(context.Background(), sess, th, CreateDecisionParityInput{
			ThreadID: 10, Text: "Ship it", SaidByHuman: true, ActorAgentID: 5,
		})
		var ref *domain.Refusal
		if !errors.As(err, &ref) || ref.Code != apiv3.CodeNotMandateHolder {
			t.Fatalf("got err=%v, want CodeNotMandateHolder", err)
		}
	})

	t.Run("resolves implied human speaker and records decision", func(t *testing.T) {
		holder := int64(5)
		repo := &stubDecisionRepo{
			mandateInfo: ports.ThreadMandateSpeakerInfo{MandateHolder: &holder},
			participants: []ports.DecisionParticipantRow{
				{AgentID: 2, AgentName: "Louis", AgentType: "human"},
			},
			msgThreadID: 10,
			insertedID:  123,
		}
		svc := NewMessagingService(nil, repo, nil, nil, clk)
		sess := domain.Actor{Kind: domain.ActorSession, AgentID: 5}
		msgID := int64(55)
		res, err := svc.CreateDecisionParity(context.Background(), sess, th, CreateDecisionParityInput{
			ThreadID: 10, Text: "Ship it", SaidByHuman: true, MessageID: &msgID, ActorAgentID: 5,
		})
		if err != nil {
			t.Fatalf("unexpected err: %v", err)
		}
		if res.ID != 123 || res.Speaker == nil || res.Speaker.ID != 2 || repo.lastInsert.SaidByAgent == nil || *repo.lastInsert.SaidByAgent != 2 {
			t.Fatalf("unexpected result: %+v (lastInsert=%+v)", res, repo.lastInsert)
		}
	})
}
