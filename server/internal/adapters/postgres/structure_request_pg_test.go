package postgres_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"odea/server/internal/adapters/postgres"
	structuresapp "odea/server/internal/app/structures"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

func (bench *structureBench) requestDraft(brief string) structuresapp.Draft {
	plan := supportPlan(brief)
	plan.Threads[0].Documents = nil
	return structuresapp.Draft{Name: "Support", Purpose: "Answers customers", Plan: plan, Reason: "Customers ask for it"}
}

func (bench *structureBench) plainRows(query string, args ...any) int64 {
	bench.t.Helper()
	return bench.id(`SELECT count(*) FROM (`+query+`) stored`, args...)
}

func TestARequestAboutAStructureIsAnsweredPG(t *testing.T) {
	ctx, bench := newStructureBench(t, pgRing(t, "v1", "a1", ""))
	service, owner := bench.service(), domain.Actor{Kind: domain.ActorOperator, UserID: bench.user}
	session := bench.declare("aaaaa")
	agent := domain.Actor{Kind: domain.ActorSession, UserID: bench.user, SessionID: session}
	made, err := service.Create(ctx, owner, bench.requestDraft("Greet"), domain.StructureLayout{})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	structure := made.Record.ID

	asked, err := service.Install(ctx, agent, structuresapp.CrewSetup{StructureID: structure, Version: 1, Name: "Shop", Mode: domain.CrewObserves, Reason: "A shop opens"})
	if err != nil || asked.Request == nil || len(asked.Crews) != 0 {
		t.Fatalf("ask to install = %+v, %v", asked.Request, err)
	}
	if plain := bench.plainRows(`SELECT 1 FROM structure_changes WHERE crew_name = 'Shop' OR reason = 'A shop opens' OR content_key_id IS NULL`); plain != 0 {
		t.Error("the request is stored in clear text")
	}
	cards, err := service.PendingRequests(ctx, bench.user)
	if err != nil || len(cards) != 1 || cards[0].Request.Reason != "A shop opens" || cards[0].Request.Setup.Name != "Shop" || cards[0].Request.Author.SessionCode != "aaaaa" || cards[0].Request.AuthorIsGone {
		t.Fatalf("cards = %+v, %v", cards, err)
	}
	if others, err := service.PendingRequests(ctx, bench.stranger); err != nil || len(others) != 0 {
		t.Errorf("another user reads %+v, %v", others, err)
	}
	if _, err := service.Accept(ctx, owner, asked.Request.ID, structuresapp.Decision{Reason: "Good idea"}); err != nil {
		t.Fatalf("accept: %v", err)
	}
	bench.told(session, 1)

	next, err := service.Save(ctx, agent, structure, 1, bench.requestDraft("Greet twice"), false)
	if err != nil || next.Request == nil || next.Crews[0].Version != 1 || next.Record.FollowedVersion() != 1 {
		t.Fatalf("ask to change the draft = %+v, %v", next, err)
	}
	if err := service.Refuse(ctx, owner, next.Request.ID, "Once is enough"); err != nil {
		t.Fatalf("refuse: %v", err)
	}
	if kept, err := service.Read(ctx, owner, structure); err != nil || kept.Record.LastVersion != 2 || kept.Record.FollowedVersion() != 1 || kept.Crews[0].Version != 1 ||
		kept.VersionRequest == nil || kept.VersionRequest.ID != next.Request.ID || kept.VersionRequest.State != domain.StructureChangeRefused || kept.VersionRequest.Answer.Reason != "Once is enough" {
		t.Errorf("after a refusal = %+v, %+v, %v", kept.Record, kept.VersionRequest, err)
	}
	if first, err := service.ReadVersion(ctx, owner, structure, 1); err != nil || first.VersionRequest != nil {
		t.Errorf("the version nobody asked about = %+v, %v", first.VersionRequest, err)
	}

	changes, err := service.Changes(ctx, owner, structure)
	if err != nil || len(changes) != 2 || changes[0].State != domain.StructureChangeRefused || changes[0].Answer.Reason != "Once is enough" || changes[0].BaseVersion != 1 ||
		changes[1].State != domain.StructureChangeApplied || changes[1].Answer.Reason != "Good idea" || len(changes[1].Crews) != 1 || changes[1].Crews[0].CrewName != "Shop" {
		t.Errorf("history = %+v, %v", changes, err)
	}
	if plain := bench.plainRows(`SELECT 1 FROM structure_change_answers WHERE reason IN ('Once is enough', 'Good idea') OR content_key_id IS NULL`); plain != 0 {
		t.Error("an answer is stored in clear text")
	}

	entries, err := postgres.NewUIRepo(bench.pool).WithContentEncryption(domain.ContentEncryptionOn, bench.ring).ListForYouHistoryEntries(ctx, bench.user, 50, bench.now)
	if err != nil {
		t.Fatalf("for you history: %v", err)
	}
	outcomes := map[domain.CrewChangeGesture]string{}
	for _, entry := range entries {
		if entry.Kind == apiv3.ForYouHistoryKindStructureRequest {
			outcomes[entry.Gesture] = strings.Join([]string{string(entry.Outcome), entry.Title, entry.Summary, entry.Detail}, "|")
			if entry.StructureID == nil || *entry.StructureID != structure || !entry.DecidedByMe {
				t.Errorf("entry = %+v", entry)
			}
		}
	}
	if len(outcomes) != 2 || outcomes[domain.CrewChangeInstall] != "approved|Support|A shop opens|Good idea" ||
		outcomes[domain.CrewChangeEditDraft] != "denied|Support|Customers ask for it|Once is enough" {
		t.Errorf("for you history = %v", outcomes)
	}
}

