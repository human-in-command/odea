package toolaccounts

import (
	"encoding/json"
)

// actionResultPayload is free by nature: each action type and connector version
// reports its own keys, to which the server adds the detail and the error.
type ActionResultPayload = map[string]json.RawMessage
