package domain

import "odea/shared/apiv3"

// PulseHandoffOf is the handoff a session shows in the pulse and in the Network
// overview: nil when no handoff is open. Which states are open is decided by the
// query, from the one list both read; this only turns the state into its wire form.
func PulseHandoffOf(state HandoffState) *apiv3.PulseHandoffState {
	if state == "" {
		return nil
	}
	return &apiv3.PulseHandoffState{State: state}
}
