package structures

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"testing"
	"time"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

var (
	asker  = domain.Actor{Kind: domain.ActorSession, UserID: 1, SessionID: 40, SessionCode: "aaaaa", AgentName: "writer", MachineName: "host"}
	lead   = domain.Actor{Kind: domain.ActorSession, UserID: 1, SessionID: 50}
	closer = domain.KeptGesture{Asker: asker, Call: domain.KeptCallCloseThread, Reason: "finished", Input: []byte(`{"ThreadID":7}`)}
)

type agreementStore struct {
	*memoryStore
	agreements []domain.CrewAgreement
	lineages   map[int64]int64
	ended      bool
	sessions   []domain.CrewSession
	plan       domain.StructurePlan
	waits      map[int64]domain.AgreementWait
	pauses     map[int64]domain.OwnerPause
}

func (store *agreementStore) KeepAgreement(_ context.Context, agreement domain.CrewAgreement) (int64, error) {
	agreement.ID = int64(len(store.agreements) + 1)
	store.agreements = append(store.agreements, agreement)
	return agreement.ID, nil
}

func (store *agreementStore) FindAgreement(_ context.Context, agreementID int64) (domain.CrewAgreement, error) {
	if agreementID < 1 || agreementID > int64(len(store.agreements)) {
		return domain.CrewAgreement{}, domain.ErrNotFound
	}
	return store.agreements[agreementID-1], nil
}

func (store *agreementStore) LockAgreement(ctx context.Context, agreementID int64) (domain.CrewAgreement, error) {
	return store.FindAgreement(ctx, agreementID)
}

func (store *agreementStore) SettleAgreement(_ context.Context, agreement domain.CrewAgreement) error {
	store.agreements[agreement.ID-1] = agreement
	return nil
}

func (store *agreementStore) ListPendingAgreements(_ context.Context, crewID int64) ([]domain.CrewAgreement, error) {
	var pending []domain.CrewAgreement
	for _, agreement := range store.agreements {
		isFollowed := slices.ContainsFunc(store.agreements, func(next domain.CrewAgreement) bool {
			return next.Follows == agreement.ID && next.State == domain.CrewAgreementPending
		})
		if (crewID == 0 || crewID == agreement.CrewID) && (agreement.State == domain.CrewAgreementPending || isFollowed) {
			pending = append(pending, agreement)
		}
	}
	return pending, nil
}

func (store *agreementStore) ListPendingOwnerAgreements(ctx context.Context, _ int64) ([]domain.CrewAgreement, error) {
	return store.ListPendingAgreements(ctx, 0)
}

func (store *agreementStore) ChooseLeastLoaded(_ context.Context, lineages []int64) (int64, error) {
	if len(lineages) == 0 {
		return 0, nil
	}
	return lineages[0] * 10, nil
}

func (store *agreementStore) ReadRelayActor(context.Context, int64) (domain.Actor, bool, error) {
	relay := asker
	relay.SessionID = 41
	return relay, !store.ended, nil
}

func (store *agreementStore) ReadSessionRolesByAddress(context.Context, int64, []string) (map[string]string, error) {
	return nil, nil
}

func (store *agreementStore) TellRelay(ctx context.Context, sessionID int64, line string, now time.Time) error {
	return store.TellSession(ctx, sessionID, line, now)
}

func (store *agreementStore) GetStructureCaller(_ context.Context, _, sessionID int64) (domain.StructureCaller, error) {
	return domain.StructureCaller{CrewID: 1, Lineage: store.lineages[sessionID]}, nil
}

func (store *agreementStore) ReadCrewWork(context.Context, int64, domain.AskedGesture) (domain.CrewWork, bool, error) {
	return domain.CrewWork{CrewID: 1, StructureID: 1, Version: 1, Mode: domain.CrewBlocks, Situation: domain.CrewSituation{
		Owner: 1, Sessions: store.sessions, Plan: store.plan,
	}}, true, nil
}

