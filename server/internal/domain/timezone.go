package domain

import "time"

// The zone is resolved once, at startup (ODEA_TIMEZONE).
func LocationOrUTC(loc *time.Location) *time.Location {
	if loc == nil {
		return time.UTC
	}
	return loc
}
