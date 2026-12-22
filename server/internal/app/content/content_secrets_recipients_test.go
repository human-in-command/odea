package content

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"testing"

	"odea/server/internal/domain"
	contentports "odea/server/internal/ports/content"
	"odea/shared/apiv3"
)

type recipientsStubAgents struct {
	contentports.ThreadAgentRepository
	active []int64
}

func (r recipientsStubAgents) ListActiveParticipantSessionIDs(_ context.Context, _ int64) ([]int64, error) {
	return r.active, nil
}

// The thread has active participant sessions 11 and 12. Session 20 is closed,
// session 30 belongs to another thread and 999 does not exist: the store lists
// only 11 and 12 for the thread.
func newRecipientsService() *Service {
	return &Service{stores: Stores{ThreadAgents: recipientsStubAgents{active: []int64{11, 12}}}}
}

func requireUnknownSessionRefusal(t *testing.T, requested int64) {
	t.Helper()
	_, err := newRecipientsService().secretRecipients(context.Background(), 1, []int64{11, requested})
	var got *domain.Refusal
	if !errors.As(err, &got) {
		t.Fatalf("session %d: expected a refusal, got %v", requested, err)
	}
	want := domain.NotFound(
		apiv3.CodeUnknownSession,
		fmt.Sprintf("Session %d was not found.", requested),
		"Verify the session identifier.",
	)
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("session %d: got %+v, want %+v", requested, got, want)
	}
}

func TestSecretRecipientsKeepsActiveParticipant(t *testing.T) {
	got, err := newRecipientsService().secretRecipients(context.Background(), 1, []int64{12, 11, 12})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if want := []int64{12, 11}; !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestSecretRecipientsRefusesClosedSession(t *testing.T) {
	requireUnknownSessionRefusal(t, 20)
}

func TestSecretRecipientsRefusesSessionOutsideThread(t *testing.T) {
	requireUnknownSessionRefusal(t, 30)
}

func TestSecretRecipientsRefusesUnknownNumber(t *testing.T) {
	requireUnknownSessionRefusal(t, 999)
}
