package orchestration

import (
	"encoding/json"

	"odea/shared/apiv3"
)

func marshalSessionCapabilities(present, missing map[string]json.RawMessage, missingKinds map[string]string, version string) []byte {
	if len(present) == 0 && len(missing) == 0 {
		return nil
	}
	b, _ := json.Marshal(sessionCapabilities{
		Missing:      missing,
		MissingKinds: normalizeMissingKindsMap(missingKinds),
		Present:      present,
		Version:      version,
	})
	// The values come as the connector wrote them: their keys are sorted here.
	var sorted any
	if json.Unmarshal(b, &sorted) != nil {
		return b
	}
	b, _ = json.Marshal(sorted)
	return b
}

func normalizeMissingKindsMap(in map[string]string) map[string]string {
	if len(in) == 0 {
		return nil
	}
	out := make(map[string]string, len(in))
	for k, v := range in {
		if kind := apiv3.NormalizeCapabilityAbsenceKind(v); kind != "" {
			out[k] = string(kind)
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}
