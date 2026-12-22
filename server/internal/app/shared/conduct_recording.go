package shared

import (
	"context"
	"log/slog"
	"strings"
	"time"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
)

const conductRecordTimeout = 2 * time.Second

// PostConductCapture carries the evaluated post-message conduct state for async recording.
type PostConductCapture struct {
	Evaluated            bool
	AgentID              int64
	SessionID            *int64
	OwnerUserID          *int64
	ThreadID             int64
	Kind                 string
	ContentLen           int
	HasOptions           bool
	OpenQuestion         bool
	IsQuestionForHuman   bool
	Run                  int
	GapSec               *int
	PrevChars            *int
	PendingDeliveryTotal int
	WinnerRule           domain.ConductRule
	AlsoTriggered        []domain.ConductRule
	IsLongWithSummary    bool
	IsGoodHumanQuestion  bool
	JournalWaited        bool
	BurstFollowed        bool
}

func conductLogger(l *slog.Logger) *slog.Logger {
	if l != nil {
		return l
	}
	return slog.Default()
}

func detachedConductContext(ctx context.Context) (context.Context, context.CancelFunc) {
	if ctx == nil {
		ctx = context.Background()
	}
	return context.WithTimeout(context.WithoutCancel(ctx), conductRecordTimeout)
}

// OptionalPositiveInt64 returns a heap pointer to v when v > 0, or nil otherwise.
func OptionalPositiveInt64(v int64) *int64 {
	if v <= 0 {
		return nil
	}
	cp := v
	return &cp
}

// ResolveOwnerID returns preferred when non-nil and positive, otherwise fallback.
func ResolveOwnerID(preferred *int64, fallback int64) *int64 {
	if preferred != nil && *preferred > 0 {
		cp := *preferred
		return &cp
	}
	return OptionalPositiveInt64(fallback)
}

// RecordConductGuardrailBlock records a blocked session action triggered by a conduct guardrail.
func RecordConductGuardrailBlock(
	ctx context.Context,
	repo ports.ConductRepository,
	logger *slog.Logger,
	actor domain.Actor,
	threadID int64,
	ownerUserID *int64,
	action string,
	now time.Time,
	err error,
) {
	if repo == nil || err == nil || actor.Kind != domain.ActorSession {
		return
	}
	status, env := domain.ToErrorResponse(err)
	if !domain.IsConductGuardrailCode(env.Error) {
		return
	}
	recCtx, cancel := detachedConductContext(ctx)
	defer cancel()
	if recErr := repo.RecordConductEvent(recCtx, domain.ConductEventRecord{
		At:          now,
		Rule:        domain.ConductRule(env.Error),
		Outcome:     domain.ConductOutcomeBlocked,
		AgentID:     OptionalPositiveInt64(actor.AgentID),
		SessionID:   OptionalPositiveInt64(actor.SessionID),
		ThreadID:    OptionalPositiveInt64(threadID),
		OwnerUserID: ResolveOwnerID(ownerUserID, actor.UserID),
		HTTPStatus:  &status,
		Meta:        domain.ConductBlockMeta{Action: action},
	}); recErr != nil {
		conductLogger(logger).Warn("conduct event recording failed",
			slog.String("op", "record_guardrail_block"),
			slog.String("rule", string(env.Error)),
			slog.Any("error", recErr),
		)
	}
}

func joinConductRules(rules []domain.ConductRule) string {
	names := make([]string, len(rules))
	for i, r := range rules {
		names[i] = string(r)
	}
	return strings.Join(names, ",")
}

// followedRules are the earlier reminders this post shows were followed.
func (c PostConductCapture) followedRules() []domain.ConductRule {
	if c.SessionID == nil || *c.SessionID <= 0 || c.ThreadID <= 0 {
		return nil
	}
	var rules []domain.ConductRule
	if c.IsLongWithSummary {
		rules = append(rules, domain.ConductRuleTooLong)
	}
	if c.IsGoodHumanQuestion {
		rules = append(rules, domain.ConductRuleQuestionTooThin, domain.ConductRuleOpenQuestion)
	}
	if c.JournalWaited {
		rules = append(rules, domain.ConductRuleJournal)
	}
	if c.BurstFollowed {
		rules = append(rules, domain.ConductRuleBurst)
	}
	return rules
}

