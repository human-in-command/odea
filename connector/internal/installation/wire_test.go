package installation

import (
	"encoding/json"
	"maps"

	"odea/connector/internal/v3fake"
)

// served: the body of a name check. A refusal has its own shape, and the
// server does not send the "machine" the connector also reads: the rest is
// held against the server's type.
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
