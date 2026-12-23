package postgres

import (
	"context"
	"fmt"
	"time"

	"odea/server/internal/domain"
	projectports "odea/server/internal/ports/projects"
)

var _ projectports.ProjectAutoAnswers = (*ProjectsRepo)(nil)

// GetGlobalAutoAnswerSetting implements projectports.ProjectAutoAnswers.
func (r *ProjectsRepo) GetGlobalAutoAnswerSetting(ctx context.Context, userID int64) (domain.AutoAnswerSetting, error) {
	var (
		threshold string
		setAt     *time.Time
	)
	err := r.q(ctx).QueryRow(ctx, `
		SELECT COALESCE(auto_answer_threshold, 'never'), auto_answer_threshold_set_at FROM users WHERE id = $1
	`, userID).Scan(&threshold, &setAt)
	if err != nil {
		return domain.AutoAnswerSetting{}, fmt.Errorf("read global auto answer threshold of user %d: %w", userID, err)
	}
	return autoAnswerSetting(threshold, setAt), nil
}

// GetProjectAutoAnswerSetting implements projectports.ProjectAutoAnswers. An
// absent threshold comes back empty: the project follows the global one.
func (r *ProjectsRepo) GetProjectAutoAnswerSetting(ctx context.Context, repoID int64) (domain.AutoAnswerSetting, error) {
	var (
		threshold string
		setAt     *time.Time
	)
	err := r.q(ctx).QueryRow(ctx, `
		SELECT COALESCE(auto_answer_threshold, ''), auto_answer_threshold_set_at FROM repositories WHERE id = $1
	`, repoID).Scan(&threshold, &setAt)
	if err != nil {
		return domain.AutoAnswerSetting{}, fmt.Errorf("read auto answer threshold of project %d: %w", repoID, err)
	}
	return autoAnswerSetting(threshold, setAt), nil
}

// SetProjectAutoAnswerThreshold implements projectports.ProjectAutoAnswers.
func (r *ProjectsRepo) SetProjectAutoAnswerThreshold(ctx context.Context, ownerUserID, repoID int64, threshold domain.AutoAnswerThreshold, now time.Time) error {
	if _, err := r.q(ctx).Exec(ctx, `
		UPDATE repositories
		SET auto_answer_threshold = NULLIF($3::text, ''), auto_answer_threshold_set_at = $4
		WHERE id = $2 AND owner_user_id = $1
		  AND auto_answer_threshold IS DISTINCT FROM NULLIF($3::text, '')
	`, ownerUserID, repoID, string(threshold), now.UTC()); err != nil {
		return fmt.Errorf("set auto answer threshold of project %d: %w", repoID, err)
	}
	return nil
}

// CountProjectAutoAnswerFigures implements projectports.ProjectAutoAnswers.
func (r *ProjectsRepo) CountProjectAutoAnswerFigures(ctx context.Context, ownerUserID, repoID int64, minConfidence int) (domain.AutoAnswerFigures, error) {
	return countAutoAnswerFigures(ctx, r.q(ctx), ownerUserID, &repoID, minConfidence)
}
