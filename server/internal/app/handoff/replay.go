package handoff

import (
	"context"
	"strings"

	"odea/server/internal/domain"
)

func (p handoffParameters) ownerChose(claimed domain.Handoff) bool {
	return claimed.RequesterKind == domain.RequesterKindHuman && (p.RequesterNamed || p.ToolNamed)
}

func (s *Service) replayHandoffLaunch(ctx context.Context, sess domain.SessionDetail, stored handoffParameters, input RequestHandoffInput) (preparedHandoff, bool, error) {
	prep, err := s.prepareHandoffLaunch(ctx, sess, input)
	if err == nil || stored.ToolNamed {
		return prep, false, err
	}
	if levels, readErr := s.seatBounds(ctx, sess); readErr == nil && !levels.IsBounded() {
		return prep, false, err
	}
	input.Tool, input.Model, input.ToolAccountID, input.Reasoning = "", "", 0, stored.AskedReasoning
	if !stored.RequesterNamed {
		input.Level = ""
	}
	prep, err = s.prepareHandoffLaunch(ctx, sess, input)
	return prep, true, err
}

func (p *handoffParameters) keepAskedOnly(input RequestHandoffInput, approvedBy int64) {
	tool := strings.TrimSpace(input.Tool)
	if strings.EqualFold(tool, "auto") {
		tool = ""
	}
	p.Tool, p.Model, p.Reasoning = domain.NormalizeToolAlias(tool), strings.TrimSpace(input.Model), strings.TrimSpace(input.Reasoning)
	p.Level, p.ToolAccountID, p.ApprovedBy = strings.TrimSpace(input.Level), input.ToolAccountID, approvedBy
	p.Provider, p.LevelFallback, p.ToolChanged = "", nil, false
}

func (prep *preparedHandoff) keepStoredFallback(stored handoffParameters, isRechosen bool) {
	if found := stored.levelFallback(); (found != nil && !isRechosen) || prep.LevelFallback == nil {
		prep.LevelFallback = found
	}
}