func TestARequestWaitsForItsAuthorOnlyWhileTheyAreTherePG(t *testing.T) {
	ctx, bench := newStructureBench(t, pgRing(t, "v1", "a1", ""))
	service, owner := bench.service(), domain.Actor{Kind: domain.ActorOperator, UserID: bench.user}
	first, second := bench.declare("aaaaa"), bench.declare("bbbbb")
	made, err := service.Create(ctx, owner, bench.requestDraft("Greet"), domain.StructureLayout{})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	validate := func(session int64) (structuresapp.StructureView, error) {
		return service.Validate(ctx, domain.Actor{Kind: domain.ActorSession, UserID: bench.user, SessionID: session}, made.Record.ID, 1, 0, structuresapp.Decision{Reason: "It held a week"})
	}
	asked, err := validate(first)
	if err != nil || asked.Request == nil || !asked.Record.IsHeldBack {
		t.Fatalf("ask = %+v, %v", asked.Request, err)
	}
	var refusal *domain.Refusal
	if _, err := validate(second); !errors.As(err, &refusal) || refusal.Code != apiv3.CodeStructureRequestPending {
		t.Errorf("another agent asks: %v", err)
	}
	bench.close(first, apiv3.SessionEndSessionLeft)
	again, err := validate(second)
	if err != nil || again.Request == nil {
		t.Fatalf("after its author is gone = %+v, %v", again.Request, err)
	}
	if left, err := bench.crews.ListPendingStructureChanges(ctx, bench.user, nil, nil); err != nil || len(left) != 1 || left[0].ID != again.Request.ID {
		t.Errorf("waiting = %+v, %v", left, err)
	}
	if err := service.Close(context.WithoutCancel(ctx), owner, again.Request.ID); err != nil {
		t.Errorf("close: %v", err)
	}
	if _, err := service.Validate(ctx, owner, made.Record.ID, 1, 0, structuresapp.Decision{}); err != nil {
		t.Errorf("the owner validates after closing: %v", err)
	}
}

