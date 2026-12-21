package installation

import (
	"encoding/json"

	"odea/connector/internal/v3fake"
)

func toWirePlainJSON(v any) any {
	b, _ := json.Marshal(v)
	var out any
	_ = json.Unmarshal(b, &out)
	return out
}

// served: a name check written in the old dialect, as the server answers it.
func served(rep any) []byte {
	out := v3fake.Fixture("POST /api/v3/enroll/installation/verify", toWirePlainJSON(rep))
	b, _ := json.Marshal(out)
	return b
}
