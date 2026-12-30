package domain

import "time"

const (
	browserNameMaxRunes    = 200
	browserAddressMaxRunes = 64
)

type BrowserSession struct {
	ID         int64
	Browser    string
	IP         string
	CreatedAt  time.Time
	LastUsedOn *time.Time
	Current    bool
}

func UseDay(now time.Time) time.Time {
	year, month, day := now.UTC().Date()
	return time.Date(year, month, day, 0, 0, 0, 0, time.UTC)
}

func IsFirstUseOfDay(lastUsedOn *time.Time, now time.Time) bool {
	return lastUsedOn == nil || lastUsedOn.Before(UseDay(now))
}

func BrowserSignIn(userAgent, address string) (browser, ip string) {
	return TruncateRunes(userAgent, browserNameMaxRunes), TruncateRunes(address, browserAddressMaxRunes)
}
