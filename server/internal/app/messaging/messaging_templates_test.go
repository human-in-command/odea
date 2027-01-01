package messaging

import (
	"context"
	"errors"
	"testing"
	"time"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

type templateStore struct {
	opener   domain.SeatedOpener
	origins  []domain.CrewThreadOrigin
	wakeups  []domain.StructureOrigin
	pins     []domain.CrewPin
	entered  []int64
	quiet    []int64
	isSeated bool
}

func (store *templateStore) FindSeatedOpener(_ context.Context, sessionID int64) (domain.SeatedOpener, bool, error) {
	store.opener.SessionID = sessionID
	return store.opener, store.isSeated, nil
}

func (store *templateStore) RecordCrewThread(_ context.Context, origin domain.CrewThreadOrigin) error {
	store.origins = append(store.origins, origin)
	return nil
}

func (store *templateStore) RecordCrewWakeup(_ context.Context, _ int64, origin domain.StructureOrigin) error {
	store.wakeups = append(store.wakeups, origin)
	return nil
}

func (store *templateStore) EnterOwnerAtOpening(_ context.Context, _, ownerUserID int64, _ time.Time) error {
	store.entered = append(store.entered, ownerUserID)
	return nil
}

func (store *templateStore) PinThreadDocuments(_ context.Context, _ int64, pins []domain.CrewPin, _ time.Time) error {
	store.pins = append(store.pins, pins...)
	return nil
}

func (store *templateStore) FindPlanThreadEntry(context.Context, int64, int64) (domain.PlanThreadEntry, bool, error) {
	return domain.PlanThreadEntry{}, false, nil
}

func (store *templateStore) SettlePlanWake(_ context.Context, _ int64, rule domain.PlanWakeRule) error {
	store.quiet = append(store.quiet, rule.Quiet...)
	return nil
}

func reviewTemplateStore() *templateStore {
	present := func(seat domain.SeatKey) domain.PlanParticipant {
		return domain.PlanParticipant{Party: domain.PlanPartySeat, Seat: seat, Entry: domain.PlanParticipantPresent, WokenByAll: seat != "reader"}
	}
	return &templateStore{isSeated: true, opener: domain.SeatedOpener{
		Crew: domain.Crew{ID: 4, Name: "Shop"}, OwnerUserID: 7, Seat: "dev",
		Version: domain.StructureVersion{
			StructureID: 9, Number: 3, Documents: map[domain.PlanDocumentKey]int64{"rules": 70},
			Plan: domain.StructurePlan{
				Seats: []domain.Seat{{Key: "dev", Name: "Developer"}, {Key: "reader", Name: "Reader"}, {Key: "night", Name: "Night reader"}},
				Templates: []domain.PlanThread{{
					Key: "review", Name: "Review", Goal: "Review a change of {name}", Documents: []domain.PlanDocumentKey{"rules"},
					Participants: []domain.PlanParticipant{present("dev"), present("reader"), present("night"), {Party: domain.PlanPartyOwner, Entry: domain.PlanParticipantPresent}},
					Wakeups:      []domain.PlanWakeup{{After: domain.PlanDuration(time.Hour), Seats: []domain.SeatKey{"reader"}, Text: "Look"}},
					End:          domain.PlanThreadEnd{Kind: domain.PlanThreadEndsAfterAnswer, Seats: []domain.SeatKey{"reader"}},
				}},
			},
		},
		Seated: map[domain.SeatKey][]domain.SeatedSession{"reader": {{SessionID: 221, Address: "bob@m"}}},
	}}
}

func openFromTemplate(templates *templateStore, input CreateThreadInput) (*createWithoutMeRepo, domain.ThreadDetail, error) {
	repo := &createWithoutMeRepo{stubLifecycleLeaveRepo: &stubLifecycleLeaveRepo{}}
	svc := serviceFor(repo, time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC))
	svc.stores.CrewTemplates, svc.stores.PlanThreadEntries = templates, templates
	detail, err := svc.CreateThread(context.Background(), creatorActor(), input)
	return repo, detail, err
}

