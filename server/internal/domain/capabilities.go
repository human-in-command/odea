package domain

import (
	"encoding/json"
	"log/slog"

	"odea/shared/apiv3"
)

// ReadCapabilities is how the server reads a stored `capabilities` document.
// Keys it does not know are ignored and counted in a DEBUG line.
func ReadCapabilities(raw []byte) apiv3.Capabilities {
	caps, unknown := apiv3.DecodeCapabilities(raw)
	if unknown > 0 {
		slog.Debug("capabilities: unknown keys ignored", slog.Int("count", unknown))
	}
	return caps
}

// ReadAccountMachine reads one machine entry of an account's capabilities; ok
// is false when it is not an object.
func ReadAccountMachine(raw []byte) (machine apiv3.AccountMachine, ok bool) {
	var obj map[string]json.RawMessage
	if json.Unmarshal(raw, &obj) != nil || obj == nil {
		return apiv3.AccountMachine{}, false
	}
	// A field of another type is left empty, the others are read.
	_ = json.Unmarshal(raw, &machine)
	return machine, true
}
