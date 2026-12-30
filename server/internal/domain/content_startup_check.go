package domain

import "fmt"

type ContentKeySample struct {
	Table string
	KeyID string
}

func ValidateConfiguredKeysForSamples(
	keyState ContentKeyState,
	ring SecretKeyRing,
	samples []ContentKeySample,
) error {
	if len(samples) == 0 {
		return nil
	}
	first := samples[0]
	if keyState == ContentKeyEphemeral {
		return fmt.Errorf(
			"database contains encrypted content (for example in %s with key %q) that no configured key opens; restore ODEA_SECRET_KEY (and ODEA_SECRET_FORMER_KEYS if rotated): %w",
			first.Table, first.KeyID, ErrInvalidInput,
		)
	}
	for _, sample := range samples {
		key, ok := ring.Keys[sample.KeyID]
		if !ok || len(key) != SecretKeySizeBytes {
			return fmt.Errorf(
				"database contains encrypted content (for example in %s with key %q) that no configured key opens; restore ODEA_SECRET_KEY, ODEA_SECRET_KEY_ID or ODEA_SECRET_FORMER_KEYS: %w",
				sample.Table, sample.KeyID, ErrInvalidInput,
			)
		}
	}
	return nil
}

func ContentKeyOpenFailureError(table, keyID string, cause error) error {
	return fmt.Errorf(
		"database contains encrypted content (for example in %s with key %q) that no configured key opens; restore ODEA_SECRET_KEY or ODEA_SECRET_FORMER_KEYS: %w",
		table, keyID, cause,
	)
}
