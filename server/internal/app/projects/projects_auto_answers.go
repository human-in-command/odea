package projects

import (
	"context"
	"fmt"
	"time"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

// autoAnswerOwnerRepo admits the human owner of a project only. Anyone else gets
// the same "not found" as an unknown project.
func (s *Service) autoAnswerOwnerRepo(ctx context.Context, actor domain.Actor, repoID int64) (domain.Repository, error) {
	if ref := domain.CheckHumanOperatorOnly(actor, apiv3.CodeNotOperator, "Only the human owner can read or change the automatic answer threshold of a project.", "Use the web interface, signed in as the owner of the project."); ref != nil {
		return domain.Repository{}, ref
	}
	repo, _, err := s.loadOwnerRepo(ctx, actor, repoID)
	return repo, err
}

// AutoAnswerProjectSettings returns a project's threshold, the global one it may
// follow, and the figures of the project. Owner only.
func (s *Service) AutoAnswerProjectSettings(ctx context.Context, actor domain.Actor, repoID int64) (apiv3.AutoAnswerProjectSettingsResponse, error) {
	repo, err := s.autoAnswerOwnerRepo(ctx, actor, repoID)
	if err != nil {
		return apiv3.AutoAnswerProjectSettingsResponse{}, err
	}
	return s.autoAnswerProjectView(ctx, repo)
}

// SetAutoAnswerProjectThreshold changes a project's threshold. A nil threshold
// makes the project follow the global one again. Owner only.
func (s *Service) SetAutoAnswerProjectThreshold(ctx context.Context, actor domain.Actor, repoID int64, threshold *apiv3.AutoAnswerThreshold) (apiv3.AutoAnswerProjectSettingsResponse, error) {
	repo, err := s.autoAnswerOwnerRepo(ctx, actor, repoID)
	if err != nil {
		return apiv3.AutoAnswerProjectSettingsResponse{}, err
	}
	value := domain.AutoAnswerThreshold("")
	if threshold != nil {
		if !threshold.Valid() {
			return apiv3.AutoAnswerProjectSettingsResponse{}, domain.InvalidInput(apiv3.CodeInvalidField, "Unknown threshold.", "Use never, from_95, from_90 or from_80, or null for the global threshold.")
		}
		value = *threshold
	}
	if err := s.stores.AutoAnswers.SetProjectAutoAnswerThreshold(ctx, repo.OwnerUserID, repo.ID, value, s.clock.Now().UTC()); err != nil {
		return apiv3.AutoAnswerProjectSettingsResponse{}, fmt.Errorf("set auto answer threshold of project %d: %w", repo.ID, err)
	}
	return s.autoAnswerProjectView(ctx, repo)
}

// autoAnswerProjectView reads what the owner of a project sees of its threshold.
func (s *Service) autoAnswerProjectView(ctx context.Context, repo domain.Repository) (apiv3.AutoAnswerProjectSettingsResponse, error) {
	out := apiv3.AutoAnswerProjectSettingsResponse{Figures: []apiv3.AutoAnswerFigures{}}
	global, err := s.stores.AutoAnswers.GetGlobalAutoAnswerSetting(ctx, repo.OwnerUserID)
	if err != nil {
		return out, err
	}
	out.Global = settingWire(global)
	project, err := s.stores.AutoAnswers.GetProjectAutoAnswerSetting(ctx, repo.ID)
	if err != nil {
		return out, err
	}
	if project.Threshold != "" {
		t := project.Threshold
		out.Setting.Threshold = &t
	}
	out.Setting.SetAt = timeWire(project.SetAt)
	for _, threshold := range apiv3.AllAutoAnswerThresholds() {
		floor, on := domain.AutoAnswerMinConfidence(threshold)
		if !on {
			continue
		}
		figures, err := s.stores.AutoAnswers.CountProjectAutoAnswerFigures(ctx, repo.OwnerUserID, repo.ID, floor)
		if err != nil {
			return out, err
		}
		figures.Threshold = threshold
		out.Figures = append(out.Figures, figures)
	}
	return out, nil
}

func settingWire(s domain.AutoAnswerSetting) apiv3.AutoAnswerSetting {
	return apiv3.AutoAnswerSetting{Threshold: s.Threshold, SetAt: timeWire(s.SetAt)}
}

// timeWire is the RFC 3339 UTC text of a change time, nil when there is none.
func timeWire(t time.Time) *string {
	if t.IsZero() {
		return nil
	}
	s := t.UTC().Format(time.RFC3339)
	return &s
}
