package domain

import "odea/shared/apiv3"

func PulseHandoffOf(state HandoffState) *apiv3.PulseHandoffState {
	if state == "" {
		return nil
	}
	return &apiv3.PulseHandoffState{State: state}
}
