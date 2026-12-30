package domain

import (
	"slices"
	"strings"
)

type ContentEncryptionStatus struct {
	Mode                        ContentEncryptionMode
	Target                      ContentReencryptTarget
	KeyState                    ContentKeyState
	ActiveKeyID                 string
	State                       ContentEncryptionProgressState
	PlainRows                   int64
	PlainAttachments            int64
	ActiveKeyRows               int64
	ActiveKeyAttachments        int64
	OldKeyRows                  int64
	OldKeyAttachments           int64
	EncryptedContentRows        int64
	EncryptedContentAttachments int64
	UnknownKeyItems             int64
	UnknownKeyIDs               []string
	FormerKeys                  []ContentFormerKeyStatus
	FormerKeyRemoval            FormerKeyRemovalState
	CanRemoveFormerKeys         bool
	ReadyForDowngrade           bool
}

func EvaluateContentEncryptionStatus(
	mode ContentEncryptionMode,
	target ContentReencryptTarget,
	keyState ContentKeyState,
	activeKeyID string,
	formerKeyIDs []string,
	counts []ContentKeyUsageCount,
) ContentEncryptionStatus {
	if mode == "" {
		mode = ContentEncryptionOff
	}
	active := strings.TrimSpace(activeKeyID)
	formerOrder, formerSet := normalizeFormerKeyIDs(active, formerKeyIDs)
	formerRows := make(map[string]int64, len(formerOrder))
	formerAtts := make(map[string]int64, len(formerOrder))
	unknownSet := make(map[string]struct{})

	status := ContentEncryptionStatus{
		Mode:          mode,
		Target:        target,
		KeyState:      keyState,
		ActiveKeyID:   active,
		UnknownKeyIDs: []string{},
		FormerKeys:    make([]ContentFormerKeyStatus, 0, len(formerOrder)),
	}

	acc := encryptionStatusAccumulator{
		status:     &status,
		active:     active,
		formerSet:  formerSet,
		formerRows: formerRows,
		formerAtts: formerAtts,
		unknownSet: unknownSet,
	}
	for _, item := range counts {
		acc.record(item)
	}

	for _, keyID := range formerOrder {
		remRows := formerRows[keyID]
		remAtts := formerAtts[keyID]
		status.FormerKeys = append(status.FormerKeys, ContentFormerKeyStatus{
			KeyID:                keyID,
			RemainingRows:        remRows,
			RemainingAttachments: remAtts,
			SafeToRemove:         remRows == 0 && remAtts == 0,
		})
	}
	for keyID := range unknownSet {
		status.UnknownKeyIDs = append(status.UnknownKeyIDs, keyID)
	}
	slices.Sort(status.UnknownKeyIDs)

	status.FormerKeyRemoval, status.CanRemoveFormerKeys = resolveFormerKeyRemoval(status)
	encryptedContentTotal := status.EncryptedContentRows + status.EncryptedContentAttachments
	status.ReadyForDowngrade = mode == ContentEncryptionOff && encryptedContentTotal == 0
	status.State = resolveEncryptionProgressState(status, encryptedContentTotal)
	return status
}

type encryptionStatusAccumulator struct {
	status     *ContentEncryptionStatus
	active     string
	formerSet  map[string]struct{}
	formerRows map[string]int64
	formerAtts map[string]int64
	unknownSet map[string]struct{}
}

func (acc *encryptionStatusAccumulator) record(item ContentKeyUsageCount) {
	if item.Count <= 0 {
		return
	}
	isAttachment := item.Table == "attachments"
	isSecretPayload := item.Table == "secret_plaintexts" || item.Table == "tool_account_credentials"
	if item.KeyID == nil {
		if !isSecretPayload {
			addRowOrAttachment(isAttachment, item.Count, &acc.status.PlainRows, &acc.status.PlainAttachments)
		}
		return
	}
	keyID := strings.TrimSpace(*item.KeyID)
	if !isSecretPayload {
		addRowOrAttachment(isAttachment, item.Count, &acc.status.EncryptedContentRows, &acc.status.EncryptedContentAttachments)
	}
	if keyID == acc.active && acc.active != "" {
		addRowOrAttachment(isAttachment, item.Count, &acc.status.ActiveKeyRows, &acc.status.ActiveKeyAttachments)
		return
	}
	addRowOrAttachment(isAttachment, item.Count, &acc.status.OldKeyRows, &acc.status.OldKeyAttachments)
	if _, knownFormer := acc.formerSet[keyID]; knownFormer {
		if isAttachment {
			acc.formerAtts[keyID] += item.Count
		} else {
			acc.formerRows[keyID] += item.Count
		}
		return
	}
	acc.status.UnknownKeyItems += item.Count
	acc.unknownSet[keyID] = struct{}{}
}

func addRowOrAttachment(isAttachment bool, count int64, rows, atts *int64) {
	if isAttachment {
		*atts += count
		return
	}
	*rows += count
}

func normalizeFormerKeyIDs(active string, formerKeyIDs []string) ([]string, map[string]struct{}) {
	seen := make(map[string]struct{}, len(formerKeyIDs))
	order := make([]string, 0, len(formerKeyIDs))
	for _, raw := range formerKeyIDs {
		keyID := strings.TrimSpace(raw)
		if keyID == "" || keyID == active {
			continue
		}
		if _, dup := seen[keyID]; dup {
			continue
		}
		seen[keyID] = struct{}{}
		order = append(order, keyID)
	}
	slices.Sort(order)
	return order, seen
}

func resolveFormerKeyRemoval(status ContentEncryptionStatus) (FormerKeyRemovalState, bool) {
	if len(status.FormerKeys) == 0 {
		return FormerKeyRemovalNone, false
	}
	if status.OldKeyRows == 0 && status.OldKeyAttachments == 0 && status.UnknownKeyItems == 0 {
		return FormerKeyRemovalSafe, true
	}
	return FormerKeyRemovalKeep, false
}

func resolveEncryptionProgressState(status ContentEncryptionStatus, encryptedContentTotal int64) ContentEncryptionProgressState {
	if status.UnknownKeyItems > 0 {
		return ContentEncryptionStateUnknownKey
	}
	if status.Mode == ContentEncryptionOn {
		if status.PlainRows > 0 || status.PlainAttachments > 0 {
			return ContentEncryptionStateEncrypting
		}
		if status.OldKeyRows > 0 || status.OldKeyAttachments > 0 {
			return ContentEncryptionStateRotating
		}
		return ContentEncryptionStateEncrypted
	}
	if encryptedContentTotal > 0 {
		return ContentEncryptionStateDecrypting
	}
	if status.OldKeyRows > 0 || status.OldKeyAttachments > 0 {
		return ContentEncryptionStateRotating
	}
	return ContentEncryptionStatePlain
}
