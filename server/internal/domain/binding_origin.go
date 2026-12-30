package domain

import "odea/shared/apiv3"

type BindingOrigin = apiv3.BindingOrigin

const (
	BindingOriginConnector   = apiv3.BindingOriginConnector
	BindingOriginOdeaManaged = apiv3.BindingOriginOdeaManaged
)

func AllBindingOrigins() []BindingOrigin { return apiv3.AllBindingOrigins() }