type gestureMaker struct {
	made []domain.KeptGesture
	err  error
	next func(domain.KeptGesture) error
}

func (maker *gestureMaker) RepeatKeptGesture(_ context.Context, kept domain.KeptGesture) (domain.MadeGesture, error) {
	if maker.next != nil {
		if err := maker.next(kept); err != nil {
			return domain.MadeGesture{}, err
		}
	}
	maker.made = append(maker.made, kept)
	return domain.MadeGesture{}, maker.err
}

type openThreads struct{ isReadable bool }

func (threads openThreads) CanReadThread(context.Context, domain.Actor, int64) (bool, error) {
	return threads.isReadable, nil
}

func (openThreads) LoadThread(context.Context, int64) (domain.Thread, error) {
	return domain.Thread{Subject: "Launch plan"}, nil
}

type publicNames map[int64]string

func (names publicNames) ResolvePublicAgentNames(_ context.Context, agentIDs []int64, _ map[int64]int64) map[int64]domain.PublicAgentName {
	found := map[int64]domain.PublicAgentName{}
	for _, agentID := range agentIDs {
		if name, isKnown := names[agentID]; isKnown {
			found[agentID] = domain.PublicAgentName{Name: name}
		}
	}
	return found
}

func (publicNames) ResolveThreadAgentIDsByRefs(context.Context, int64, []string, []string) []int64 {
	return nil
}

func newDesk(t *testing.T) (*AgreementDesk, *agreementStore, *gestureMaker) {
	t.Helper()
	store := &agreementStore{
		memoryStore: &memoryStore{told: map[int64]string{}, records: []domain.StructureRecord{{ID: 1, OwnerUserID: 1}}},
		lineages:    map[int64]int64{40: 4, 50: 5, 60: 6, 70: 7, 80: 8},
		sessions: []domain.CrewSession{
			{Lineage: 4, Seat: "writer", CanAnswer: true},
			{Lineage: 5, Seat: "lead", CanAnswer: true},
			{Lineage: 6, Seat: "lead", LaunchedBy: 4, CanAnswer: true},
			{Lineage: 7, Seat: "writer", CanAnswer: true},
			{Lineage: 8, Seat: "chief", CanAnswer: true},
		},
		plan: domain.StructurePlan{Seats: []domain.Seat{{Key: "writer", Above: "lead"}, {Key: "lead", Above: "chief"}, {Key: "chief"}}},
	}
	store.crews = []domain.CrewAtWork{{Crew: domain.Crew{ID: 1, StructureID: 1}}}
	desk := NewAgreementDesk(memoryTx{store: store.memoryStore}, AgreementStores{
		Agreements: store, Waits: store, Relays: store, Works: store, Crews: store, Locks: store, Seats: store, Callers: store, Names: publicNames{81: "Shop · Claude Code"},
	}, fixedClock{}, slog.New(slog.DiscardHandler))
	maker := &gestureMaker{}
	desk.SetGestures(maker, maker, openThreads{})
	return desk, store, maker
}

func needed(approver domain.CrewMember) domain.NeededAgreement {
	return domain.NeededAgreement{
		OwnerUserID: 1, CrewID: 1, StructureID: 1, Version: 1, Gesture: domain.StructureGestureCloseThread, Thread: 7,
		Asker:    domain.CrewMember{Party: domain.PlanPartySeat, Seat: "writer", Lineage: 4},
		Approver: approver, Approvers: []int64{5}, Why: "Only the lead closes this thread.",
	}
}

func bySeat() domain.NeededAgreement {
	return needed(domain.CrewMember{Party: domain.PlanPartySeat, Seat: "lead"})
}

