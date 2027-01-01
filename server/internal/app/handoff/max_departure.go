package handoff

import (
	"cmp"
	"context"
	"strings"

	"odea/server/internal/domain"
)

func (prep preparedHandoff) judgedForMax(asked RequestHandoffInput) preparedHandoff {
	if !prep.WaitsForLevels {
		return prep
	}
	tool := strings.TrimSpace(asked.Tool)
	if strings.EqualFold(tool, "auto") {
		tool = ""
	}
	prep.Tool = cmp.Or(domain.NormalizeToolAlias(tool), prep.CurrentTool)
	prep.Model, prep.Reasoning = strings.TrimSpace(asked.Model), strings.TrimSpace(asked.Reasoning)
	if prep.Model == "" && strings.TrimSpace(asked.Level) == "" {
		prep.Model, prep.Reasoning = prep.CurrentModel, cmp.Or(prep.Reasoning, prep.CurrentEffort)
	}
	return prep
}

func (s *Service) departBelowMax(ctx context.Context, sess domain.SessionDetail, claimed domain.Handoff, stored handoffParameters, prep *preparedHandoff) (bool, error) {
	if claimed.RequesterKind == domain.RequesterKindHuman || stored.ApprovedBy > 0 {
		return false, nil
	}
	choices, legacy, err := s.accounts.LevelConfigOf(ctx, sess.OwnerUserID)
	if err != nil {
		return false, domain.ReadFailed(err)
	}
	if !domain.RunsAtMax(prep.Tool, prep.Model, prep.Reasoning, choices, legacy) {
		return false, nil
	}
	kept, err := s.keptSetupHandoff(ctx, sess)
	if err != nil {
		return false, err
	}
	if domain.RunsAtMax(kept.Tool, kept.Model, kept.Reasoning, choices, legacy) {
		return false, nil
	}
	isOwnAccount := prep.TargetAccountID != nil && sess.ToolAccountID != nil && *prep.TargetAccountID == *sess.ToolAccountID
	if isOwnAccount && domain.NormalizeToolAlias(prep.Tool) == domain.NormalizeToolAlias(kept.Tool) {
		prep.Model, prep.Reasoning, prep.Level = kept.Model, kept.Reasoning, kept.Level
		prep.LevelFallback, prep.Choice = nil, nil
		return true, nil
	}
	alt, err := s.prepareHandoffLaunch(ctx, sess, RequestHandoffInput{
		Tool: kept.Tool, Model: kept.Model, Reasoning: kept.Reasoning,
		Reason: claimed.Reason, TriggerKind: claimed.TriggerKind,
		UnknownRank: domain.StandardRank, OwnerChose: true,
	})
	if stopsPreparation(err) {
		return false, err
	}
	if err != nil {
		alt = kept
		alt.Project = prep.Project
	}
	alt.FallbackCredit = alt.FallbackCredit || prep.FallbackCredit
	*prep = alt
	return true, nil
}
