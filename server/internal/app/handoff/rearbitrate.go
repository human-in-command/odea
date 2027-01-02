package handoff

import (
	"context"
	"strings"

	"odea/server/internal/domain"
)

// rearbitrateSetAsideChoice replaces the stored setup of a handoff by a fresh
// arbitration at the same level when the arbitration chose it and its
// subscription is set aside now. It reports whether it did. When nothing else
// serves the level, the stored setup stays and the suspension check that follows
// refuses it as before.
func (s *Service) rearbitrateSetAsideChoice(ctx context.Context, sess domain.SessionDetail, handoff domain.Handoff, prep *preparedHandoff, stored handoffParameters, level string) (bool, error) {
	if prep.LaunchChoice != domain.ChoiceOdea || sess.OwnerUserID <= 0 {
		return false, nil
	}
	_, targetAccountID, provider, accounts, err := s.handoffSpawnActionTarget(ctx, sess, *prep)
	if err != nil {
		return false, err
	}
	checkAccountID := targetAccountID
	if stored.ToolAccountID > 0 {
		id := stored.ToolAccountID
		checkAccountID = &id
	}
	if !domain.StoredChoiceNeedsArbitration(prep.LaunchChoice, checkAccountID, provider, prep.Tool, prep.Model, accounts, s.clock.Now().UTC()) {
		return false, nil
	}
	alt, err := s.prepareHandoffLaunch(ctx, sess, RequestHandoffInput{
		Level:       level,
		Reason:      handoff.Reason,
		TriggerKind: handoff.TriggerKind,
		UnknownRank: domain.StandardRank,
		SetupByOdea: !stored.RequesterNamed,
		OwnerChose:  stored.ownerChose(handoff),
	})
	if stopsPreparation(err) {
		return false, err
	}
	if err != nil || strings.TrimSpace(alt.Tool) == "" {
		return false, nil
	}
	alt.LaunchChoice = domain.ChoiceOdea
	alt.FallbackCredit = alt.FallbackCredit || prep.FallbackCredit
	if alt.Isolation == "" {
		alt.Isolation = prep.Isolation
	}
	*prep = alt
	return true, nil
}
