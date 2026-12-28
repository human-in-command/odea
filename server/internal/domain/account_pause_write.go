package domain

import (
	"bytes"
	"encoding/json"
	"maps"
	"slices"
)

type AccountPauses struct {
	EndTrial bool
	Quotas   []QuotaPauseWrite
}

// A trial ends on an explicit null only: a writer holding an older read has no key.
func SplitAccountPauses(caps []byte) ([]byte, AccountPauses) {
	root := rawObject(caps)
	quotas := rawObject(root[QuotaPauseKey])
	pauses := AccountPauses{EndTrial: isJSONNull(root[TrialKey])}
	for _, quota := range slices.Sorted(maps.Keys(quotas)) {
		if quota == "" {
			continue
		}
		pauses.Quotas = append(pauses.Quotas, QuotaPauseWrite{
			Quota:    quota,
			Backoff:  ReadAccountBackoff(caps, quota),
			EndTrial: isJSONNull(rawObject(quotas[quota])[TrialKey]),
		})
	}
	delete(root, TrialKey)
	delete(root, QuotaPauseKey)
	rest, err := json.Marshal(root)
	if err != nil {
		return caps, AccountPauses{}
	}
	return rest, pauses
}

func isJSONNull(raw json.RawMessage) bool {
	return string(bytes.TrimSpace(raw)) == "null"
}
