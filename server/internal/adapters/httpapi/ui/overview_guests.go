package ui

// Gives a guest what a human carries: its messages in its gateway thread, so the Network view
// styles it by activity like any participant.
func setGuestVolume(guest *overviewGuest, count, recent int) {
	if count == 0 {
		return
	}
	guest.Messages = count
	guest.Recent = recent
	guest.Threads = []overviewGuestThread{{ThreadID: guest.ThreadID, Messages: count}}
}