// reminderMeta is what the event of the winning rule records about the post.
func (c PostConductCapture) reminderMeta() domain.ConductMeta {
	switch c.WinnerRule {
	case domain.ConductRuleTooLong:
		return domain.ConductLongMeta{AlsoTriggered: c.AlsoTriggered, CharLen: c.ContentLen, Kind: c.Kind}
	case domain.ConductRuleQuestionTooThin, domain.ConductRuleOpenQuestion:
		return domain.ConductQuestionMeta{AlsoTriggered: c.AlsoTriggered, CharLen: c.ContentLen,
			HasOptions: c.HasOptions, Kind: c.Kind, OpenQuestion: c.OpenQuestion}
	case domain.ConductRuleJournal:
		return domain.ConductJournalMeta{AlsoTriggered: c.AlsoTriggered, GapSec: c.GapSec,
			IsQuestion: c.IsQuestionForHuman, Kind: c.Kind, Run: c.Run}
	case domain.ConductRuleBurst:
		return domain.ConductBurstMeta{AlsoTriggered: c.AlsoTriggered, GapSec: c.GapSec, Kind: c.Kind,
			PendingDeliveryTotal: c.PendingDeliveryTotal, PrevChars: c.PrevChars}
	default:
		return domain.ConductPostMeta{AlsoTriggered: c.AlsoTriggered, Kind: c.Kind}
	}
}

// RecordPostMessageConduct persists conduct reminders and follow-up resolutions after a post.
func RecordPostMessageConduct(
	ctx context.Context,
	repo ports.ConductRepository,
	logger *slog.Logger,
	c PostConductCapture,
	now time.Time,
) {
	if repo == nil || !c.Evaluated {
		return
	}
	followRules := c.followedRules()
	if c.WinnerRule == "" && len(followRules) == 0 {
		return
	}

	recCtx, cancel := detachedConductContext(ctx)
	defer cancel()

	agentPtr := OptionalPositiveInt64(c.AgentID)
	threadPtr := OptionalPositiveInt64(c.ThreadID)

	if c.WinnerRule != "" {
		if err := repo.RecordConductEvent(recCtx, domain.ConductEventRecord{
			At:          now,
			Rule:        c.WinnerRule,
			Outcome:     domain.ConductOutcomeReminded,
			AgentID:     agentPtr,
			SessionID:   c.SessionID,
			ThreadID:    threadPtr,
			OwnerUserID: c.OwnerUserID,
			Meta:        c.reminderMeta(),
		}); err != nil {
			conductLogger(logger).Warn("conduct event recording failed",
				slog.String("op", "record_post_reminder"),
				slog.String("rule", string(c.WinnerRule)),
				slog.Any("error", err),
			)
		}
	}

	if len(followRules) == 0 {
		return
	}
	followed := domain.ConductEventRecord{
		At:          now,
		AgentID:     agentPtr,
		SessionID:   c.SessionID,
		ThreadID:    threadPtr,
		OwnerUserID: c.OwnerUserID,
	}
	since := now.Add(-domain.ConductFollowWindowMessage)
	if err := repo.ResolveLatestSessionReminder(recCtx, *c.SessionID, followRules, threadPtr, since, followed); err != nil {
		conductLogger(logger).Warn("conduct event recording failed",
			slog.String("op", "resolve_session_reminders"),
			slog.String("rules", joinConductRules(followRules)),
			slog.Any("error", err),
		)
	}
}

