//go:build !linux

package machine

import "odea/shared/apiv3"

func ReadLinger() apiv3.LingerState {
	return apiv3.LingerNotApplicable
}
