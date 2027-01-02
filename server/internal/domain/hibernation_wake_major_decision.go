package domain

type HibernationWakeMajorDecision struct {
	Mode         HibernationWakeMajorMode
	TargetMajor  string
	Installation Installation
}
