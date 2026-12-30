package apiv3

import "slices"

type BindingOrigin string

const (
	BindingOriginConnector   BindingOrigin = "connector"
	BindingOriginOdeaManaged BindingOrigin = "odea_managed"
)

func AllBindingOrigins() []BindingOrigin {
	return []BindingOrigin{
		BindingOriginConnector,
		BindingOriginOdeaManaged,
	}
}

func (origin BindingOrigin) Valid() bool { return slices.Contains(AllBindingOrigins(), origin) }
