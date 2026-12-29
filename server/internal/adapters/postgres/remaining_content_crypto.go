package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"odea/server/internal/domain"
)

func feedbackOwnerUserIDSQL(alias string) string {
	prefix := ""
	if alias != "" {
		prefix = alias + "."
	}
	return `COALESCE(` + prefix + `owner_user_id, (SELECT COALESCE(a.user_id, m.owner_user_id, 0) FROM sessions s JOIN agents a ON a.id = s.agent_id LEFT JOIN machines m ON m.id = a.machine_id WHERE s.id = ` + prefix + `session_id), 0)`
}

func resolveFeedbackOwnerUserID(ctx context.Context, querier Querier, ownerUserID, sessionID *int64) (int64, error) {
	if ownerUserID != nil && *ownerUserID > 0 {
		return *ownerUserID, nil
	}
	if sessionID != nil && *sessionID > 0 {
		return loadSessionOwnerUserID(ctx, querier, *sessionID)
	}
	return 0, nil
}

func feedbackContentScope(ownerUserID int64, threadID *int64, column string) (domain.ContentScope, error) {
	if ownerUserID > 0 {
		return domain.OwnerContentScope("agent_feedback", column, ownerUserID), nil
	}
	if threadID != nil && *threadID > 0 {
		return domain.ThreadContentScope("agent_feedback", column, *threadID), nil
	}
	return domain.ContentScope{}, fmt.Errorf("missing scope for agent_feedback.%s: %w", column, domain.ErrInvalidInput)
}

type sealedAgentFeedbackFields struct {
	title      string
	detail     string
	triageNote string
	keyID      *string
}

func (c contentCrypto) sealAgentFeedbackFields(
	existingKeyID *string,
	ownerUserID int64,
	threadID *int64,
	title, detail, triageNote string,
) (sealedAgentFeedbackFields, error) {
	mode := c.effectiveMode(existingKeyID, false)
	out := sealedAgentFeedbackFields{
		title:      title,
		detail:     detail,
		triageNote: triageNote,
	}
	if mode != domain.ContentEncryptionOn {
		return out, nil
	}
	titleScope, err := feedbackContentScope(ownerUserID, threadID, "title")
	if err != nil {
		return sealedAgentFeedbackFields{}, err
	}
	detailScope, err := feedbackContentScope(ownerUserID, threadID, "detail")
	if err != nil {
		return sealedAgentFeedbackFields{}, err
	}
	triageScope, err := feedbackContentScope(ownerUserID, threadID, "triage_note")
	if err != nil {
		return sealedAgentFeedbackFields{}, err
	}
	sealedTitle, keyID, err := domain.WriteStoredContent(mode, c.ring, titleScope, title)
	if err != nil {
		return sealedAgentFeedbackFields{}, fmt.Errorf("seal agent_feedback.title: %w", err)
	}
	sealedDetail, _, err := domain.WriteStoredContent(mode, c.ring, detailScope, detail)
	if err != nil {
		return sealedAgentFeedbackFields{}, fmt.Errorf("seal agent_feedback.detail: %w", err)
	}
	sealedTriage, _, err := domain.WriteStoredContent(mode, c.ring, triageScope, triageNote)
	if err != nil {
		return sealedAgentFeedbackFields{}, fmt.Errorf("seal agent_feedback.triage_note: %w", err)
	}
	out.title = sealedTitle
	out.detail = sealedDetail
	out.triageNote = sealedTriage
	out.keyID = keyID
	return out, nil
}

func (c contentCrypto) openAgentFeedbackFields(
	ownerUserID int64,
	threadID *int64,
	keyID *string,
	title, detail, triageNote string,
) (string, string, string, error) {
	if domain.ContentStorageFormOf(keyID) == domain.ContentFormPlain {
		return title, detail, triageNote, nil
	}
	titleScope, err := feedbackContentScope(ownerUserID, threadID, "title")
	if err != nil {
		return "", "", "", err
	}
	detailScope, err := feedbackContentScope(ownerUserID, threadID, "detail")
	if err != nil {
		return "", "", "", err
	}
	triageScope, err := feedbackContentScope(ownerUserID, threadID, "triage_note")
	if err != nil {
		return "", "", "", err
	}
	plainTitle, err := c.readContentText(titleScope, keyID, title)
	if err != nil {
		return "", "", "", fmt.Errorf("open agent_feedback.title: %w", err)
	}
	plainDetail, err := c.readContentText(detailScope, keyID, detail)
	if err != nil {
		return "", "", "", fmt.Errorf("open agent_feedback.detail: %w", err)
	}
	plainTriage, err := c.readContentText(triageScope, keyID, triageNote)
	if err != nil {
		return "", "", "", fmt.Errorf("open agent_feedback.triage_note: %w", err)
	}
	return plainTitle, plainDetail, plainTriage, nil
}

