package handoff

import (
	"context"
	"errors"
	"testing"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

type unreadLevels struct{ seatRule }

func (unreadLevels) ReadLevelBounds(context.Context, domain.AskedGesture) (domain.SeatLevels, error) {
	return domain.SeatLevels{}, domain.Unavailable(errors.New("the plan is unread"))
}

func waitingActor(sess domain.SessionDetail) domain.Actor {
	return domain.Actor{Kind: domain.ActorSession, UserID: 1, AgentID: sess.AgentID, SessionID: sess.ID, MachineID: sess.MachineID, MachineName: sess.MachineName}
}

func TestASuspendedSubscriptionOutsideTheLevelsWaitsOnEveryPath(t *testing.T) {
	paths := map[string]func(*testing.T, *Service, *levelWaitRepo, domain.SessionDetail){
		"deposit": func(t *testing.T, svc *Service, repo *levelWaitRepo, sess domain.SessionDetail) {
			waitingHandoff(svc, repo, false)
			handoff, _, err := svc.DepositHandoffNote(context.Background(), waitingActor(sess), sess.ID, "the note")
			if err != nil || !handoff.WaitsForLevels {
				t.Errorf("deposit: %+v, %v", handoff, err)
			}
		},
		"queue": func(t *testing.T, svc *Service, repo *levelWaitRepo, sess domain.SessionDetail) {
			waitingHandoff(svc, repo, true)
			entry := domain.AutoHandoffQueueEntry{SessionID: sess.ID, OwnerUserID: 1}
			launchedID, advance, err := svc.processQueuedAutoHandoffEntry(context.Background(), 1, domain.UserAutoSuccessorConfig{}, nil, nil, entry, svc.clock.Now())
			if err != nil || !advance || launchedID != 0 || len(repo.signals) != 1 {
				t.Errorf("queue: launched %d, advance %v, signals %d, %v", launchedID, advance, len(repo.signals), err)
			}
		},
		"rescue": func(t *testing.T, svc *Service, repo *levelWaitRepo, _ domain.SessionDetail) {
			handoff := waitingHandoff(svc, repo, false)
			if _, err := svc.RescueExpiredHandoff(context.Background(), handoff.ID); !errors.Is(err, domain.ErrOutsideLevels) {
				t.Errorf("rescue: %v", err)
			}
		},
		"request": func(t *testing.T, svc *Service, _ *levelWaitRepo, sess domain.SessionDetail) {
			handoff, err := svc.RequestHandoff(context.Background(), waitingActor(sess), sess.ID, RequestHandoffInput{Reason: "relay"})
			if err != nil || handoff.State != domain.HandoffStateNote {
				t.Errorf("request: %+v, %v", handoff, err)
			}
		},
	}
	for name, path := range paths {
		svc, repo, sess := levelWaitService(t, levelsOutOfReach["above the maximum"])
		repo.toolAccounts[0].Suspended = true
		path(t, svc, repo, sess)
		assertWaits(t, name, repo)
	}
}

func TestAChoiceSetAsideOutsideTheLevelsIsNotKept(t *testing.T) {
	svc, repo, sess := levelWaitService(t, levelsOutOfReach["above the maximum"])
	repo.toolAccounts[0].Suspended = true
	account := repo.toolAccounts[0].ID
	prep := preparedHandoff{Tool: "gemini", Model: repo.model, LaunchChoice: domain.ChoiceOdea, TargetAccountID: &account}
	_, err := svc.rearbitrateSetAsideChoice(context.Background(), sess, domain.Handoff{Reason: "relay"}, &prep, handoffParameters{ToolAccountID: account}, "")
	if !errors.Is(err, domain.ErrOutsideLevels) {
		t.Fatalf("%v, want the handoff to wait", err)
	}
}

func TestAStoredSetupOutsideTheLevelsIsNotTakenBack(t *testing.T) {
	stored := handoffParameters{Tool: "gemini", Model: "gemini-4-hydrogen-medium"}
	owner := domain.Handoff{Reason: "relay", RequesterKind: domain.RequesterKindHuman}
	named := stored
	named.RequesterNamed = true
	for name, levels := range levelsOutOfReach {
		svc, repo, sess := levelWaitService(t, levels)
		spent := 100.0
		repo.quotas[0].Utilization = &spent
		if _, err := svc.prepareHandoffDepositLaunch(context.Background(), waitingActor(sess), sess, domain.Handoff{Reason: "relay"}, stored); !errors.Is(err, domain.ErrOutsideLevels) {
			t.Errorf("%s, deposit: %v", name, err)
		}
		if _, err := svc.rescueHandoffSetup(context.Background(), sess, domain.Handoff{Reason: "relay"}, stored); !errors.Is(err, domain.ErrOutsideLevels) {
			t.Errorf("%s, rescue: %v", name, err)
		}
		prep, err := svc.rescueHandoffSetup(context.Background(), sess, owner, named)
		if err != nil || prep.Model != named.Model {
			t.Errorf("%s, named by the owner: model %q, %v", name, prep.Model, err)
		}
	}
}

func waitingRequest(t *testing.T, svc *Service, repo *levelWaitRepo, sess domain.SessionDetail) (domain.Handoff, handoffParameters) {
	t.Helper()
	if _, err := svc.RequestHandoff(context.Background(), waitingActor(sess), sess.ID, RequestHandoffInput{Reason: "relay"}); err != nil {
		t.Fatal(err)
	}
	handoff := repo.handoffs[sess.ID]
	stored := readHandoffParameters(handoff.Parameters)
	if stored.Tool != "" || stored.Model != "" || stored.Level != "" || stored.ToolAccountID != 0 {
		t.Fatalf("the wait keeps what was found: %+v", stored)
	}
	return handoff, stored
}

func TestAfterAWaitTheLevelOfTheSessionIsKept(t *testing.T) {
	expert := domain.SeatLevels{Lowest: domain.CognitiveLevelExpert, Highest: domain.CognitiveLevelExpert}
	svc, repo, sess := levelWaitService(t, expert)
	repo.spawn = launchedAs(t, map[string]any{"tool": "gemini", "model": repo.model, "level": "expert"})
	handoff, stored := waitingRequest(t, svc, repo, sess)
	repo.installations[0].Capabilities = []byte(`{"state":"confirmed"}`)
	svc.gestures = seatRule{domain.SeatLevels{Lowest: domain.CognitiveLevelAdvanced, Highest: domain.CognitiveLevelExpert}}
	deposited, err := svc.prepareHandoffDepositLaunch(context.Background(), waitingActor(sess), sess, handoff, stored)
	if err != nil || domain.ModelRank("gemini", deposited.Model) != domain.ExpertRank {
		t.Errorf("deposit: model %q, %v, want expert", deposited.Model, err)
	}
	rescued, err := svc.rescueHandoffSetup(context.Background(), sess, handoff, stored)
	if err != nil || domain.ModelRank("gemini", rescued.Model) != domain.ExpertRank {
		t.Errorf("rescue: model %q, %v, want expert", rescued.Model, err)
	}
}

func TestAWaitEndsOnAnotherTool(t *testing.T) {
	svc, repo, sess := levelWaitService(t, levelsOutOfReach["above the maximum"])
	handoff, stored := waitingRequest(t, svc, repo, sess)
	other := repo.installations[0]
	account := repo.toolAccounts[0]
	quota := repo.quotas[0]
	other.ID, other.Tool, account.ID, account.Provider, account.Label = 2, "claude-code", 21, "anthropic", "Anthropic"
	quota.ToolAccountID, quota.Scope = account.ID, ""
	other.ToolAccountID, other.Capabilities = &account.ID, []byte(`{"state":"confirmed","models":["claude-haiku-5-5"]}`)
	repo.installations, repo.toolAccounts, repo.quotas = append(repo.installations, other), append(repo.toolAccounts, account), append(repo.quotas, quota)
	prep, err := svc.prepareHandoffDepositLaunch(context.Background(), waitingActor(sess), sess, handoff, stored)
	if err != nil || prep.Tool != "claude-code" {
		t.Fatalf("tool %q, model %q, %v", prep.Tool, prep.Model, err)
	}
}

func TestASessionAtMaxLeavesAtMax(t *testing.T) {
	for _, asked := range []string{"basic", "expert"} {
		svc, sess := boundedHandoffService(t, `{"state":"confirmed"}`, "max")
		repo := svc.stores.HandoffInventory.(*levelChainRepo)
		repo.installations[0].Tool, repo.installations[0].Capabilities = "claude-code", []byte(`{"state":"confirmed","models":["claude-fable-5-2"]}`)
		repo.toolAccounts[0].Provider, repo.quotas[0].Scope = "anthropic", ""
		repo.model = "claude-fable-5-2"
		repo.spawn = launchedAs(t, map[string]any{"tool": "claude-code", "model": repo.model, "level": "max"})
		sess.Adapter, sess.AgentType = "claude-code", "claude-code"
		svc.gestures = seatRule{domain.SeatLevels{Highest: domain.CognitiveLevelMax}}
		prep, err := svc.prepareHandoffLaunch(context.Background(), sess, RequestHandoffInput{Reason: "relay", Level: asked})
		if err != nil || prep.Model != repo.model || prep.LevelFallback == nil || prep.LevelFallback.Obtained != "max" {
			t.Errorf("%s: model %q, fallback %+v, %v", asked, prep.Model, prep.LevelFallback, err)
		}
	}
}

func TestAHandoffWaitsWhenTheLevelsAreUnread(t *testing.T) {
	svc, repo, sess := levelWaitService(t, domain.SeatLevels{})
	svc.gestures = unreadLevels{}
	waitingHandoff(svc, repo, false)
	handoff, action, err := svc.DepositHandoffNote(context.Background(), waitingActor(sess), sess.ID, "the note")
	if err != nil || action.ID != 0 || !handoff.WaitsForLevels {
		t.Fatalf("%+v, action %d, %v", handoff, action.ID, err)
	}
	assertWaits(t, "unread", repo)
}

func TestALevelOrAModelNamedByTheOwnerStaysOutsideTheLevels(t *testing.T) {
	const model = "gemini-4-hydrogen-medium"
	for name, asked := range map[string]RequestHandoffInput{
		"level": {Reason: "relay", Level: "standard"},
		"model": {Reason: "relay", Model: model},
	} {
		for _, isOwner := range []bool{true, false} {
			svc, repo, sess := levelWaitService(t, levelsOutOfReach["above the maximum"])
			actor := waitingActor(sess)
			if isOwner {
				actor = domain.Actor{Kind: domain.ActorOperator, UserID: 1}
			}
			if _, err := svc.RequestHandoff(context.Background(), actor, sess.ID, asked); err != nil {
				t.Fatalf("%s, owner %v: %v", name, isOwner, err)
			}
			handoff := repo.handoffs[sess.ID]
			stored := readHandoffParameters(handoff.Parameters)
			if isOwner {
				handoff.RequesterKind = domain.RequesterKindHuman
			}
			deposited, err := svc.prepareHandoffDepositLaunch(context.Background(), waitingActor(sess), sess, handoff, stored)
			if isOwner && (err != nil || deposited.Model != model) {
				t.Errorf("%s by the owner: model %q, %v", name, deposited.Model, err)
			}
			if !isOwner && !errors.Is(err, domain.ErrOutsideLevels) {
				t.Errorf("%s by an agent: model %q, %v, want a wait", name, deposited.Model, err)
			}
			rescued, err := svc.rescueHandoffSetup(context.Background(), sess, handoff, stored)
			if isOwner != (err == nil) {
				t.Errorf("%s, owner %v, rescue: model %q, %v", name, isOwner, rescued.Model, err)
			}
		}
	}
}

func maxWaitService(t *testing.T) (*Service, *levelWaitRepo, domain.SessionDetail) {
	t.Helper()
	svc, repo, sess := levelWaitService(t, domain.SeatLevels{Lowest: domain.CognitiveLevelExpert, Highest: domain.CognitiveLevelMax})
	repo.installations[0].Tool, repo.installations[0].Capabilities = "claude-code", []byte(`{"state":"confirmed","models":["claude-sonnet-5-6"]}`)
	repo.toolAccounts[0].Provider, repo.quotas[0].Scope = "anthropic", ""
	repo.model = "claude-sonnet-5-6"
	repo.spawn = launchedAs(t, map[string]any{"tool": "claude-code", "model": repo.model, "level": "advanced"})
	sess.Adapter, sess.AgentType = "claude-code", "claude-code"
	svc.sessions.(*lot1aSessionRepo).sessions[sess.ID] = sess
	return svc, repo, sess
}

func TestMaxLevelApprovalOnAHandoffRequest(t *testing.T) {
	for name, asked := range map[string]RequestHandoffInput{
		"level": {Reason: "relay", Level: "max"},
		"model": {Reason: "relay", Model: "claude-fable-5-2"},
	} {
		svc, repo, sess := maxWaitService(t)
		if _, err := svc.RequestHandoff(context.Background(), waitingActor(sess), sess.ID, asked); err == nil || len(repo.handoffs) != 0 {
			t.Errorf("%s: asked without approval, %d handoffs, %v", name, len(repo.handoffs), err)
		}
	}
}

func TestMaxLevelApprovalWhenAHandoffStarts(t *testing.T) {
	const kept, top = "claude-sonnet-5-6", "claude-fable-5-2"
	paths := map[string]func(*Service, *levelWaitRepo, domain.SessionDetail, domain.Handoff, handoffParameters) (preparedHandoff, error){
		"deposit": func(svc *Service, _ *levelWaitRepo, sess domain.SessionDetail, asked domain.Handoff, params handoffParameters) (preparedHandoff, error) {
			return svc.prepareHandoffDepositLaunch(context.Background(), waitingActor(sess), sess, asked, params)
		},
		"rescue": func(svc *Service, _ *levelWaitRepo, sess domain.SessionDetail, asked domain.Handoff, params handoffParameters) (preparedHandoff, error) {
			return svc.rescueHandoffSetup(context.Background(), sess, asked, params)
		},
		"wake": func(svc *Service, _ *levelWaitRepo, sess domain.SessionDetail, asked domain.Handoff, params handoffParameters) (preparedHandoff, error) {
			return svc.wakeSetup(context.Background(), sess, asked, params)
		},
		"chosen again": func(svc *Service, repo *levelWaitRepo, sess domain.SessionDetail, asked domain.Handoff, params handoffParameters) (preparedHandoff, error) {
			repo.installations[0].Capabilities = []byte(`{"state":"confirmed","models":["claude-fable-5-2"]}`)
			spare := repo.toolAccounts[0]
			spare.ID, spare.Suspended = spare.ID+1, true
			repo.toolAccounts = append(repo.toolAccounts, spare)
			params.Choice, params.ToolAccountID = domain.ChoiceOdea, spare.ID
			params.Level = "max"
			return svc.prepareHandoffDepositLaunch(context.Background(), waitingActor(sess), sess, asked, params)
		},
	}
	for name, path := range paths {
		for _, kind := range []apiv3.RequesterKind{domain.RequesterKindAgent, domain.RequesterKindOperator, domain.RequesterKindHuman} {
			for _, approver := range []int64{0, 9} {
				svc, repo, sess := maxWaitService(t)
				svc.gestures = seatRule{}
				repo.installations[0].Capabilities = []byte(`{"state":"confirmed"}`)
				params := handoffParameters{Tool: "claude-code", Model: top, Level: "max", ToolNamed: true, RequesterNamed: true, ApprovedBy: approver}
				want := kept
				if approver > 0 || kind == domain.RequesterKindHuman {
					want = top
				}
				prep, err := path(svc, repo, sess, domain.Handoff{Reason: "relay", RequesterKind: kind}, params)
				if err != nil || prep.Model != want {
					t.Errorf("%s, %s, approved by %d: model %q, %v, want %q", name, kind, approver, prep.Model, err, want)
				}
			}
		}
	}
}

func TestAnOwnerChoiceIsKeptWhenArbitratedAgain(t *testing.T) {
	svc, repo, sess := levelWaitService(t, levelsOutOfReach["above the maximum"])
	account := repo.toolAccounts[0].ID
	repo.toolAccounts[0].Suspended = true
	prep := preparedHandoff{Tool: "gemini", Model: repo.model, LaunchChoice: domain.ChoiceOdea, TargetAccountID: &account}
	owner := domain.Handoff{Reason: "relay", RequesterKind: domain.RequesterKindHuman}
	_, err := svc.rearbitrateSetAsideChoice(context.Background(), sess, owner, &prep, handoffParameters{ToolAccountID: account, RequesterNamed: true}, "standard")
	if errors.Is(err, domain.ErrOutsideLevels) {
		t.Fatalf("the level the owner named waits: %v", err)
	}
}

func TestAnInvalidRequestIsNotTurnedIntoAWait(t *testing.T) {
	waiting := handoffWait{bounded: boundedSetup{isUnread: true}}
	invalid := domain.InvalidInput(apiv3.CodeInvalidField, "No such tool.", "Name a tool of this machine.")
	if _, err := waiting.insteadOf(invalid); errors.Is(err, domain.ErrOutsideLevels) {
		t.Fatalf("%v", err)
	}
}
