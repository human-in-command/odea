package launch

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"odea/server/internal/domain"
)

type NewThreadSpec struct {
	Subject      string
	Goal         string
	Participants []string
	Access       string
	TeamID       *int64
}

type LaunchSessionInput struct {
	ThreadID       int64
	OriginThreadID int64
	NewThread      *NewThreadSpec
	Machine        string
	Tool           string
	Model          string
	Level          string
	Role           string
	Brief          string
	Repo           string
	CWD            string
	// Starter asks the connector to work in its starter folder (a newcomer's first
	// thread, no project): exclusive with Repo and CWD, decided by domain.CheckStarterLaunch.
	Starter        bool
	Reasoning      string
	Isolation      string
	PromptCacheTTL string
	Confirm        bool
	// ConfirmExhausted approves an explicit launch (tool or model named) on a
	// subscription exhausted or paused for quota, refused with 409
	// account_exhausted otherwise (#912). Separate from Confirm, which approves
	// a long brief: confirming one never confirms the other.
	ConfirmExhausted bool
	// ConfirmRunning approves a launch while a chain of this requester is still
	// alive for the same thread and role, refused with 409 launch_chain_running
	// otherwise (#1007 C). Separate from Confirm, which approves a long brief:
	// confirming one never confirms the other.
	ConfirmRunning         bool
	ConfirmUntestedVersion bool
	GuardPausedRole        bool
	Replaces               string
	ConfirmPausedRole      bool
	AvailabilityID         *int64
	ToolAccountID          *int64
	DocIDs                 []int64
	DocReadOnly            bool
	// ApprovedBy is the id of the human message approving a max-tier launch
	// requested by an agent (--approved-by); 0 when none is cited.
	ApprovedBy int64
	// Because is the agent's sentence saying why it imposes a tool, a model or an effort
	// (--because); not verified, shown on the line announcing the session.
	Because string
	// OutputSchema activates ephemeral task worker mode when non-empty (agents only).
	OutputSchema json.RawMessage
	Seat         string
	CrewID       int64
}

type LaunchSessionResult struct {
	Action         domain.Action
	ThreadID       int64
	BriefMessageID *int64
	ChosenTool     string
	ChosenModel    string
	ChosenEffort   string
	Rank           int
	// LevelFallback is set when the requested level could not be served.
	LevelFallback *domain.LevelFallback
	// Warning is what the data marks say of the thread the session joins, "" for nothing.
	Warning      string
	AttachedDocs []domain.AttachedDocSummary
	TaskContract *domain.TaskContract
	Seat         *domain.LaunchedSeat
}

type ActionResultInput struct {
	State string
	// Result is free by nature: each action type and connector version reports its own keys.
	Result map[string]json.RawMessage
	Detail string

	ReasonCode string
}

type OutOfCreditInput struct {
	Provider  string
	Tool      string
	Scope     string
	Window    string
	SessionID *int64
	ResetsAt  *time.Time
	Detail    string
}

type OutOfCreditResult struct {
	Recorded          bool
	Provider          string
	Scope             string
	Window            string
	SessionID         *int64
	AutoSwitchEnabled bool
	FailoverEligible  bool
}

func RequesterKindOf(actor domain.Actor) domain.RequesterKind {
	switch actor.Kind {
	case domain.ActorOperator:
		return domain.RequesterKindHuman
	case domain.ActorSession:
		return domain.RequesterKindAgent
	default:
		return domain.RequesterKindOperator
	}
}

// CheckMaxLevelApproval applies the max-tier guardrail to a launch or a
// handoff whose ranks are given (requested level, final model; 0 when
// absent). It returns the cited approval message id, to record and consume
// with the action, when the guardrail applied and passed; 0 when it did not
// apply. unknownModel names a final model nobody ranks, for the refusal.
func (s *Service) CheckMaxLevelApproval(ctx context.Context, actor domain.Actor, approvedBy int64, unknownModel string, ranks ...int) (int64, error) {
	if !domain.RequiresMaxLevelApproval(actor, ranks...) {
		return 0, nil
	}
	now := s.clock.Now().UTC()
	if approvedBy <= 0 {
		ref := domain.CheckLevelPermission(actor, domain.MaxRank, nil, now)
		if ref != nil && unknownModel != "" {
			ref.Why = fmt.Sprintf("Model %s has no known level, so Odea treats it as 'max', which is reserved for an explicit request from the human.", unknownModel)
			ref.WhatToDo = "Launch again with --approved-by <id of the message where the human asks for it>, ask the human to give this model a level in the level settings, or choose a ranked model."
		}
		return 0, ref
	}
	approval := domain.LaunchApproval{MessageID: approvedBy}
	if actor.AgentID > 0 {
		var sid *int64
		if actor.SessionID > 0 {
			v := actor.SessionID
			sid = &v
		}
		loaded, err := s.stores.LaunchApprovals.GetLaunchApproval(ctx, approvedBy, actor.AgentID, sid)
		if err != nil {
			return 0, err
		}
		approval = loaded
	}
	if ref := domain.CheckLevelPermission(actor, domain.MaxRank, &approval, now); ref != nil {
		return 0, ref
	}
	return approvedBy, nil
}

func (s *Service) checkEffortMaxLevel(ctx context.Context, actor domain.Actor, sess domain.SessionDetail, effort string, approvedBy int64) (int64, error) {
	if !domain.RequiresMaxLevelApproval(actor, domain.MaxRank) {
		return 0, nil
	}
	choices, legacy, err := s.accounts.LevelConfigOf(ctx, sess.OwnerUserID)
	if err != nil {
		return 0, err
	}
	model, current, err := s.handoffs.CurrentSetup(ctx, sess)
	if err != nil {
		return 0, err
	}
	var rank int
	if domain.EffortRisesToMax(domain.InferSessionTool(sess.Adapter, sess.AgentType), model, current, effort, choices, legacy) {
		rank = domain.MaxRank
	}
	spent, err := s.CheckMaxLevelApproval(ctx, actor, approvedBy, "", rank)
	var ref *domain.Refusal
	if errors.As(err, &ref) && ref.Code == domain.CodeHumanApprovalRequired {
		ref.WhatToDo = "Run 'odea effort' again with --approved-by <id of the message where the human asks for max> (newer connector), or choose a lower effort."
	}
	return spent, err
}

// ConsumeMaxLevelApproval spends the approval message inside the transaction
// that records the launch or the handoff: a second use of the same message
// is refused with 409 approval_already_used and rolls the write back.
func (s *Service) ConsumeMaxLevelApproval(ctx context.Context, actor domain.Actor, approvedBy int64, purpose string, actionID, handoffID *int64) error {
	if approvedBy <= 0 {
		return nil
	}
	var agentID, sessionID *int64
	if actor.AgentID > 0 {
		v := actor.AgentID
		agentID = &v
	}
	if actor.SessionID > 0 {
		v := actor.SessionID
		sessionID = &v
	}
	spent, err := s.stores.LaunchApprovals.ConsumeLaunchApproval(ctx, approvedBy, purpose, actionID, handoffID, agentID, sessionID, s.clock.Now().UTC())
	if err != nil {
		return err
	}
	if !spent {
		return domain.ApprovalAlreadyUsed(approvedBy)
	}
	return nil
}

type launchFinalized struct {
	sel            launchSelection
	levelFallback  *domain.LevelFallback
	approvedBy     int64
	warning        string
	resolvedRepo   string
	resolvedCWD    string
	level          domain.CognitiveLevel
	finalModelRank int
	unknownModel   string
	confirmMajor   *domain.Installation
}
