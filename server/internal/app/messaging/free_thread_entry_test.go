package messaging

import (
	"context"
	"errors"
	"testing"
	"time"

	"odea/server/internal/app/shared"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

type entryRule struct {
	shared.GestureRule
	isForeseen bool
	asked      []domain.AskedGesture
}

func (rule *entryRule) ObserveGesture(_ context.Context, asked domain.AskedGesture) error {
	rule.asked = append(rule.asked, asked)
	if rule.isForeseen {
		return nil
	}
	return &domain.StoppedGesture{Refusal: domain.Conflict(apiv3.CodeStructureAgreement, "Not foreseen.", "Wait.")}
}

func (rule *entryRule) StopGesture(_ context.Context, stopped *domain.StoppedGesture, _ domain.KeptGesture) error {
	return stopped.Refusal
}

func (rule *entryRule) FindCrewOwner(context.Context, int64) int64 { return 0 }

func TestAFreeThreadOfACrewIsNotEnteredWithoutTheRule(t *testing.T) {
	owner, present := int64(1), int64(10)
	for name, isForeseen := range map[string]bool{"foreseen": true, "not foreseen": false} {
		repo := newStubEntryReceiptRepo(domain.Thread{
			ID: 100, Subject: "Release", State: domain.ThreadStateOpen, Scope: domain.ThreadScopePersonal,
			Access: domain.ThreadAccessFree, OwnerUserID: &owner, CreatedBy: 1,
		})
		repo.participants = []domain.ThreadParticipant{{ID: 1, ThreadID: 100, AgentID: 1, SessionID: &present, Role: "creator"}}
		rule := &entryRule{isForeseen: isForeseen}
		svc := newEntryReceiptTestService(repo, time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC))
		svc.SetGestureObserver(rule)
		newcomer := domain.Actor{Kind: domain.ActorSession, UserID: owner, AgentID: 2, SessionID: 20, AgentName: "writer", MachineName: "host"}

		if _, err := svc.PostMessage(t.Context(), newcomer, PostMessageInput{ThreadID: 100, Content: "Hello"}); err == nil || len(repo.participants) != 1 || len(repo.messages) != 0 {
			t.Errorf("%s: a message from outside the thread gives %v, %d present, %d messages", name, err, len(repo.participants), len(repo.messages))
		}
		_, err := svc.JoinThread(t.Context(), newcomer, 100, "to help")
		var refusal *domain.Refusal
		if isRefused := errors.As(err, &refusal); isRefused == isForeseen || (len(repo.participants) == 2) != isForeseen {
			t.Errorf("%s: join gives %v, %d present", name, err, len(repo.participants))
		}
		if len(rule.asked) != 1 || rule.asked[0].Kind != domain.StructureGestureEnterThread || rule.asked[0].Thread != 100 {
			t.Errorf("%s: the rule was asked %+v", name, rule.asked)
		}
	}
}
