package domain

type HibernationWakeMajorMode string

const (
	HibernationWakeActiveMajor   HibernationWakeMajorMode = "active_major"
	HibernationWakeSameMajor     HibernationWakeMajorMode = "same_major"
	HibernationWakeFallbackFresh HibernationWakeMajorMode = "fallback_fresh"
)
