package postgres

import (
	"context"
	"fmt"
	"time"

	"odea/server/internal/domain"
	uiports "odea/server/internal/ports/ui"
)

var (
	_ uiports.UIThreadSettingsRepository = (*UIRepo)(nil)
	_ uiports.UIRepoColorsRepository     = (*UIRepo)(nil)
)

func (r *UIRepo) PinThread(ctx context.Context, userID, threadID int64, now time.Time) (bool, error) {
	var existed bool
	if err := r.q(ctx).QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM thread_pins WHERE user_id = $1 AND thread_id = $2 AND kind = 'pin')`, userID, threadID).Scan(&existed); err != nil {
		return false, fmt.Errorf("check thread %d pin: %w", threadID, err)
	}
	_, err := r.q(ctx).Exec(ctx, `
		INSERT INTO thread_pins (user_id, thread_id, kind, note, content_key_id, pinned_at)
		VALUES ($1, $2, 'pin', NULL, NULL, $3)
		ON CONFLICT (user_id, thread_id) DO UPDATE SET kind = 'pin', note = NULL, content_key_id = NULL
	`, userID, threadID, now)
	if err != nil {
		return false, fmt.Errorf("pin thread %d: %w", threadID, err)
	}
	return existed, nil
}

func (r *UIRepo) SetThreadPinMark(ctx context.Context, userID, threadID int64, kind string, note *string, now time.Time) (time.Time, error) {
	storedNote, keyID, err := r.crypto.sealOptionalContentTextPtr(domain.ThreadContentScope("thread_pins", "note", threadID), note)
	if err != nil {
		return time.Time{}, fmt.Errorf("seal thread pin %d note: %w", threadID, err)
	}
	var pinnedAt time.Time
	err = r.q(ctx).QueryRow(ctx, `
		INSERT INTO thread_pins (user_id, thread_id, kind, note, content_key_id, pinned_at)
		VALUES ($1, $2, $3, $4, $5, $6)
		ON CONFLICT (user_id, thread_id) DO UPDATE
		SET kind = EXCLUDED.kind,
		    note = EXCLUDED.note,
		    content_key_id = EXCLUDED.content_key_id,
		    pinned_at = CASE WHEN thread_pins.kind = EXCLUDED.kind THEN thread_pins.pinned_at ELSE EXCLUDED.pinned_at END
		RETURNING pinned_at
	`, userID, threadID, kind, storedNote, keyID, now).Scan(&pinnedAt)
	if err != nil {
		return time.Time{}, fmt.Errorf("set thread pin %d: %w", threadID, err)
	}
	return pinnedAt, nil
}

func (r *UIRepo) UnpinThread(ctx context.Context, userID, threadID int64) error {
	if _, err := r.q(ctx).Exec(ctx, `DELETE FROM thread_pins WHERE user_id = $1 AND thread_id = $2`, userID, threadID); err != nil {
		return fmt.Errorf("unpin thread %d: %w", threadID, err)
	}
	return nil
}

func (r *UIRepo) SetRepoColorSlot(ctx context.Context, ownerUserID int64, repo string, slot int, setBy string, now time.Time) error {
	return upsertRepoColorSlot(ctx, r.q(ctx), ownerUserID, repo, slot, setBy, now)
}

func upsertRepoColorSlot(ctx context.Context, q Querier, ownerUserID int64, repo string, slot int, setBy string, now time.Time) error {
	_, err := q.Exec(ctx, `
		INSERT INTO repo_colors (owner_user_id, repo, slot, color, set_by, set_at)
		VALUES ($1, $2, $3, NULL, $4, $5)
		ON CONFLICT (owner_user_id, repo) DO UPDATE
		SET slot = EXCLUDED.slot,
		    color = NULL,
		    set_by = EXCLUDED.set_by,
		    set_at = EXCLUDED.set_at
	`, ownerUserID, repo, slot, setBy, now)
	if err != nil {
		return fmt.Errorf("persist network color for %q: %w", repo, err)
	}
	return nil
}

func (r *UIRepo) fallbackRepoColorSlot(ctx context.Context, ownerUserID int64) int {
	usedSlots, err := listOwnerRepoColorSlots(ctx, r.q(ctx), ownerUserID)
	if err != nil {
		// Best effort, as before: on a read failure fall back to the untouched
		// palette rather than failing the operator's color choice.
		return 0
	}
	return domain.LeastUsedRepoColorSlot(usedSlots)
}

func (r *UIRepo) SetRepoCustomColor(ctx context.Context, ownerUserID int64, repo, hexColor, setBy string, now time.Time) error {
	fallbackSlot := r.fallbackRepoColorSlot(ctx, ownerUserID)
	_, err := r.q(ctx).Exec(ctx, `
		INSERT INTO repo_colors (owner_user_id, repo, slot, color, set_by, set_at)
		VALUES ($1, $2, $3, $4, $5, $6)
		ON CONFLICT (owner_user_id, repo) DO UPDATE
		SET color = EXCLUDED.color,
		    set_by = EXCLUDED.set_by,
		    set_at = EXCLUDED.set_at
	`, ownerUserID, repo, fallbackSlot, hexColor, setBy, now)
	if err != nil {
		return fmt.Errorf("persist network color for %q: %w", repo, err)
	}
	return nil
}
