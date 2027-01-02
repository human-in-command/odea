package domain

import "strconv"

type WelcomeSeatLoad struct {
	Received int
	Sent     int
	Others   int
}

func welcomeSeatLoad(openRequests int, load WelcomeSeatLoad) string {
	return "Your load: " + seatLoadText(openRequests, load, "you are") + "."
}

func seatLoadText(openRequests int, load WelcomeSeatLoad, holderIs string) string {
	text := "no open request"
	if openRequests > 0 {
		text = welcomeCounted(openRequests, "open request")
	}
	if load.Received == 0 && load.Sent == 0 {
		return text
	}
	received, sent := "no message", "none"
	if load.Received > 0 {
		received = welcomeCounted(load.Received, "message")
	}
	if load.Sent > 0 {
		sent = strconv.Itoa(load.Sent)
	}
	text += " · since this place was taken, " + received + " received in the threads " + holderIs + " still in and " + sent + " sent"
	if load.Others > 0 {
		text += ", with " + welcomeCounted(load.Others, "other")
	}
	return text
}
