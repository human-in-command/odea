//go:build !linux

package machine

import "odea/shared/apiv3"

func ListScopes() ([]ScopeFacts, apiv3.ScopesState) {
	return nil, apiv3.ScopesStateNotApplicable
}
