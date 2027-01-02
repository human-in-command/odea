package handoff

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"strings"

	toolaccountsapp "odea/server/internal/app/toolaccounts"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

func isMajorRefusal(err error) bool {
	var ref *domain.Refusal
	if !errors.As(err, &ref) {
		return false
	}
	return ref.Code == apiv3.CodeUntestedMajorVersion || ref.Code == apiv3.CodeToolNotDetected
}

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

func (s *Service) departBelowMax(ctx context.Context, sess domain.SessionDetail, claimed domain.Handoff, stored handoffParameters, hibernationWake bool, prep *preparedHandoff) (bool, error) {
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
		HibernationWake: hibernationWake,
		HasHandoffNote:  strings.TrimSpace(claimed.HandoffNote) != "",
	})
	if stopsPreparation(err) || isMajorRefusal(err) {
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

func (s *Service) verifyWakeMajor(ctx context.Context, sess domain.SessionDetail, hasHandoffNote bool, prep *preparedHandoff) error {
	if prep == nil || strings.TrimSpace(prep.Tool) == "" {
		return nil
	}
	installations := prep.Project.machine
	if len(installations) == 0 && s.stores.Installations != nil && sess.MachineID > 0 {
		loaded, err := s.stores.Installations.ListInstallationsByMachine(ctx, sess.MachineID)
		if err != nil {
			return domain.ReadFailed(fmt.Errorf("list installations for machine %d: %w", sess.MachineID, err))
		}
		installations = loaded
	}
	inst := toolaccountsapp.FindInstallationByIDOrTool(installations, prep.TargetInstID, prep.Tool)
	if inst == nil {
		return nil
	}
	currentTool := domain.InferSessionTool(sess.Adapter, sess.AgentType)
	sameTool := strings.EqualFold(domain.NormalizeToolAlias(prep.Tool), domain.NormalizeToolAlias(currentTool))
	dec, ref := domain.ResolveHibernationWakeMajor(sess.ToolVersionMajor, sameTool, hasHandoffNote, *inst, sess.MachineName)
	if ref != nil {
		return ref
	}
	prep.TargetMajor = dec.TargetMajor
	return nil
}
