package domain

type AttentionThread struct {
	ID        int64
	Key       PlanThreadKey
	Listeners []AttentionListener
}
