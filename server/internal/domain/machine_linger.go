package domain

import (
	"slices"

	"odea/shared/apiv3"
)

func NormalizeLingerState(in apiv3.LingerState) apiv3.LingerState {
	if slices.Contains(apiv3.AllLingerStates(), in) {
		return in
	}
	return ""
}