func TestAnAgreementIsAskedOnceAndSignalled(t *testing.T) {
	desk, store, _ := newDesk(t)
	for range 2 {
		var refusal *domain.Refusal
		if err := desk.AskAgreement(context.Background(), bySeat(), closer); !errors.As(err, &refusal) ||
			refusal.Code != apiv3.CodeStructureAgreement || !strings.Contains(refusal.WhatToDo, `seat "lead"`) {
			t.Fatalf("the one who asks reads %v", err)
		}
	}
	if len(store.agreements) != 1 {
		t.Fatalf("%d agreements wait, want one", len(store.agreements))
	}
	signal := store.told[50]
	for _, said := range []string{"close thread 7", "writer@host#aaaaa", "finished", "odea agreement 1 yes"} {
		if !strings.Contains(signal, said) {
			t.Errorf("the signal %q does not say %q", signal, said)
		}
	}
	if strings.Count(signal, "Agreement 1") != 1 {
		t.Errorf("the seat above is told twice: %q", signal)
	}
}

func TestOnlyTheSeatAboveOrTheOwnerAnswers(t *testing.T) {
	cases := map[string]struct {
		by      domain.Actor
		allowed bool
	}{
		"the seat above":             {by: lead, allowed: true},
		"the owner":                  {by: alice, allowed: true},
		"the one who asks":           {by: asker},
		"a colleague of its seat":    {by: domain.Actor{Kind: domain.ActorSession, UserID: 1, SessionID: 70}},
		"a session it has launched":  {by: domain.Actor{Kind: domain.ActorSession, UserID: 1, SessionID: 60}},
		"somebody else's own screen": {by: bob},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			desk, store, maker := newDesk(t)
			_ = desk.AskAgreement(context.Background(), bySeat(), closer)
			_, err := desk.AnswerAgreement(context.Background(), tc.by, 1, domain.AgreementAnswer{IsAccepted: true})
			if (err == nil) != tc.allowed || (len(maker.made) == 1) != tc.allowed {
				t.Errorf("err = %v, %d gestures made, allowed = %v", err, len(maker.made), tc.allowed)
			}
			if !tc.allowed && store.agreements[0].State != domain.CrewAgreementPending {
				t.Errorf("the agreement is %s", store.agreements[0].State)
			}
		})
	}
}

func TestAnAgreementOfAnotherAccountIsNotFound(t *testing.T) {
	desk, _, _ := newDesk(t)
	_ = desk.AskAgreement(context.Background(), bySeat(), closer)
	stranger := domain.Actor{Kind: domain.ActorSession, UserID: 2, SessionID: 50}
	for name, actor := range map[string]domain.Actor{"screen": bob, "session": stranger} {
		_, err := desk.AnswerAgreement(context.Background(), actor, 1, domain.AgreementAnswer{IsAccepted: true})
		if !errors.Is(err, domain.ErrNotFound) {
			t.Errorf("%s: err = %v", name, err)
		}
		if _, missing := desk.AnswerAgreement(context.Background(), actor, 99, domain.AgreementAnswer{IsAccepted: true}); !errors.Is(missing, domain.ErrNotFound) {
			t.Errorf("%s: a missing agreement gives %v", name, missing)
		}
	}
}

func TestAnAgreedGestureIsMadeInTheNameOfTheRelay(t *testing.T) {
	desk, store, maker := newDesk(t)
	_ = desk.AskAgreement(context.Background(), bySeat(), closer)
	settled, err := desk.AnswerAgreement(context.Background(), lead, 1, domain.AgreementAnswer{IsAccepted: true})
	if err != nil || settled.State != domain.CrewAgreementMade || settled.AnsweredBySession != 50 {
		t.Fatalf("settled = %+v, err = %v", settled, err)
	}
	if len(maker.made) != 1 || maker.made[0].Asker.SessionID != 41 || maker.made[0].Call != domain.KeptCallCloseThread {
		t.Errorf("made = %+v", maker.made)
	}
	if !strings.Contains(store.told[40], "accepted, and done") {
		t.Errorf("the one who asked reads %q", store.told[40])
	}
	var refusal *domain.Refusal
	if _, err := desk.AnswerAgreement(context.Background(), lead, 1, domain.AgreementAnswer{IsAccepted: true}); !errors.As(err, &refusal) ||
		refusal.Code != apiv3.CodeAlreadyDecided {
		t.Errorf("a second answer gives %v", err)
	}
}

