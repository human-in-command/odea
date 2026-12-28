package messaging

import (
	"context"
	"slices"
	"testing"
	"time"

	"odea/server/internal/domain"
	messagingports "odea/server/internal/ports/messaging"
)

type countingAudienceQueries struct {
	messagingports.ThreadQueryRepository
	thread domain.Thread
	reads  *int
}

func (q countingAudienceQueries) GetThread(context.Context, int64) (domain.Thread, error) {
	*q.reads++
	return q.thread, nil
}

type countingAudienceParticipants struct {
	messagingports.ParticipantReadRepository
	parts []domain.ThreadParticipant
	reads *int
}

func (r countingAudienceParticipants) ListParticipants(context.Context, int64) ([]domain.ThreadParticipant, error) {
	*r.reads++
	return r.parts, nil
}

func audienceChannels(bus *screensEventBus) []string {
	var channels []string
	for _, ev := range bus.events {
		channels = append(channels, ev.Channel)
	}
	return channels
}

func TestThreadAudiencePublishersReadTheThreadOnce(t *testing.T) {
	t.Parallel()
	owner := int64(3)
	parts := []domain.ThreadParticipant{{MachineID: 11, OwnerUserID: 5}}
	live := domain.LiveMessageCreated{ThreadID: 42, MessageID: 7, Event: "invited"}
	now := time.Date(2026, 12, 28, 9, 0, 0, 0, time.UTC)
	publishers := map[string]func(*Service){
		"wakeup": func(s *Service) { s.PublishThreadWakeup(context.Background(), 42, live, now) },
		"screens": func(s *Service) {
			s.PublishThreadScreensEvent(context.Background(), 42, live, now)
		},
	}
	for name, publish := range publishers {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			threadReads, partReads := 0, 0
			bus := &screensEventBus{}
			th := domain.Thread{ID: 42, OwnerUserID: &owner, TeamVisibility: "participants"}
			svc := NewService(nil, Stores{
				ThreadQueries:    countingAudienceQueries{thread: th, reads: &threadReads},
				ParticipantReads: countingAudienceParticipants{parts: parts, reads: &partReads},
			}, nil, bus, nil)
			publish(svc)
			if threadReads != 1 || partReads != 1 {
				t.Fatalf("reads = thread %d, participants %d; want 1 and 1", threadReads, partReads)
			}
		})
	}
}

func TestPublishThreadWakeupStillWakesParticipatingMachines(t *testing.T) {
	t.Parallel()
	owner := int64(3)
	bus := &screensEventBus{}
	th := domain.Thread{ID: 42, OwnerUserID: &owner, TeamVisibility: "participants"}
	reads := 0
	svc := NewService(nil, Stores{
		ThreadQueries:    countingAudienceQueries{thread: th, reads: &reads},
		ParticipantReads: screensParticipantReads{parts: []domain.ThreadParticipant{{MachineID: 11, OwnerUserID: 5}}},
	}, nil, bus, nil)
	svc.PublishThreadWakeup(context.Background(), 42, domain.LiveMessageCreated{ThreadID: 42, MessageID: 7}, time.Now())
	channels := audienceChannels(bus)
	for _, want := range []string{"thread_42", "machine_11", "user_3", "user_5"} {
		if !slices.Contains(channels, want) {
			t.Fatalf("channels = %v, want %s among them", channels, want)
		}
	}
}
