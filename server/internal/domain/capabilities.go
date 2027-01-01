package domain

import (
	"log/slog"

	"odea/shared/apiv3"
)

func ReadCapabilities(raw []byte) apiv3.Capabilities {
	caps, unknown := apiv3.DecodeCapabilities(raw)
	if unknown > 0 {
		slog.Debug("capabilities: unknown keys ignored", slog.Int("count", unknown))
	}
	return caps
}

func ReadCapabilitiesObject(raw []byte) *apiv3.Capabilities {
	var probe struct{}
	if _, ok := apiv3.DecodeObject(raw, &probe); !ok {
		return nil
	}
	caps := ReadCapabilities(raw)
	return &caps
}

func ReadAccountMachine(raw []byte) (machine apiv3.AccountMachine, ok bool) {
	_, ok = apiv3.DecodeObject(raw, &machine)
	return machine, ok
}