func TestAnAgreementPastALimitDoesNothingAndSaysWhy(t *testing.T) {
	desk, store, maker := newDesk(t)
	maker.err = domain.Conflict(apiv3.CodeStructureRefuses, "The limit of 3 threads is reached.", "Close one.")
	_ = desk.AskAgreement(context.Background(), bySeat(), closer)
	settled, err := desk.AnswerAgreement(context.Background(), lead, 1, domain.AgreementAnswer{IsAccepted: true})
	if err != nil || settled.State != domain.CrewAgreementNotMade || !strings.Contains(settled.AnswerReason, "limit of 3") {
		t.Errorf("settled = %+v, err = %v", settled, err)
	}
	if !strings.Contains(store.told[40], "not done") || !strings.Contains(store.told[40], "limit of 3") {
		t.Errorf("the one who asked reads %q", store.told[40])
	}
}

func TestARefusedAgreementNeedsAReason(t *testing.T) {
	desk, store, maker := newDesk(t)
	_ = desk.AskAgreement(context.Background(), bySeat(), closer)
	if _, err := desk.AnswerAgreement(context.Background(), lead, 1, domain.AgreementAnswer{Reason: "  "}); err == nil {
		t.Error("a refusal without a reason is accepted")
	}
	settled, err := desk.AnswerAgreement(context.Background(), lead, 1, domain.AgreementAnswer{Reason: "Still in use."})
	if err != nil || settled.State != domain.CrewAgreementRefused || len(maker.made) != 0 {
		t.Errorf("settled = %+v, err = %v, made = %d", settled, err, len(maker.made))
	}
	if !strings.Contains(store.told[40], "Still in use.") {
		t.Errorf("the one who asked reads %q", store.told[40])
	}
}

func TestAgreementRefusalReasonLimitDependsOnActorKind(t *testing.T) {
	ctx := context.Background()
	operatorMax := strings.Repeat("é", domain.OperatorAgreementReasonMax)
	operatorTooLong := strings.Repeat("é", domain.OperatorAgreementReasonMax+1)
	sessionMax := strings.Repeat("é", domain.AgreementReasonMax)
	sessionTooLong := strings.Repeat("é", domain.AgreementReasonMax+1)

	desk, _, _ := newDesk(t)
	_ = desk.AskAgreement(ctx, bySeat(), closer)
	_, err := desk.AnswerAgreement(ctx, alice, 1, domain.AgreementAnswer{Reason: operatorTooLong})
	wantRefusal(t, "operator >4000", err, apiv3.CodeInvalidField)
	settled, err := desk.AnswerAgreement(ctx, alice, 1, domain.AgreementAnswer{Reason: operatorMax})
	if err != nil || settled.State != domain.CrewAgreementRefused || settled.AnswerReason != operatorMax {
		t.Fatalf("operator 4000 runes = %+v, %v", settled, err)
	}

	agentDesk, _, _ := newDesk(t)
	_ = agentDesk.AskAgreement(ctx, bySeat(), closer)
	_, err = agentDesk.AnswerAgreement(ctx, lead, 1, domain.AgreementAnswer{Reason: sessionTooLong})
	wantRefusal(t, "session >500", err, apiv3.CodeInvalidField)
	agentSettled, err := agentDesk.AnswerAgreement(ctx, lead, 1, domain.AgreementAnswer{Reason: sessionMax})
	if err != nil || agentSettled.State != domain.CrewAgreementRefused || agentSettled.AnswerReason != sessionMax {
		t.Fatalf("session 500 runes = %+v, %v", agentSettled, err)
	}
}

