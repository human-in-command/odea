package apiv3

type CacheLifetime struct {
	Precision        CachePrecision `json:"precision"`
	Minutes          int            `json:"minutes"`
	ColdAfterMinutes int            `json:"cold_after_minutes,omitempty"`
}
