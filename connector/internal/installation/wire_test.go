package installation

import (
	"encoding/json"
	"maps"

	"odea/connector/internal/v3fake"
)

// A refusal has its own shape: the server does not send the `machine` field that the connector also reads.
func served(rep map[string]string) []byte {
	b, err := json.Marshal(rep)
	if err != nil {
		panic(err)
	}
	if _, refused := rep["error"]; !refused {
		typed := maps.Clone(rep)
		delete(typed, "machine")
		v3fake.Reply(nil, "POST /api/v3/enroll/installation/verify", typed)
	}
	return b
}