func TestTheAgreementFallsWhenNobodyTookOver(t *testing.T) {
	desk, store, maker := newDesk(t)
	_ = desk.AskAgreement(context.Background(), bySeat(), closer)
	store.ended = true
	settled, err := desk.AnswerAgreement(context.Background(), lead, 1, domain.AgreementAnswer{IsAccepted: true})
	if err != nil || settled.State != domain.CrewAgreementNotMade || len(maker.made) != 0 {
		t.Errorf("settled = %+v, err = %v, made = %d", settled, err, len(maker.made))
	}
}

func TestTheTitleIsShownOnlyToWhoReadsTheThread(t *testing.T) {
	for name, isReadable := range map[string]bool{"reads it": true, "does not": false} {
		t.Run(name, func(t *testing.T) {
			desk, _, maker := newDesk(t)
			desk.SetGestures(maker, maker, openThreads{isReadable: isReadable})
			_ = desk.AskAgreement(context.Background(), bySeat(), closer)
			waiting, err := desk.ListWaitingAgreements(context.Background(), lead)
			if err != nil || len(waiting) != 1 || (waiting[0].ThreadSubject != "") != isReadable {
				t.Errorf("waiting = %+v, err = %v", waiting, err)
			}
			if mine, err := desk.ListWaitingAgreements(context.Background(), asker); err != nil || len(mine) != 0 {
				t.Errorf("the one who asks sees %d agreements to answer (%v)", len(mine), err)
			}
		})
	}
}

func TestWhoAnswersIsReadAgainWhenTheSeatEmpties(t *testing.T) {
	chief := domain.Actor{Kind: domain.ActorSession, UserID: 1, SessionID: 80}
	for name, tc := range map[string]struct {
		left    []domain.CrewSession
		by      domain.Actor
		seat    domain.SeatKey
		isOwner bool
	}{
		"the seat above answers": {left: []domain.CrewSession{{Lineage: 5, Seat: "lead"}, {Lineage: 6, Seat: "lead", LaunchedBy: 4, CanAnswer: true}, {Lineage: 8, Seat: "chief", CanAnswer: true}}, by: chief, seat: "chief"},
		"nobody is left above":   {left: []domain.CrewSession{{Lineage: 5, Seat: "lead"}, {Lineage: 8, Seat: "chief"}}, by: alice, isOwner: true},
	} {
		t.Run(name, func(t *testing.T) {
			desk, store, maker := newDesk(t)
			_ = desk.AskAgreement(t.Context(), bySeat(), closer)
			if cards, err := desk.ListWaitingAgreements(t.Context(), alice); err != nil || len(cards) != 0 {
				t.Errorf("while the seat is held, the owner sees %+v, %v", cards, err)
			}
			store.sessions = tc.left
			waiting, err := desk.ListWaitingAgreements(t.Context(), tc.by)
			if err != nil || len(waiting) != 1 || (waiting[0].Approver.Party == domain.PlanPartyOwner) != tc.isOwner || waiting[0].Approver.Seat != tc.seat {
				t.Fatalf("waiting = %+v, %v", waiting, err)
			}
			settled, err := desk.AnswerAgreement(t.Context(), tc.by, 1, domain.AgreementAnswer{IsAccepted: true})
			if err != nil || settled.State != domain.CrewAgreementMade {
				t.Fatalf("settled = %+v, %v", settled, err)
			}
			if given := maker.made[0].Given[0].By; given.Seat != tc.seat || (given.Party == domain.PlanPartyOwner) != tc.isOwner {
				t.Errorf("given by %+v", given)
			}
		})
	}
}

