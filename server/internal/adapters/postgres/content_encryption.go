package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"odea/server/internal/domain"
)

type contentCrypto struct {
	mode domain.ContentEncryptionMode
	ring domain.SecretKeyRing
}

func (c *contentCrypto) configure(mode domain.ContentEncryptionMode, ring domain.SecretKeyRing) {
	c.mode = mode
	c.ring = ring
}

func (c contentCrypto) readThreadText(threadID int64, column string, keyID *string, stored string) (string, error) {
	if domain.ContentStorageFormOf(keyID) == domain.ContentFormPlain {
		return stored, nil
	}
	return domain.ReadStoredContent(c.ring, domain.ThreadContentScope("threads", column, threadID), keyID, stored)
}

func (c contentCrypto) readOptionalThreadText(threadID int64, column string, keyID, stored *string) (string, error) {
	if stored == nil {
		return "", nil
	}
	return c.readThreadText(threadID, column, keyID, *stored)
}

func (c contentCrypto) readOptionalThreadTextPtr(threadID int64, column string, keyID, stored *string) (*string, error) {
	if stored == nil {
		return nil, nil
	}
	plain, err := c.readThreadText(threadID, column, keyID, *stored)
	if err != nil {
		return nil, err
	}
	return &plain, nil
}

type sealedThreadFields struct {
	subject     string
	goal        *string
	conclusion  *string
	humanQuote  *string
	keyID       *string
	searchMarks []int64
}

func (c contentCrypto) sealThreadFields(
	threadID int64,
	ownerUserID, teamID *int64,
	subject string,
	goal, conclusion, humanQuote *string,
) (sealedThreadFields, error) {
	out := sealedThreadFields{
		subject:    subject,
		goal:       normalizeOptionalNonEmpty(goal),
		conclusion: normalizeOptionalNonEmpty(conclusion),
		humanQuote: normalizeOptionalNonEmpty(humanQuote),
	}
	if c.mode != domain.ContentEncryptionOn {
		return out, nil
	}
	sealedSubject, keyID, err := domain.WriteStoredContent(c.mode, c.ring, domain.ThreadContentScope("threads", "subject", threadID), subject)
	if err != nil {
		return sealedThreadFields{}, fmt.Errorf("seal thread %d subject: %w", threadID, err)
	}
	out.subject = sealedSubject
	out.keyID = keyID

	if out.goal, err = c.sealOptionalThreadText(threadID, "goal", out.goal); err != nil {
		return sealedThreadFields{}, err
	}
	if out.conclusion, err = c.sealOptionalThreadText(threadID, "conclusion", out.conclusion); err != nil {
		return sealedThreadFields{}, err
	}
	if out.humanQuote, err = c.sealOptionalThreadText(threadID, "human_quote", out.humanQuote); err != nil {
		return sealedThreadFields{}, err
	}

	markScope, err := threadSearchMarkScope(ownerUserID, teamID)
	if err != nil {
		return sealedThreadFields{}, fmt.Errorf("thread %d search mark scope: %w", threadID, err)
	}
	marks, err := domain.SearchMarks(c.ring, markScope, subject, derefText(goal), derefText(conclusion))
	if err != nil {
		return sealedThreadFields{}, fmt.Errorf("compute thread %d search marks: %w", threadID, err)
	}
	out.searchMarks = marks
	return out, nil
}

func (c contentCrypto) sealOptionalThreadText(threadID int64, column string, plain *string) (*string, error) {
	if plain == nil || *plain == "" {
		return nil, nil
	}
	sealed, _, err := domain.WriteStoredContent(c.mode, c.ring, domain.ThreadContentScope("threads", column, threadID), *plain)
	if err != nil {
		return nil, fmt.Errorf("seal thread %d %s: %w", threadID, column, err)
	}
	return &sealed, nil
}

func threadSearchMarkScope(ownerUserID, teamID *int64) (domain.SearchMarkScope, error) {
	if ownerUserID != nil && *ownerUserID > 0 {
		return domain.OwnerSearchMarkScope(*ownerUserID), nil
	}
	if teamID != nil && *teamID > 0 {
		return domain.TeamSearchMarkScope(*teamID), nil
	}
	return domain.SearchMarkScope{}, fmt.Errorf("missing owner_user_id and team_id: %w", domain.ErrInvalidInput)
}

func nextThreadID(ctx context.Context, querier Querier) (int64, error) {
	var id int64
	if err := querier.QueryRow(ctx, `SELECT nextval(pg_get_serial_sequence('threads', 'id'))`).Scan(&id); err != nil {
		return 0, fmt.Errorf("allocate thread id: %w", err)
	}
	return id, nil
}

type threadContentRow struct {
	state       string
	subject     string
	goal        *string
	conclusion  *string
	humanQuote  *string
	ownerUserID *int64
	teamID      *int64
}

func (c contentCrypto) loadThreadContentForUpdate(ctx context.Context, querier Querier, threadID int64) (threadContentRow, error) {
	var (
		row        threadContentRow
		storedSubj string
		storedGoal *string
		storedConc *string
		storedQuot *string
		keyID      *string
	)
	err := querier.QueryRow(ctx, `
		SELECT state, subject, goal, conclusion, human_quote, content_key_id, owner_user_id, team_id
		FROM threads
		WHERE id = $1
		FOR UPDATE
	`, threadID).Scan(&row.state, &storedSubj, &storedGoal, &storedConc, &storedQuot, &keyID, &row.ownerUserID, &row.teamID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return threadContentRow{}, domain.ErrNotFound
		}
		return threadContentRow{}, fmt.Errorf("load thread %d content: %w", threadID, err)
	}
	if row.subject, err = c.readThreadText(threadID, "subject", keyID, storedSubj); err != nil {
		return threadContentRow{}, fmt.Errorf("open thread %d subject: %w", threadID, err)
	}
	if row.goal, err = c.readOptionalThreadTextPtr(threadID, "goal", keyID, storedGoal); err != nil {
		return threadContentRow{}, fmt.Errorf("open thread %d goal: %w", threadID, err)
	}
	if row.conclusion, err = c.readOptionalThreadTextPtr(threadID, "conclusion", keyID, storedConc); err != nil {
		return threadContentRow{}, fmt.Errorf("open thread %d conclusion: %w", threadID, err)
	}
	if row.humanQuote, err = c.readOptionalThreadTextPtr(threadID, "human_quote", keyID, storedQuot); err != nil {
		return threadContentRow{}, fmt.Errorf("open thread %d human_quote: %w", threadID, err)
	}
	return row, nil
}

func nonEmptyStringPtr(value string) *string {
	if value == "" {
		return nil
	}
	return &value
}

func normalizeOptionalNonEmpty(value *string) *string {
	if value == nil || *value == "" {
		return nil
	}
	copyValue := *value
	return &copyValue
}
