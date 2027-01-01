package domain

import "strconv"

type WelcomeSeatLoad struct {
	Received int
	Sent     int
	Others   int
}

func welcomeSeatLoad(openRequests int, load WelcomeSeatLoad) string {
	text := "no open request"
	if openRequests > 0 {
		text = welcomeCounted(openRequests, "open request")
	}
	if load.Received == 0 && load.Sent == 0 {
		return "Your load: " + text + "."
	}
	received, sent := "no message", "none"
	if load.Received > 0 {
		received = welcomeCounted(load.Received, "message")
	}
	if load.Sent > 0 {
		sent = strconv.Itoa(load.Sent)
	}
	text += " · since this place was taken, " + received + " received in the threads you are still in and " + sent + " sent"
	if load.Others > 0 {
		text += ", with " + welcomeCounted(load.Others, "other")
	}
	return "Your load: " + text + "."
}
