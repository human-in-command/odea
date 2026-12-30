package ui

// setGuestVolume gives a guest of the overview (a code gateway agent) what a human
// carries: its non-system messages over the window in the thread its gateway opens
// (`messages`, `recent`, and `threads: [{thread_id, messages}]`), so
// the Network view styles its line to the thread by activity, like any other participant's.
// A guest that has not written in the window keeps zero and no thread: a dotted member line.
func setGuestVolume(guest *overviewGuest, count, recent int) {
	if count == 0 {
		return
	}
	guest.Messages = count
	guest.Recent = recent
	guest.Threads = []overviewGuestThread{{ThreadID: guest.ThreadID, Messages: count}}
}
