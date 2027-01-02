package domain

import "slices"

type LaunchRefusalKind string

const (
	LaunchRefusalKindHibernateWake LaunchRefusalKind = "hibernate_wake"
	LaunchRefusalKindAutoHandoff   LaunchRefusalKind = "auto_handoff"
	LaunchRefusalKindAutoLaunch    LaunchRefusalKind = "auto_launch"
)

func AllLaunchRefusalKinds() []LaunchRefusalKind {
	return []LaunchRefusalKind{
		LaunchRefusalKindHibernateWake,
		LaunchRefusalKindAutoHandoff,
		LaunchRefusalKindAutoLaunch,
	}
}

func (k LaunchRefusalKind) Valid() bool {
	return slices.Contains(AllLaunchRefusalKinds(), k)
}
