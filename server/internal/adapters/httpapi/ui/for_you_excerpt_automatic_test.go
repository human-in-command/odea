package ui

import (
	"testing"
	"time"

	"odea/server/internal/domain"
	uiports "odea/server/internal/ports/ui"
)

// An automatic answer that left is marked and carries its card for the signed-in person only:
// an agent reading the same excerpt gets neither field.
func TestExcerptOfAutomaticAnswerIsOperatorOnly(t *testing.T) {
	t.Parallel()
	row := uiports.UIForYouExcerptRow{
		ThreadID: 1, MessageID: 42, AutoRequestID: 7, OwnerUserID: 5, AgentID: 9,
		AgentType: "claude", Author: "claude@laptop", AgentName: "claude",
		CreatedAt: time.Unix(0, 0).UTC(), Excerpt: "réponse",
	}

	operator := excerptOf(row, domain.Actor{Kind: domain.ActorOperator, UserID: 5}, nil)
	if operator.Automatic == nil || !*operator.Automatic {
		t.Fatalf("operator: automatic = %v, want true", operator.Automatic)
	}
	if operator.RequestID == nil || *operator.RequestID != 7 {
		t.Fatalf("operator: request_id = %v, want 7", operator.RequestID)
	}

	agent := excerptOf(row, domain.Actor{Kind: domain.ActorSession, UserID: 5}, nil)
	if agent.Automatic != nil {
		t.Fatalf("agent: automatic = %v, want absent", *agent.Automatic)
	}
	if agent.RequestID != nil {
		t.Fatalf("agent: request_id = %v, want absent", *agent.RequestID)
	}

	plain := row
	plain.AutoRequestID = 0
	none := excerptOf(plain, domain.Actor{Kind: domain.ActorOperator, UserID: 5}, nil)
	if none.Automatic != nil || none.RequestID != nil {
		t.Fatal("a message that is not an automatic answer carries neither field")
	}
}