func TestAskingAgainTellsWhoAnswersNow(t *testing.T) {
	desk, store, _ := newDesk(t)
	_ = desk.AskAgreement(t.Context(), bySeat(), closer)
	above := needed(domain.CrewMember{Party: domain.PlanPartySeat, Seat: "chief"})
	above.Approvers = []int64{8}
	for range 2 {
		var refusal *domain.Refusal
		if err := desk.AskAgreement(t.Context(), above, closer); !errors.As(err, &refusal) || !strings.Contains(refusal.WhatToDo, `seat "chief"`) {
			t.Fatalf("asking again gives %v", err)
		}
	}
	if len(store.agreements) != 1 || store.agreements[0].Approver.Seat != "chief" || strings.Count(store.told[80], "Agreement 1") != 1 {
		t.Errorf("agreements = %+v, the seat above reads %q", store.agreements, store.told[80])
	}
}

func TestTheSameGestureWaitsOnceWhenItsTargetIsNamedAnotherWay(t *testing.T) {
	desk, store, _ := newDesk(t)
	removal := bySeat()
	for _, address := range []string{"reviewer@host#ab12", "reviewer@host#cd34"} {
		removal.Targets = []domain.AgreementTarget{{Asked: domain.RecordedActor{Agent: 80}, Address: address}}
		_ = desk.AskAgreement(t.Context(), removal, closer)
	}
	if len(store.agreements) != 1 || strings.Count(store.told[50], "Agreement 1") != 1 {
		t.Errorf("%d agreements wait, the lead reads %q", len(store.agreements), store.told[50])
	}
	if shown, err := domain.ReadKeptGesture(store.agreements[0].Request); err != nil || !slices.Equal(shown.Targets, []string{"reviewer@host#cd34"}) {
		t.Errorf("the agreement names %q, %v", shown.Targets, err)
	}
	other := closer
	other.Input = []byte(`{"ThreadID":8}`)
	_ = desk.AskAgreement(t.Context(), removal, other)
	other.Call = domain.KeptCallReopenThread
	_ = desk.AskAgreement(t.Context(), removal, other)
	if len(store.agreements) != 3 {
		t.Errorf("%d agreements wait, want one for each gesture", len(store.agreements))
	}
}

func TestAnUnreadableAgreementHidesNoOther(t *testing.T) {
	desk, store, _ := newDesk(t)
	toOwner := needed(domain.CrewMember{Party: domain.PlanPartyOwner})
	_ = desk.AskAgreement(t.Context(), toOwner, closer)
	other := closer
	other.Input = []byte(`{"ThreadID":8}`)
	_ = desk.AskAgreement(t.Context(), toOwner, other)
	store.agreements[0].Request = "{"
	if waiting, err := desk.ListWaitingAgreements(t.Context(), alice); err != nil || len(waiting) != 1 || waiting[0].ID != 2 {
		t.Errorf("waiting = %+v, %v", waiting, err)
	}
}

func TestTheAgreementsOfARemovedCrewFall(t *testing.T) {
	desk, store, maker := newDesk(t)
	_ = desk.AskAgreement(t.Context(), bySeat(), closer)
	if err := desk.settler.dropPending(t.Context(), 2); err != nil || store.agreements[0].State != domain.CrewAgreementPending {
		t.Fatalf("removing another crew leaves %s, %v", store.agreements[0].State, err)
	}
	if err := desk.settler.dropPending(t.Context(), 1); err != nil {
		t.Fatal(err)
	}
	fallen := store.agreements[0]
	if fallen.State != domain.CrewAgreementNotMade || fallen.Request != "" || len(maker.made) != 0 {
		t.Errorf("fallen = %+v, %d gestures made", fallen, len(maker.made))
	}
	if told := store.told[40]; !strings.Contains(told, "not done. The structure was removed") || strings.Contains(told, "accepted") {
		t.Errorf("the one who asked reads %q", told)
	}
}