type sealedEntryRequestFields struct {
	reason       string
	decisionNote *string
	keyID        *string
}

func (c contentCrypto) sealEntryRequestFields(
	existingKeyID *string,
	threadID int64,
	reason string,
	decisionNote *string,
) (sealedEntryRequestFields, error) {
	mode := c.effectiveMode(existingKeyID, false)
	out := sealedEntryRequestFields{
		reason:       reason,
		decisionNote: decisionNote,
	}
	if mode != domain.ContentEncryptionOn {
		return out, nil
	}
	sealedReason, keyID, err := domain.WriteStoredContent(mode, c.ring, domain.ThreadContentScope("entry_requests", "reason", threadID), reason)
	if err != nil {
		return sealedEntryRequestFields{}, fmt.Errorf("seal entry_requests.reason: %w", err)
	}
	out.reason = sealedReason
	out.keyID = keyID
	if decisionNote != nil {
		sealedNote, _, err := domain.WriteStoredContent(mode, c.ring, domain.ThreadContentScope("entry_requests", "decision_note", threadID), *decisionNote)
		if err != nil {
			return sealedEntryRequestFields{}, fmt.Errorf("seal entry_requests.decision_note: %w", err)
		}
		out.decisionNote = &sealedNote
	}
	return out, nil
}

func permissionRequestOwnerUserIDSQL(alias string) string {
	prefix := ""
	if alias != "" {
		prefix = alias + "."
	}
	return `(SELECT m.owner_user_id FROM machines m WHERE m.id = ` + prefix + `machine_id)`
}

func loadMachineOwnerUserID(ctx context.Context, querier Querier, machineID int64) (int64, error) {
	var ownerUserID int64
	if err := querier.QueryRow(ctx, `SELECT owner_user_id FROM machines WHERE id = $1`, machineID).Scan(&ownerUserID); err != nil {
		return 0, fmt.Errorf("load owner user of machine %d: %w", machineID, err)
	}
	return ownerUserID, nil
}

type sealedPermissionRequestFields struct {
	input   []byte
	options []byte
	reason  *string
	keyID   *string
}

func (c contentCrypto) sealPermissionRequestFields(
	ownerUserID int64,
	existingKeyID *string,
	input, options []byte,
	reason *string,
) (sealedPermissionRequestFields, error) {
	mode := c.effectiveMode(existingKeyID, false)
	opts := options
	if len(opts) == 0 {
		opts = []byte("[]")
	}
	out := sealedPermissionRequestFields{
		input:   nilIfEmptyBytes(input),
		options: opts,
		reason:  reason,
	}
	if mode != domain.ContentEncryptionOn {
		return out, nil
	}
	sealedOpts, keyID, err := domain.WriteStoredContentJSON(mode, c.ring, domain.OwnerContentScope("permission_requests", "options", ownerUserID), opts)
	if err != nil {
		return sealedPermissionRequestFields{}, fmt.Errorf("seal permission_requests.options: %w", err)
	}
	out.options = sealedOpts
	out.keyID = keyID
	if len(out.input) > 0 {
		sealedInput, _, err := domain.WriteStoredContentJSON(mode, c.ring, domain.OwnerContentScope("permission_requests", "input", ownerUserID), out.input)
		if err != nil {
			return sealedPermissionRequestFields{}, fmt.Errorf("seal permission_requests.input: %w", err)
		}
		out.input = sealedInput
	}
	if reason != nil {
		sealedReason, _, err := domain.WriteStoredContent(mode, c.ring, domain.OwnerContentScope("permission_requests", "reason", ownerUserID), *reason)
		if err != nil {
			return sealedPermissionRequestFields{}, fmt.Errorf("seal permission_requests.reason: %w", err)
		}
		out.reason = &sealedReason
	}
	return out, nil
}

func (c contentCrypto) openPermissionJSON(ownerUserID int64, column string, keyID *string, stored []byte) ([]byte, error) {
	if len(stored) == 0 {
		return nil, nil
	}
	plain, err := domain.ReadStoredContentJSON(c.ring, domain.OwnerContentScope("permission_requests", column, ownerUserID), keyID, stored)
	if err != nil {
		return nil, fmt.Errorf("open permission_requests.%s: %w", column, err)
	}
	return plain, nil
}

