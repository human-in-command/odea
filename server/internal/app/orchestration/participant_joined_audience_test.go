package orchestration

import (
	"context"
	"encoding/json"
	"slices"
	"testing"
	"time"

	messagingapp "odea/server/internal/app/messaging"
	"odea/server/internal/domain"
	messagingports "odea/server/internal/ports/messaging"
)

type joinedThreadQueries struct {
	messagingports.ThreadQueryRepository
	thread domain.Thread
}

func (q joinedThreadQueries) GetThread(context.Context, int64) (domain.Thread, error) {
	return q.thread, nil
}

type joinedParticipantReads struct {
	messagingports.ParticipantReadRepository
	parts []domain.ThreadParticipant
}

func (r joinedParticipantReads) ListParticipants(context.Context, int64) ([]domain.ThreadParticipant, error) {
	return r.parts, nil
}

func TestParticipantJoinedReachesTheThreadScreensOnly(t *testing.T) {
	t.Parallel()
	owner := int64(3)
	bus := &recordingEventBus{}
	msg := messagingapp.NewService(nil, messagingapp.Stores{
		ThreadQueries:    joinedThreadQueries{thread: domain.Thread{ID: 42, OwnerUserID: &owner, TeamVisibility: "participants"}},
		ParticipantReads: joinedParticipantReads{parts: []domain.ThreadParticipant{{MachineID: 11, OwnerUserID: 5}}},
	}, nil, bus, nil)
	s := &Service{bus: bus, messaging: msg}
	joined := domain.LiveParticipantJoined{ActionID: 1, SessionID: 2, ThreadID: 42, MessageID: 7}
	s.publishThreadParticipantJoined(context.Background(), 42, joined, time.Date(2026, 12, 28, 9, 0, 0, 0, time.UTC))

	var channels []string
	for _, ev := range bus.events {
		channels = append(channels, ev.Channel)
		if ev.Type != string(domain.LiveTypeParticipantJoined) {
			t.Fatalf("event type = %q, want participant.joined", ev.Type)
		}
	}
	for _, want := range []string{"thread_42", "user_3", "user_5"} {
		if !slices.Contains(channels, want) {
			t.Fatalf("channels = %v, want %s among them", channels, want)
		}
	}
	if slices.Contains(channels, "machine_11") {
		t.Fatalf("channels = %v, must not wake machine_11", channels)
	}
	var payload struct {
		SessionID int64 `json:"session_id"`
		ThreadID  int64 `json:"thread_id"`
	}
	if err := json.Unmarshal(bus.events[0].Payload, &payload); err != nil || payload.ThreadID != 42 || payload.SessionID != 2 {
		t.Fatalf("payload = %+v (%v), want thread 42 and session 2", payload, err)
	}
}