func TestTheKeptTextGoesOnceTheAgreementIsSettled(t *testing.T) {
	for name, answer := range map[string]domain.AgreementAnswer{"made": {IsAccepted: true}, "refused": {Reason: "Still in use."}} {
		desk, store, _ := newDesk(t)
		_ = desk.AskAgreement(t.Context(), bySeat(), closer)
		if store.agreements[0].Request == "" {
			t.Fatalf("%s: nothing is kept while it waits", name)
		}
		if _, err := desk.AnswerAgreement(t.Context(), lead, 1, answer); err != nil || store.agreements[0].Request != "" {
			t.Errorf("%s: %q stays, %v", name, store.agreements[0].Request, err)
		}
	}
}

func TestTheTextsOfAThreadAreShownOnlyToWhoReadsIt(t *testing.T) {
	changes := []domain.KeptGesture{
		{Call: domain.KeptCallRenameThread, Subject: "Kept title", NewName: "Autumn plan"},
		{Call: domain.KeptCallSetThreadGoal, Subject: "Kept title", NewGoal: "Ship in autumn"},
	}
	for name, isReadable := range map[string]bool{"reads it": true, "does not": false} {
		for _, change := range changes {
			t.Run(name+" "+string(change.Call), func(t *testing.T) {
				desk, store, maker := newDesk(t)
				desk.SetGestures(maker, maker, openThreads{isReadable: isReadable})
				rename := bySeat()
				rename.Gesture = domain.StructureGestureRenameThread
				change.Asker, change.Input = asker, []byte(`{}`)
				_ = desk.AskAgreement(t.Context(), rename, change)
				waiting, err := desk.ListWaitingAgreements(t.Context(), lead)
				if err != nil || len(waiting) != 1 {
					t.Fatalf("waiting = %+v, %v", waiting, err)
				}
				shown := waiting[0].Shown()
				want := [3]string{}
				if isReadable {
					want = [3]string{"Launch plan", change.NewName, change.NewGoal}
				}
				if got := [3]string{shown.ThreadSubject, shown.NewSubject, shown.NewGoal}; got != want {
					t.Errorf("title, new name and new goal = %q, want %q", got, want)
				}
				for where, text := range map[string]string{"signal": store.told[50], "act": shown.Act} {
					if strings.Contains(text, change.NewName+change.NewGoal) != isReadable || strings.Contains(text, change.Subject) {
						t.Errorf("the %s says %q", where, text)
					}
				}
			})
		}
	}
}

func TestAnAgentOfAnotherAccountIsShownByItsPublicName(t *testing.T) {
	desk, store, _ := newDesk(t)
	removal := bySeat()
	removal.Gesture = domain.StructureGestureLeaveThread
	removal.Targets = []domain.AgreementTarget{
		{Asked: domain.RecordedActor{Agent: 80}, Address: "reviewer@host#ab12"},
		{Asked: domain.RecordedActor{Agent: 81, Session: 810}, IsForeign: true},
		{Asked: domain.RecordedActor{Agent: 82}, IsForeign: true},
	}
	_ = desk.AskAgreement(t.Context(), removal, domain.KeptGesture{Asker: asker, Call: domain.KeptCallRemoveParticipant, Input: []byte(`{}`)})
	waiting, err := desk.ListWaitingAgreements(t.Context(), lead)
	if err != nil || len(waiting) != 1 {
		t.Fatalf("waiting = %+v, %v", waiting, err)
	}
	want := []string{"reviewer@host#ab12", "Shop · Claude Code", "external agent"}
	if got := waiting[0].Shown().Targets; !slices.Equal(got, want) {
		t.Errorf("targets = %q, want %q", got, want)
	}
	if line := "remove " + strings.Join(want, ", ") + " from thread 7"; !strings.Contains(store.told[50], line) {
		t.Errorf("the signal says %q, want %q", store.told[50], line)
	}
}

