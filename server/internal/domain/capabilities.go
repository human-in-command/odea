package domain

import (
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
	_, ok = apiv3.DecodeObject(raw, &machine)
	return machine, ok
}
