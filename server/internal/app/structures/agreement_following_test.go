package structures

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"odea/server/internal/domain"
)

type laterClock struct{ after time.Duration }

func (clock laterClock) Now() time.Time { return testNow.Add(clock.after) }

func (store *agreementStore) ListAgreementWaits(ctx context.Context, crewID int64) ([]domain.AgreementWait, error) {
	pending, err := store.ListPendingAgreements(ctx, crewID)
	var waits []domain.AgreementWait
	for _, agreement := range pending {
		wait, isKept := store.waits[agreement.ID]
		if !isKept {
			wait.AskedAt = agreement.CreatedAt
		}
		wait.Agreement = agreement
		waits = append(waits, wait)
	}
	return waits, err
}

func (store *agreementStore) SaveAgreementWait(_ context.Context, wait domain.AgreementWait) error {
	if store.waits == nil {
		store.waits = map[int64]domain.AgreementWait{}
	}
	store.waits[wait.Agreement.ID] = wait
	return nil
}

func (store *agreementStore) ListSeatPauses(context.Context, int64) (map[int64]domain.OwnerPause, error) {
	return store.pauses, nil
}

func (store *agreementStore) follow(t *testing.T, desk *AgreementDesk, after time.Duration) int {
	t.Helper()
	desk.clock, store.told = laterClock{after}, map[int64]string{}
	work, _, _ := store.ReadCrewWork(t.Context(), 1, domain.AskedGesture{})
	followed, err := desk.FollowAgreements(t.Context(), work)
	if err != nil {
		t.Fatalf("follow the agreements: %v", err)
	}
	return followed
}

func TestAnUnansweredAgreementIsRemindedThenGoesUpToTheOwner(t *testing.T) {
	desk, store, _ := newDesk(t)
	_ = desk.AskAgreement(t.Context(), bySeat(), closer)
	for _, step := range []struct {
		name     string
		after    time.Duration
		followed int
		approver domain.SeatKey
		told     map[int64]string
	}{
		{"before the delay", time.Hour, 0, "lead", nil},
		{"the reminder", 2 * time.Hour, 1, "lead", map[int64]string{50: "still waits for your answer. Agreement 1"}},
		{"one reminder only", 3 * time.Hour, 0, "lead", nil},
		{"the seat above", 4 * time.Hour, 1, "chief", map[int64]string{
			80: "was reminded and has not answered. Agreement 1", 50: "you no longer have to answer it", 40: `now waits for seat "chief"`,
		}},
		{"the delay starts again", 5 * time.Hour, 0, "chief", nil},
		{"the seat above is reminded", 6 * time.Hour, 1, "chief", map[int64]string{80: "still waits"}},
		{"the owner", 8 * time.Hour, 1, "", map[int64]string{80: "went from your seat to the owner", 40: "now waits for the owner"}},
		{"the end of the way", 40 * time.Hour, 0, "", nil},
	} {
		if followed := store.follow(t, desk, step.after); followed != step.followed || store.agreements[0].Approver.Seat != step.approver || len(store.told) != len(step.told) {
			t.Errorf("%s: %d followed, at %+v, told %v", step.name, followed, store.agreements[0].Approver, store.told)
		}
		for session, want := range step.told {
			if !strings.Contains(store.told[session], want) {
				t.Errorf("%s: session %d reads %q, want %q", step.name, session, store.told[session], want)
			}
		}
	}
}

func TestAskingAgainDoesNotBringAnAgreementBackDown(t *testing.T) {
	desk, store, _ := newDesk(t)
	_ = desk.AskAgreement(t.Context(), bySeat(), closer)
	store.follow(t, desk, 2*time.Hour)
	store.follow(t, desk, 4*time.Hour)
	_ = desk.AskAgreement(t.Context(), bySeat(), closer)
	if got := store.agreements[0].Approver.Seat; got != "chief" || len(store.agreements) != 1 {
		t.Errorf("asked again, the agreement is at %q, %d wait", got, len(store.agreements))
	}
}

func TestAnAgreementFollowsWhoIsThereToAnswer(t *testing.T) {
	desk, store, _ := newDesk(t)
	_ = desk.AskAgreement(t.Context(), bySeat(), closer)
	store.pauses = map[int64]domain.OwnerPause{5: {IsWaiting: true}}
	if followed := store.follow(t, desk, 9*time.Hour); followed != 0 {
		t.Errorf("the lead waits for the owner, and %d agreements moved: %v", followed, store.told)
	}
	store.pauses, store.sessions = nil, append(slices.Clone(store.sessions), domain.CrewSession{Lineage: 9, Seat: "lead", CanAnswer: true})
	store.sessions[1].CanAnswer, store.lineages[90] = false, 9
	if store.follow(t, desk, time.Minute); !strings.HasPrefix(store.told[90], "Agreement 1") || len(store.told) != 1 {
		t.Errorf("a colleague of the one who left reads %v", store.told)
	}
	store.sessions[5].CanAnswer = false
	if store.follow(t, desk, 2*time.Minute); !strings.Contains(store.told[80], `no session of the seat "" is awake`) || store.agreements[0].Approver.Seat != "chief" {
		t.Errorf("nobody of the seat is awake: %v", store.told)
	}
}
