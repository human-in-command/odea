package domain

import "fmt"

type ContentReencryptTarget string

const (
	ContentReencryptTargetEncrypt ContentReencryptTarget = "encrypt"
	ContentReencryptTargetPlain   ContentReencryptTarget = "plain"
	ContentReencryptTargetSecrets ContentReencryptTarget = "secrets"

	PlatformSettingContentEncryptionDefault = "content_encryption_default"
)

func ResolveContentReencryptTarget(mode ContentEncryptionMode, explicitEnv bool) ContentReencryptTarget {
	if mode == ContentEncryptionOn {
		return ContentReencryptTargetEncrypt
	}
	if explicitEnv {
		return ContentReencryptTargetPlain
	}
	return ContentReencryptTargetSecrets
}

func ResolveContentEncryptionMode(
	explicitEnv bool,
	envMode ContentEncryptionMode,
	storedDefault *ContentEncryptionMode,
	hasExistingData bool,
	keyState ContentKeyState,
) (ContentEncryptionMode, *ContentEncryptionMode, error) {
	if explicitEnv {
		if err := ValidateContentEncryption(envMode, keyState); err != nil {
			return "", nil, err
		}
		return envMode, nil, nil
	}
	if storedDefault != nil {
		mode := *storedDefault
		if err := ValidateContentEncryption(mode, keyState); err != nil {
			return "", nil, err
		}
		return mode, nil, nil
	}
	if hasExistingData {
		mode := ContentEncryptionOff
		return mode, &mode, nil
	}
	if keyState == ContentKeyLasting {
		mode := ContentEncryptionOn
		return mode, &mode, nil
	}
	return ContentEncryptionOff, nil, nil
}

func ParseStoredContentEncryptionDefault(raw string) (ContentEncryptionMode, error) {
	mode, err := ParseContentEncryptionMode(raw)
	if err != nil {
		return "", fmt.Errorf("stored %s: %w", PlatformSettingContentEncryptionDefault, err)
	}
	return mode, nil
}

func ContentKeyTableNames() []string {
	var tables []string
	var last string
	for _, entry := range storedTextInventory {
		if entry.Class != ColumnClassContent {
			continue
		}
		if entry.Table == last {
			continue
		}
		tables = append(tables, entry.Table)
		last = entry.Table
	}
	return tables
}
