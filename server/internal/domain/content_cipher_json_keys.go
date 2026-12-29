package domain

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
)

const sealedJSONObjectKey = "_sealed"

func WriteStoredContentJSONWithClearKeys(
	mode ContentEncryptionMode,
	ring SecretKeyRing,
	scope ContentScope,
	plainJSON []byte,
	clearKeys []string,
) ([]byte, *string, error) {
	switch mode {
	case "", ContentEncryptionOff:
		return plainJSON, nil, nil
	case ContentEncryptionOn:
	default:
		return nil, nil, fmt.Errorf("unsupported content encryption mode %q: %w", mode, ErrInvalidInput)
	}

	clearSet := make(map[string]struct{}, len(clearKeys))
	for _, k := range clearKeys {
		if k == sealedJSONObjectKey {
			return nil, nil, fmt.Errorf("reserved key %q cannot be a clear key: %w", sealedJSONObjectKey, ErrInvalidInput)
		}
		clearSet[k] = struct{}{}
	}

	trimmed := bytes.TrimSpace(plainJSON)
	if len(trimmed) == 0 || trimmed[0] != '{' {
		return WriteStoredContentJSON(mode, ring, scope, plainJSON)
	}

	var decoded map[string]json.RawMessage
	if err := json.Unmarshal(trimmed, &decoded); err != nil {
		return nil, nil, fmt.Errorf("decode plain content json object: %w", err)
	}

	envelope := make(map[string]json.RawMessage, len(clearKeys)+1)
	remaining := make(map[string]json.RawMessage, len(decoded))
	for k, v := range decoded {
		if _, keepClear := clearSet[k]; keepClear {
			envelope[k] = v
		} else {
			remaining[k] = v
		}
	}

	remBytes, err := json.Marshal(remaining)
	if err != nil {
		return nil, nil, fmt.Errorf("encode remaining content json object: %w", err)
	}
	sealed, err := SealContent(ring, scope, string(remBytes))
	if err != nil {
		return nil, nil, err
	}
	sealedRaw, err := json.Marshal(sealed.Value)
	if err != nil {
		return nil, nil, fmt.Errorf("encode sealed envelope value: %w", err)
	}
	envelope[sealedJSONObjectKey] = sealedRaw

	out, err := json.Marshal(envelope)
	if err != nil {
		return nil, nil, fmt.Errorf("encode content json envelope: %w", err)
	}
	keyID := sealed.KeyID
	return out, &keyID, nil
}

func ReadStoredContentJSONWithClearKeys(
	ring SecretKeyRing,
	scope ContentScope,
	keyID *string,
	storedJSON []byte,
) ([]byte, error) {
	if ContentStorageFormOf(keyID) == ContentFormPlain {
		return storedJSON, nil
	}

	trimmed := bytes.TrimSpace(storedJSON)
	if len(trimmed) == 0 {
		return nil, errors.New("empty sealed content json")
	}
	if trimmed[0] == '"' {
		return OpenContentJSON(ring, scope, *keyID, trimmed)
	}
	if trimmed[0] != '{' {
		return nil, fmt.Errorf("unexpected sealed content json form for %s.%s", scope.Table, scope.Column)
	}

	var envelope map[string]json.RawMessage
	if err := json.Unmarshal(trimmed, &envelope); err != nil {
		return nil, fmt.Errorf("decode sealed content json envelope: %w", err)
	}
	sealedRaw, ok := envelope[sealedJSONObjectKey]
	if !ok {
		return nil, fmt.Errorf("missing %q key in sealed %s.%s", sealedJSONObjectKey, scope.Table, scope.Column)
	}
	var sealedValue string
	if err := json.Unmarshal(sealedRaw, &sealedValue); err != nil {
		return nil, fmt.Errorf("decode %q value in %s.%s: %w", sealedJSONObjectKey, scope.Table, scope.Column, err)
	}
	plainRemaining, err := OpenContent(ring, scope, *keyID, sealedValue)
	if err != nil {
		return nil, err
	}

	var decrypted map[string]json.RawMessage
	if err := json.Unmarshal([]byte(plainRemaining), &decrypted); err != nil {
		return nil, fmt.Errorf("decode decrypted %s.%s object: %w", scope.Table, scope.Column, err)
	}
	if decrypted == nil {
		return nil, fmt.Errorf("decrypted %s.%s payload is not a json object", scope.Table, scope.Column)
	}

	merged := make(map[string]json.RawMessage)
	for k, v := range envelope {
		if k == sealedJSONObjectKey {
			continue
		}
		merged[k] = v
	}
	for k, v := range decrypted {
		merged[k] = v
	}

	out, err := json.Marshal(merged)
	if err != nil {
		return nil, fmt.Errorf("encode merged %s.%s json: %w", scope.Table, scope.Column, err)
	}
	return out, nil
}
