package messaging

import (
	"context"
	"errors"
	"testing"
	"time"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
	messagingports "odea/server/internal/ports/messaging"
	"odea/shared/apiv3"
)

const automaticMessageID = int64(77)

type stubDecisionRepo struct {
	mandateInfo  messagingports.ThreadMandateSpeakerInfo
	participants []messagingports.DecisionParticipantRow
	ownerHumans  []messagingports.DecisionHumanSpeaker
	msgThreadID  int64
	msgThreadErr error
	readsFrom    int64
	readsFromErr error
	insertedID   int64
	lastInsert   messagingports.CreateDecisionRecordParams
}

func (s *stubDecisionRepo) InsertDecisionRecord(_ context.Context, in messagingports.CreateDecisionRecordParams) (int64, error) {
	s.lastInsert = in
	return s.insertedID, nil
}
func (s *stubDecisionRepo) GetCitedMessage(_ context.Context, id int64) (domain.CitedMessage, error) {
	return domain.CitedMessage{ThreadID: s.msgThreadID, Automatic: id == automaticMessageID}, s.msgThreadErr
}
func (s *stubDecisionRepo) GetParticipantReadsFrom(context.Context, int64, int64, *int64) (int64, error) {
	return s.readsFrom, s.readsFromErr
}
func (s *stubDecisionRepo) GetThreadMandateSpeakerInfo(context.Context, int64) (messagingports.ThreadMandateSpeakerInfo, error) {
	return s.mandateInfo, nil
}
func (s *stubDecisionRepo) ListParticipantsForDecision(context.Context, int64) ([]messagingports.DecisionParticipantRow, error) {
	return s.participants, nil
}
func (s *stubDecisionRepo) ListOwnerHumanSpeakers(context.Context, int64) ([]messagingports.DecisionHumanSpeaker, error) {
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
		repo := &stubDecisionRepo{mandateInfo: messagingports.ThreadMandateSpeakerInfo{MandateHolder: &other}}
		svc := NewService(nil, Stores{Decisions: repo}, nil, nil, clk)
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
			mandateInfo: messagingports.ThreadMandateSpeakerInfo{MandateHolder: &holder},
			participants: []messagingports.DecisionParticipantRow{
				{AgentID: 2, AgentName: "Louis", AgentType: "human"},
			},
			msgThreadID: 10,
			insertedID:  123,
		}
		svc := NewService(nil, Stores{Decisions: repo}, nil, nil, clk)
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

	t.Run("a decision citing an automatic answer is not said by the human", func(t *testing.T) {
		holder := int64(5)
		repo := &stubDecisionRepo{
			mandateInfo:  messagingports.ThreadMandateSpeakerInfo{MandateHolder: &holder},
			participants: []messagingports.DecisionParticipantRow{{AgentID: 2, AgentName: "Person", AgentType: "human"}},
			msgThreadID:  10,
			insertedID:   124,
		}
		svc := NewService(nil, Stores{Decisions: repo}, nil, nil, clk)
		msgID := automaticMessageID
		res, err := svc.CreateDecisionParity(context.Background(), domain.Actor{Kind: domain.ActorSession, AgentID: 5}, th, CreateDecisionParityInput{
			ThreadID: 10, Text: "Ship it", SaidByHuman: true, MessageID: &msgID, ActorAgentID: 5,
		})
		if err != nil || res.SaidByHuman || res.Speaker != nil || repo.lastInsert.SaidByHuman || repo.lastInsert.SaidByAgent != nil {
			t.Fatalf("got %+v, %v (insert %+v)", res, err, repo.lastInsert)
		}
	})

	t.Run("returns error when GetParticipantReadsFrom fails", func(t *testing.T) {
		wantErr := errors.New("reads_from lookup failed")
		repo := &stubDecisionRepo{
			msgThreadID:  10,
			readsFromErr: wantErr,
			insertedID:   125,
		}
		svc := NewService(nil, Stores{Decisions: repo}, nil, nil, clk)
		msgID := int64(55)
		_, err := svc.CreateDecisionParity(context.Background(), domain.Actor{Kind: domain.ActorSession, AgentID: 5}, th, CreateDecisionParityInput{
			ThreadID: 10, Text: "Ship it", MessageID: &msgID, ActorAgentID: 5,
		})
		if !errors.Is(err, wantErr) {
			t.Fatalf("got err=%v, want %v", err, wantErr)
		}
		if repo.lastInsert.ThreadID != 0 {
			t.Fatalf("decision was inserted despite readsFrom error: %+v", repo.lastInsert)
		}
	})
}
