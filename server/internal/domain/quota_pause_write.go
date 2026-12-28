package domain

type QuotaPauseWrite struct {
	Quota    string
	Backoff  *AccountBackoff
	EndTrial bool
}