func TestAnAgentAsksToSwitchTheModeOfACrewPG(t *testing.T) {
	ctx, bench := newStructureBench(t, pgRing(t, "v1", "a1", ""))
	service, owner := bench.service(), domain.Actor{Kind: domain.ActorOperator, UserID: bench.user}
	agent := domain.Actor{Kind: domain.ActorSession, UserID: bench.user, SessionID: bench.declare("aaaaa")}
	made, err := service.Create(ctx, agent, bench.requestDraft("Greet"), domain.StructureLayout{})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	installed, err := service.Install(ctx, agent, structuresapp.CrewSetup{StructureID: made.Record.ID, Version: 1, Name: "Shop", Mode: domain.CrewObserves})
	if err != nil || len(installed.Crews) != 1 {
		t.Fatalf("install = %+v, %v", installed.Crews, err)
	}
	asked, err := service.SwitchMode(ctx, agent, installed.Crews[0].ID, domain.CrewBlocks, "It held a week")
	if err != nil || asked.Request == nil || asked.Crews[0].Mode != domain.CrewObserves {
		t.Fatalf("asked = %+v, %v", asked.Request, err)
	}
	cards, err := service.PendingRequests(ctx, bench.user)
	if err != nil || len(cards) != 1 || cards[0].ModeBefore != domain.CrewObserves || cards[0].ModeAfter != domain.CrewBlocks {
		t.Fatalf("cards = %+v, %v", cards, err)
	}
	if _, err := service.Accept(ctx, owner, asked.Request.ID, structuresapp.Decision{}); err != nil {
		t.Fatalf("accept: %v", err)
	}
	switched, err := service.Read(ctx, owner, made.Record.ID)
	if err != nil || switched.Crews[0].Mode != domain.CrewBlocks || switched.Crews[0].Version != 1 {
		t.Errorf("switched = %+v, %v", switched.Crews, err)
	}
}

func TestFirstValidationStoresNullBaseVersionAndAcceptsPG(t *testing.T) {
	ctx, bench := newStructureBench(t, pgRing(t, "v1", "a1", ""))
	service, owner := bench.service(), domain.Actor{Kind: domain.ActorOperator, UserID: bench.user}
	agent := domain.Actor{Kind: domain.ActorSession, UserID: bench.user, SessionID: bench.declare("aaaaa")}
	made, err := service.Create(ctx, agent, bench.requestDraft("Greet"), domain.StructureLayout{})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	structure := made.Record.ID

	firstAsk, err := service.Validate(ctx, agent, structure, 1, 0, structuresapp.Decision{Reason: "Ready to validate"})
	if err != nil || firstAsk.Request == nil || firstAsk.Request.BaseVersion != 0 {
		t.Fatalf("first validate = %+v, %v", firstAsk.Request, err)
	}
	if nullCount := bench.plainRows(`SELECT 1 FROM structure_changes WHERE id = $1 AND base_version_number IS NULL`, firstAsk.Request.ID); nullCount != 1 {
		t.Fatalf("expected NULL base_version_number for first validation change %d", firstAsk.Request.ID)
	}
	cards, err := service.PendingRequests(ctx, bench.user)
	if err != nil || len(cards) != 1 || cards[0].Before != nil || cards[0].After == nil || cards[0].After.Number != 1 ||
		cards[0].SessionsBefore != (domain.PlanCount{}) || cards[0].SessionsAfter == (domain.PlanCount{}) || len(cards[0].Comparison.Changes) == 0 {
		t.Fatalf("first validation cards = %+v, %v", cards, err)
	}
	if _, err := service.Accept(ctx, owner, firstAsk.Request.ID, structuresapp.Decision{}); err != nil {
		t.Fatalf("accept first validation: %v", err)
	}
	validated, err := service.Read(ctx, owner, structure)
	if err != nil || validated.Record.LastValidated != 1 {
		t.Fatalf("after first accept = %+v, %v", validated.Record, err)
	}

	if _, err := service.Save(ctx, owner, structure, 1, bench.requestDraft("Greet twice"), false); err != nil {
		t.Fatalf("save v2: %v", err)
	}
	secondAsk, err := service.Validate(ctx, agent, structure, 2, 1, structuresapp.Decision{Reason: "Updated brief"})
	if err != nil || secondAsk.Request == nil || secondAsk.Request.BaseVersion != 1 {
		t.Fatalf("second validate = %+v, %v", secondAsk.Request, err)
	}
	nextCards, err := service.PendingRequests(ctx, bench.user)
	if err != nil || len(nextCards) != 1 || nextCards[0].Before == nil || nextCards[0].Before.Number != 1 ||
		nextCards[0].After == nil || nextCards[0].After.Number != 2 {
		t.Fatalf("second validation cards = %+v, %v", nextCards, err)
	}
	if _, err := service.Accept(ctx, owner, secondAsk.Request.ID, structuresapp.Decision{}); err != nil {
		t.Fatalf("accept second validation: %v", err)
	}
	updated, err := service.Read(ctx, owner, structure)
	if err != nil || updated.Record.LastValidated != 2 {
		t.Fatalf("after second accept = %+v, %v", updated.Record, err)
	}
}
