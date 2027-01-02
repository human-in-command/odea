package domain

import "encoding/json"

func HandoffNamedSetup(parameters []byte) bool {
	var stored struct {
		RequesterNamed bool `json:"requester_named"`
	}
	return json.Unmarshal(parameters, &stored) == nil && stored.RequesterNamed
}