func (c contentCrypto) scanPermissionRequest(row rowScanner) (domain.PermissionRequest, error) {
	var (
		perm        domain.PermissionRequest
		sha         *string
		decision    *string
		reason      *string
		decidedBy   *string
		keyID       *string
		ownerUserID int64
	)
	err := row.Scan(
		&perm.ID, &perm.RequestID, &perm.MachineID, &perm.SessionID, &perm.Kind, &perm.Tool,
		&perm.Input, &perm.InputTruncated, &sha, &perm.Options, &perm.State,
		&decision, &reason, &decidedBy,
		&perm.Since, &perm.ExpiresOn, &perm.DecidedAt, &perm.CreatedAt, &perm.UpdatedAt,
		&keyID, &ownerUserID,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.PermissionRequest{}, domain.ErrNotFound
		}
		return domain.PermissionRequest{}, fmt.Errorf("scan permission request: %w", err)
	}
	if perm.Input, err = c.openPermissionJSON(ownerUserID, "input", keyID, perm.Input); err != nil {
		return domain.PermissionRequest{}, err
	}
	if perm.Options, err = c.openPermissionJSON(ownerUserID, "options", keyID, perm.Options); err != nil {
		return domain.PermissionRequest{}, err
	}
	if reason, err = c.readOptionalContentTextPtr(domain.OwnerContentScope("permission_requests", "reason", ownerUserID), keyID, reason); err != nil {
		return domain.PermissionRequest{}, fmt.Errorf("open permission_requests.reason: %w", err)
	}
	if sha != nil {
		perm.InputSHA256 = *sha
	}
	if decision != nil {
		perm.Decision = *decision
	}
	if reason != nil {
		perm.Reason = *reason
	}
	if decidedBy != nil {
		perm.DecidedBy = *decidedBy
	}
	return perm, nil
}

type sealedPresetFields struct {
	title   string
	content string
	keyID   *string
}

func (c contentCrypto) sealPresetFields(ownerUserID int64, existingKeyID *string, title, content string) (sealedPresetFields, error) {
	mode := c.effectiveMode(existingKeyID, false)
	out := sealedPresetFields{
		title:   title,
		content: content,
	}
	if mode != domain.ContentEncryptionOn {
		return out, nil
	}
	sealedTitle, keyID, err := domain.WriteStoredContent(mode, c.ring, domain.OwnerContentScope("presets", "title", ownerUserID), title)
	if err != nil {
		return sealedPresetFields{}, fmt.Errorf("seal presets.title: %w", err)
	}
	sealedContent, _, err := domain.WriteStoredContent(mode, c.ring, domain.OwnerContentScope("presets", "content", ownerUserID), content)
	if err != nil {
		return sealedPresetFields{}, fmt.Errorf("seal presets.content: %w", err)
	}
	out.title = sealedTitle
	out.content = sealedContent
	out.keyID = keyID
	return out, nil
}

func sessionOwnerUserIDSQL(sessionIDExpr string) string {
	return `(SELECT COALESCE(a.user_id, m.owner_user_id, 0) FROM sessions s JOIN agents a ON a.id = s.agent_id LEFT JOIN machines m ON m.id = a.machine_id WHERE s.id = ` + sessionIDExpr + `)`
}

func loadSessionOwnerUserID(ctx context.Context, querier Querier, sessionID int64) (int64, error) {
	var ownerUserID int64
	if err := querier.QueryRow(ctx, `
		SELECT COALESCE(a.user_id, m.owner_user_id, 0)
		FROM sessions s
		JOIN agents a ON a.id = s.agent_id
		LEFT JOIN machines m ON m.id = a.machine_id
		WHERE s.id = $1
	`, sessionID).Scan(&ownerUserID); err != nil {
		return 0, fmt.Errorf("load owner user of session %d: %w", sessionID, err)
	}
	return ownerUserID, nil
}

func (c contentCrypto) sealSessionTaskContract(ownerUserID int64, existingKeyID *string, contract []byte) ([]byte, *string, error) {
	clean := nilIfEmptyBytes(contract)
	if len(clean) == 0 {
		return nil, nil, nil
	}
	mode := c.effectiveMode(existingKeyID, false)
	if mode != domain.ContentEncryptionOn {
		return clean, nil, nil
	}
	sealed, keyID, err := domain.WriteStoredContentJSON(mode, c.ring, domain.OwnerContentScope("sessions", "task_contract", ownerUserID), clean)
	if err != nil {
		return nil, nil, fmt.Errorf("seal sessions.task_contract: %w", err)
	}
	return sealed, keyID, nil
}

func (c contentCrypto) openSessionTaskContract(ownerUserID int64, keyID *string, stored []byte) ([]byte, error) {
	if len(stored) == 0 {
		return nil, nil
	}
	plain, err := domain.ReadStoredContentJSON(c.ring, domain.OwnerContentScope("sessions", "task_contract", ownerUserID), keyID, stored)
	if err != nil {
		return nil, fmt.Errorf("open sessions.task_contract: %w", err)
	}
	return plain, nil
}