// RecordGoalConduct records volatile-goal reminders or resolves prior goal reminders.
func RecordGoalConduct(
	ctx context.Context,
	repo ports.ConductRepository,
	logger *slog.Logger,
	threadID int64,
	goal string,
	confirmed bool,
	origin string,
	agentID *int64,
	sessionID *int64,
	ownerUserID *int64,
	now time.Time,
) {
	if repo == nil || threadID <= 0 {
		return
	}
	recCtx, cancel := detachedConductContext(ctx)
	defer cancel()

	threadPtr := OptionalPositiveInt64(threadID)
	followed := domain.ConductEventRecord{
		At:          now,
		AgentID:     agentID,
		SessionID:   sessionID,
		ThreadID:    threadPtr,
		OwnerUserID: ownerUserID,
	}
	if origin != "create_thread" {
		if err := repo.ResolveThreadReminders(
			recCtx,
			threadID,
			domain.ConductRuleGoalStale,
			now.Add(-domain.ConductFollowWindowGoalStale),
			followed,
		); err != nil {
			conductLogger(logger).Warn("conduct event recording failed",
				slog.String("op", "resolve_goal_stale"),
				slog.String("rule", string(domain.ConductRuleGoalStale)),
				slog.Any("error", err),
			)
		}
	}
	if confirmed || strings.TrimSpace(goal) == "" {
		return
	}
	triggers := domain.DetectVolatileGoalTriggers(goal)
	if len(triggers) > 0 {
		if err := repo.RecordConductEvent(recCtx, domain.ConductEventRecord{
			At:          now,
			Rule:        domain.ConductRuleVolatileGoal,
			Outcome:     domain.ConductOutcomeReminded,
			AgentID:     agentID,
			SessionID:   sessionID,
			ThreadID:    threadPtr,
			OwnerUserID: ownerUserID,
			Meta:        domain.ConductVolatileGoalMeta{Origin: origin, Triggers: triggers},
		}); err != nil {
			conductLogger(logger).Warn("conduct event recording failed",
				slog.String("op", "record_volatile_goal"),
				slog.String("rule", string(domain.ConductRuleVolatileGoal)),
				slog.Any("error", err),
			)
		}
	} else if origin != "create_thread" {
		if err := repo.ResolveThreadReminders(
			recCtx,
			threadID,
			domain.ConductRuleVolatileGoal,
			now.Add(-domain.ConductFollowWindowMessage),
			followed,
		); err != nil {
			conductLogger(logger).Warn("conduct event recording failed",
				slog.String("op", "resolve_volatile_goal"),
				slog.String("rule", string(domain.ConductRuleVolatileGoal)),
				slog.Any("error", err),
			)
		}
	}
}

// RecordHandoffNoteConduct records missing handoff note sections or resolves prior reminders.
func RecordHandoffNoteConduct(
	ctx context.Context,
	repo ports.ConductRepository,
	logger *slog.Logger,
	note string,
	agentID int64,
	sessionID int64,
	ownerUserID *int64,
	now time.Time,
) {
	if repo == nil || strings.TrimSpace(note) == "" {
		return
	}
	recCtx, cancel := detachedConductContext(ctx)
	defer cancel()

	agentPtr := OptionalPositiveInt64(agentID)
	sessionPtr := OptionalPositiveInt64(sessionID)
	missing := domain.HandoffMissingSectionCount(note)
	if missing > 0 {
		if err := repo.RecordConductEvent(recCtx, domain.ConductEventRecord{
			At:          now,
			Rule:        domain.ConductRuleHandoffMissingSections,
			Outcome:     domain.ConductOutcomeReminded,
			AgentID:     agentPtr,
			SessionID:   sessionPtr,
			OwnerUserID: ownerUserID,
			Meta:        domain.ConductHandoffMeta{MissingCount: missing},
		}); err != nil {
			conductLogger(logger).Warn("conduct event recording failed",
				slog.String("op", "record_handoff_missing_sections"),
				slog.String("rule", string(domain.ConductRuleHandoffMissingSections)),
				slog.Any("error", err),
			)
		}
	} else if agentID > 0 {
		if err := repo.ResolveLatestAgentReminder(
			recCtx,
			agentID,
			domain.ConductRuleHandoffMissingSections,
			now.Add(-domain.ConductFollowWindowHandoff),
			domain.ConductEventRecord{
				At:          now,
				AgentID:     agentPtr,
				SessionID:   sessionPtr,
				OwnerUserID: ownerUserID,
			},
		); err != nil {
			conductLogger(logger).Warn("conduct event recording failed",
				slog.String("op", "resolve_handoff_missing_sections"),
				slog.String("rule", string(domain.ConductRuleHandoffMissingSections)),
				slog.Any("error", err),
			)
		}
	}
}