func TestAThreadOpensWithWhatItsTemplateSays(t *testing.T) {
	templates := reviewTemplateStore()
	repo, detail, err := openFromTemplate(templates, CreateThreadInput{Subject: "Review the till", Template: "review"})
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	if repo.thread.Goal != "Review a change of Shop" || repo.thread.Access != domain.ThreadAccessInvitation {
		t.Errorf("thread = %+v", repo.thread)
	}
	if ids := participantAgentIDs(repo.participants); !ids[11] || !ids[21] || len(ids) != 2 {
		t.Errorf("participants = %+v, want the opener and the reader", repo.participants)
	}
	if len(templates.quiet) != 1 || templates.quiet[0] != 221 {
		t.Errorf("left asleep = %v, want the reader", templates.quiet)
	}
	if len(templates.origins) != 1 || templates.origins[0].ThreadID != 100 || templates.origins[0].Version != 3 || templates.origins[0].OpenedBy != "dev" {
		t.Errorf("origins = %+v", templates.origins)
	}
	if len(templates.pins) != 1 || templates.pins[0].DocumentID != 70 || len(templates.entered) != 1 || templates.entered[0] != 7 {
		t.Errorf("pins = %+v, owner entered %v", templates.pins, templates.entered)
	}
	if len(templates.wakeups) != 1 || templates.wakeups[0].Constraint != string(domain.PlanThreadConstraintWakeups) {
		t.Errorf("wake-ups = %+v", templates.wakeups)
	}
	if last := repo.createdMessages[len(repo.createdMessages)-1]; last.Event != string(domain.EventKindWake) {
		t.Errorf("last line = %+v, want the wake-up that was set", last)
	}
	if detail.OpeningHint == "" {
		t.Error("the opener is not told about the empty seat")
	}
}

func TestTheRuleKnowsWhichTemplateOpensTheThread(t *testing.T) {
	repo := &createWithoutMeRepo{stubLifecycleLeaveRepo: &stubLifecycleLeaveRepo{}}
	rule := &entryRule{isForeseen: true}
	svc := serviceFor(repo, time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC))
	templates := reviewTemplateStore()
	svc.stores.CrewTemplates, svc.stores.PlanThreadEntries = templates, templates
	svc.SetGestureObserver(rule)
	if _, err := svc.CreateThread(t.Context(), creatorActor(), CreateThreadInput{Subject: "Review the till", Template: "review"}); err != nil {
		t.Fatalf("open: %v", err)
	}
	if len(rule.asked) != 1 || rule.asked[0].Kind != domain.StructureGestureOpenThread || rule.asked[0].Template != "review" || len(rule.asked[0].Named) != 1 {
		t.Errorf("the rule was asked %+v, want the template and the reader it calls", rule.asked)
	}
}

func TestAThreadWithoutATemplateAsksNothingOfTheCrews(t *testing.T) {
	templates := reviewTemplateStore()
	repo, detail, err := openFromTemplate(templates, CreateThreadInput{Subject: "Review the till", Participants: []string{"bob@m"}})
	if err != nil || len(templates.origins) != 0 || repo.thread.Access != domain.ThreadAccessFree || detail.OpeningHint != "" {
		t.Errorf("thread = %+v, origins %+v, %v", repo.thread, templates.origins, err)
	}
}

func TestATemplateIsRefusedBeforeAnythingIsWritten(t *testing.T) {
	unseated := reviewTemplateStore()
	unseated.isSeated = false
	for name, tried := range map[string]struct {
		templates *templateStore
		input     CreateThreadInput
		code      apiv3.RefusalCode
	}{
		"a session without a seat": {unseated, CreateThreadInput{Template: "review"}, apiv3.CodeOutOfScope},
		"an unknown template":      {reviewTemplateStore(), CreateThreadInput{Template: "other"}, apiv3.CodeNotFound},
		"without its opener":       {reviewTemplateStore(), CreateThreadInput{Template: "review", WithoutMe: true}, apiv3.CodeInvalidField},
	} {
		tried.input.Subject = "Review the till"
		repo, _, err := openFromTemplate(tried.templates, tried.input)
		var refusal *domain.Refusal
		if !errors.As(err, &refusal) || refusal.Code != tried.code || repo.thread.ID != 0 || len(repo.createdMessages) != 0 {
			t.Errorf("%s: %v, thread %d", name, err, repo.thread.ID)
		}
	}
}
