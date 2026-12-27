package domain

import "odea/shared/apiv3"

func PulseHandoffOf(state HandoffState) *apiv3.PulseHandoffState {
	if state == "" {
		return nil
	}
	return &apiv3.PulseHandoffState{State: state}
}

// IsSessionHandingOver reports whether an open session has an active handoff
// awaiting a note or launching its successor.
func IsSessionHandingOver(ended bool, state HandoffState) bool {
	return !ended && (state == HandoffStateNote || state == HandoffStateLaunch)
}