func TestTheTitleOfAThreadNotYetOpenIsTheOneAsked(t *testing.T) {
	desk, _, _ := newDesk(t)
	opening := bySeat()
	opening.Gesture, opening.Thread = domain.StructureGestureOpenThread, 0
	_ = desk.AskAgreement(t.Context(), opening, domain.KeptGesture{Asker: asker, Call: domain.KeptCallCreateThread, Subject: "Kept title", Input: []byte(`{}`)})
	if waiting, err := desk.ListWaitingAgreements(t.Context(), lead); err != nil || len(waiting) != 1 || waiting[0].Shown().ThreadSubject != "Kept title" {
		t.Errorf("waiting = %+v, %v", waiting, err)
	}
}

func askTwoCrews(t *testing.T) (*AgreementDesk, *agreementStore, *gestureMaker) {
	t.Helper()
	desk, store, maker := newDesk(t)
	other := bySeat()
	other.CrewID = 2
	store.crews = append(store.crews, domain.CrewAtWork{Crew: domain.Crew{ID: 2, StructureID: 1}})
	maker.next = func(kept domain.KeptGesture) error {
		if slices.ContainsFunc(kept.Given, func(given domain.GivenAgreement) bool { return given.CrewID == other.CrewID }) {
			return nil
		}
		return desk.AskAgreement(context.Background(), other, kept)
	}
	_ = desk.AskAgreement(context.Background(), bySeat(), closer)
	first, err := desk.AnswerAgreement(context.Background(), lead, 1, domain.AgreementAnswer{IsAccepted: true})
	if err != nil || first.State != domain.CrewAgreementAccepted || len(maker.made) != 0 || len(store.agreements) != 2 || store.agreements[1].Follows != 1 {
		t.Fatalf("after the first yes: %+v, %v, %d made, %d agreements", first, err, len(maker.made), len(store.agreements))
	}
	if !strings.Contains(store.told[40], "agreed by one crew. Odea now asks the other crew") {
		t.Errorf("the one who asked reads %q", store.told[40])
	}
	return desk, store, maker
}

func TestAGestureOfTwoCrewsIsMadeOnceBothAgree(t *testing.T) {
	desk, store, maker := askTwoCrews(t)
	var refusal *domain.Refusal
	if err := desk.AskAgreement(context.Background(), bySeat(), closer); !errors.As(err, &refusal) || !strings.Contains(refusal.Why, "given by one crew") || len(store.agreements) != 2 {
		t.Errorf("asking again gives %v and %d agreements", err, len(store.agreements))
	}
	if _, err := desk.AnswerAgreement(context.Background(), alice, 2, domain.AgreementAnswer{IsAccepted: true}); err != nil {
		t.Fatalf("the second yes: %v", err)
	}
	given := []domain.GivenAgreement{
		{CrewID: 1, By: domain.CrewMember{Party: domain.PlanPartySeat, Seat: "lead"}}, {CrewID: 2, By: domain.CrewMember{Party: domain.PlanPartyOwner}},
	}
	if len(maker.made) != 1 || !slices.Equal(maker.made[0].Given, given) {
		t.Errorf("made = %+v", maker.made)
	}
	for _, agreement := range store.agreements {
		if agreement.State != domain.CrewAgreementMade {
			t.Errorf("agreement %d is %s", agreement.ID, agreement.State)
		}
	}
}

func TestANoOfTheSecondCrewStopsTheGesture(t *testing.T) {
	desk, store, maker := askTwoCrews(t)
	if _, err := desk.AnswerAgreement(context.Background(), lead, 2, domain.AgreementAnswer{Reason: "Not this week."}); err != nil {
		t.Fatalf("the no: %v", err)
	}
	if len(maker.made) != 0 || store.agreements[0].State != domain.CrewAgreementNotMade || store.agreements[1].State != domain.CrewAgreementRefused {
		t.Errorf("made = %d, agreements = %s then %s", len(maker.made), store.agreements[0].State, store.agreements[1].State)
	}
	if !strings.Contains(store.told[41], "refused. Not this week.") || !strings.Contains(store.told[50], "Another crew refused: Not this week.") {
		t.Errorf("the relay of the one who asked reads %q, the first crew reads %q", store.told[41], store.told[50])
	}
}
