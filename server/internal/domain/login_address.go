package domain

// The first successful sign-in is the baseline and is never new (#1039).
func IsNewLoginAddress(hasPriorSuccessful bool, addressSeenBefore bool) bool {
	return hasPriorSuccessful && !addressSeenBefore
}
